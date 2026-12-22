// Package dotenv reads connection settings from a .env file, so the DSNs of
// the data sources do not have to be exported in every shell. Variables set
// in the real environment win over the file: on a server the secrets come
// from there, the file is for local use.
package dotenv

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Env is the process environment plus one .env file, reread when it
// changes.
type Env struct {
	path   string
	log    *slog.Logger
	vals   atomic.Pointer[map[string]string]
	mu     sync.Mutex // guards sum and writes to the file
	sum    [32]byte
	lookup func(string) (string, bool) // os.LookupEnv; replaced in tests
}

// Load reads path. A missing file is not an error unless required: the
// environment alone may hold everything.
func Load(path string, required bool, log *slog.Logger) (*Env, error) {
	e := &Env{path: path, log: log, lookup: os.LookupEnv}
	vals, sum, err := read(path)
	if errors.Is(err, fs.ErrNotExist) && !required {
		log.Info("no env file, using the environment only", "path", path)
		vals = map[string]string{}
	} else if err != nil {
		return nil, err
	} else {
		log.Info("env file loaded", "path", path, "variables", len(vals))
		warnPermissions(path, log)
	}
	e.vals.Store(&vals)
	e.sum = sum
	return e, nil
}

// Get returns the variable from the environment, else from the file.
func (e *Env) Get(key string) string {
	if v, ok := e.lookup(key); ok {
		return v
	}
	return (*e.vals.Load())[key]
}

// Watch rereads the file when it changes, checking every interval, until
// ctx ends. A file that no longer parses keeps the last good values.
func (e *Env) Watch(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			e.reloadIfChanged()
		}
	}
}

// FromProcess reports whether the real environment sets key; it then wins
// over whatever the file says.
func (e *Env) FromProcess(key string) bool { _, ok := e.lookup(key); return ok }

// Set writes key to the file, in place of its line or at the end, and
// keeps everything else in it.
func (e *Env) Set(key, val string) error {
	if !keyRE.MatchString(key) {
		return fmt.Errorf("%q is not a variable name", key)
	}
	if strings.ContainsAny(val, "'\r\n") {
		return errors.New("the value must not contain ' or line breaks")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	path := e.path
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	line := key + "='" + val + "'"
	var out []string
	done := false
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		k, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "export "), "=")
		if ok && strings.TrimSpace(k) == key {
			if done {
				continue // a later duplicate would win over the new value
			}
			l, done = line, true
		}
		out = append(out, l)
	}
	if !done {
		if len(out) == 1 && out[0] == "" {
			out = nil
		}
		out = append(out, line)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".env-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(strings.Join(out, "\n") + "\n")
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	e.reload()
	return nil
}

func (e *Env) reloadIfChanged() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reload()
}

func (e *Env) reload() {
	vals, sum, err := read(e.path)
	if errors.Is(err, fs.ErrNotExist) {
		vals, sum, err = map[string]string{}, [32]byte{}, nil
	}
	if err != nil {
		e.log.Error("env file rejected, keeping the last good version", "path", e.path, "err", err)
		return
	}
	if sum == e.sum {
		return
	}
	e.sum = sum
	e.vals.Store(&vals)
	e.log.Info("env file reloaded", "path", e.path, "variables", len(vals))
}

func read(path string) (map[string]string, [32]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, [32]byte{}, err
	}
	vals, err := Parse(bytes.NewReader(b))
	if err != nil {
		return nil, [32]byte{}, fmt.Errorf("%s: %w", path, err)
	}
	return vals, sha256.Sum256(b), nil
}

// The file holds passwords; say so when others can read it.
func warnPermissions(path string, log *slog.Logger) {
	if fi, err := os.Stat(path); err == nil && fi.Mode().Perm()&0o077 != 0 {
		log.Warn("env file is readable by other users; chmod 600 it", "path", path, "mode", fi.Mode().Perm().String())
	}
}

var keyRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Parse reads KEY=VALUE lines. Blank lines and lines starting with # are
// skipped, an "export " prefix is allowed. Values may be
//
//	unquoted  KEY=oracle://u:p@host/svc   (trimmed; " #" starts a comment)
//	'single'  taken literally
//	"double"  with \n, \t, \" and \\ escapes
//
// No variable expansion: a $ in a password stays a $.
func Parse(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, val, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || !keyRE.MatchString(key) {
			return nil, fmt.Errorf("line %d: want KEY=VALUE", n)
		}
		v, err := value(strings.TrimSpace(val))
		if err != nil {
			return nil, fmt.Errorf("line %d (%s): %w", n, key, err)
		}
		out[key] = v
	}
	return out, sc.Err()
}

func value(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	switch s[0] {
	case '\'':
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return "", errors.New("unterminated '")
		}
		return s[1 : end+1], trailing(s[end+2:])
	case '"':
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			c := s[i]
			switch {
			case c == '"':
				return b.String(), trailing(s[i+1:])
			case c == '\\' && i+1 < len(s):
				i++
				switch s[i] {
				case 'n':
					b.WriteByte('\n')
				case 't':
					b.WriteByte('\t')
				default: // \" \\ and anything else: the character itself
					b.WriteByte(s[i])
				}
			default:
				b.WriteByte(c)
			}
		}
		return "", errors.New(`unterminated "`)
	}
	if i := strings.Index(s, " #"); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s), nil
}

// trailing allows only a comment after a quoted value.
func trailing(rest string) error {
	rest = strings.TrimSpace(rest)
	if rest == "" || strings.HasPrefix(rest, "#") {
		return nil
	}
	return fmt.Errorf("unexpected %q after the quoted value", rest)
}
