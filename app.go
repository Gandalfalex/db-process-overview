package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"runbook/internal/desktop"
	"runbook/internal/dotenv"
	"runbook/internal/exec"
	"runbook/internal/project"
	"runbook/internal/server"
)

// appAddr is where the desktop app listens. The port is fixed because the
// page's settings (the theme) are kept per address; when it is taken any
// free port does.
const appAddr = "127.0.0.1:47831"

// inBundle reports whether this is the executable of a runbook.app, which
// Finder starts without arguments.
func inBundle() bool {
	exe, err := os.Executable()
	return err == nil && strings.Contains(exe, ".app/Contents/MacOS/")
}

// appHome is ~/Library/Application Support/runbook: the settings, and by
// default the folder with projects/ and .env.
func appHome() (string, error) {
	conf, err := os.UserConfigDir()
	return filepath.Join(conf, "runbook"), err
}

// settings are what the app remembers.
type settings struct {
	Folder string `json:"folder,omitempty"` // with projects/ and .env; "" for appHome
}

func settingsFile(home string) string { return filepath.Join(home, "settings.json") }

func readSettings(home string) (s settings, err error) {
	b, err := os.ReadFile(settingsFile(home))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	} else if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

func (s settings) write(home string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return os.WriteFile(settingsFile(home), append(b, '\n'), 0o600)
}

// cleanFolder turns what was typed into an absolute path of a folder that
// exists.
func cleanFolder(path string) (string, error) {
	path = strings.TrimSpace(path)
	if rest, ok := strings.CutPrefix(path, "~"); ok && (rest == "" || rest[0] == '/') {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = home + rest
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%q is not a full path; start it with / or ~", path)
	}
	path = filepath.Clean(path)
	if fi, err := os.Stat(path); err != nil {
		return "", err
	} else if !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", path)
	}
	return path, nil
}

const envTemplate = `# Connection strings of the data sources, one KEY=VALUE per line. The keys
# are the dsn_env names in the project files. Changes apply within 2 s.
# SHOP_PROD_DSN=oracle://runbook_ro:password@prod-host:1521/SERVICE
`

// prepareFolder creates what is missing: projects/ and a .env to fill in.
func prepareFolder(folder string) error {
	projects := filepath.Join(folder, "projects")
	if _, err := os.Stat(projects); errors.Is(err, os.ErrNotExist) { // may be a link
		if err := os.MkdirAll(projects, 0o700); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(filepath.Join(folder, ".env"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	} else if err != nil {
		return err
	}
	_, err = f.WriteString(envTemplate)
	return errors.Join(err, f.Close())
}

// workspace is the opened folder: projects/ and .env in it.
type workspace struct {
	handler http.Handler
	close   func()
}

func openWorkspace(folder string, edit bool, cacheRows int, log *slog.Logger, more ...server.Option) (*workspace, error) {
	// projects may be a link to a Git checkout
	dir, err := filepath.EvalSymlinks(filepath.Join(folder, "projects"))
	if err != nil {
		return nil, err
	}
	env, err := dotenv.Load(filepath.Join(folder, ".env"), false, log)
	if err != nil {
		return nil, err
	}
	newStore := project.NewStore
	if edit {
		newStore = project.NewStoreOrEmpty // the builder can fill it
	}
	store, err := newStore(dir, log)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	go store.Watch(ctx, 2*time.Second)
	go env.Watch(ctx, 2*time.Second)
	ora := exec.NewOracle()
	opts := append(more, server.WithEdit(edit), server.WithEnv(env.Get), server.WithDesktop(), server.WithDocs(docs()))
	if edit {
		opts = append(opts, server.WithBuilder(server.Files{Dir: dir, Reload: store.Reload, SetEnv: env.Set, FromEnv: env.FromProcess}))
	}
	return &workspace{
		handler: server.New(store.Get, exec.NewCache(ora, cacheRows), log, opts...),
		close:   func() { cancel(); ora.Close() },
	}, nil
}

// onlyHost refuses requests addressed to another name, so a website whose
// name resolves to 127.0.0.1 cannot read results (DNS rebinding).
func onlyHost(host string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// desk is the running app: the opened folder, which can change.
type desk struct {
	home      string // see appHome
	edit      bool
	cacheRows int
	log       *slog.Logger

	changed func(folder string) // tells the window; needs its event loop

	mu      sync.Mutex // one change at a time
	folder  string
	fixed   bool // folder given with -folder
	current atomic.Pointer[workspace]
}

// use opens folder and closes the one before, which stays when that fails.
func (d *desk) use(folder string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if folder == d.home {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
	} else if _, err := os.Stat(folder); err != nil {
		return err // moved, or on a disk that is not there: do not create it
	}
	if !d.fixed {
		if err := prepareFolder(folder); err != nil {
			return err
		}
	}
	ws, err := openWorkspace(folder, d.edit, d.cacheRows, d.log, server.WithSettings(server.Settings{
		Folder: folder, Default: d.home, Fixed: d.fixed, Change: d.change,
		Choose: func() string { return desktop.ChooseFolder(folder) }, Show: desktop.ShowFolder,
	}))
	if err != nil {
		return err
	}
	d.folder = folder
	if old := d.current.Swap(ws); old != nil {
		go old.close()
	}
	d.log.Info("folder opened", "path", folder)
	return nil
}

// change switches to another folder and remembers it; "" is the default.
func (d *desk) change(folder string) error {
	s := settings{}
	if folder == "" {
		folder = d.home
	} else {
		var err error
		if folder, err = cleanFolder(folder); err != nil {
			return err
		}
		if folder != d.home {
			s.Folder = folder
		}
	}
	if err := d.use(folder); err != nil {
		return err
	}
	if d.changed != nil {
		d.changed(folder)
	}
	return s.write(d.home)
}

func desktopApp(args []string) error {
	fs := flag.NewFlagSet("app", flag.ExitOnError)
	folder := fs.String("folder", "", "folder with projects/ and .env, for this run (default: the one in the settings)")
	edit := fs.Bool("edit", true, "allow edited SQL (drafts) and the builder, which writes to the project files")
	cacheRows := fs.Int("cache-rows", 200000, "result rows kept in the cache, in all")
	fs.Parse(args)

	log, closeLog := appLog()
	defer closeLog()
	home, err := appHome()
	if err != nil {
		return err
	}
	d := &desk{home: home, edit: *edit, cacheRows: *cacheRows, log: log, fixed: *folder != "",
		changed: func(folder string) {
			desktop.SetFolder(folder)
			desktop.OthersHome() // their pages belong to the old folder
		}}
	start := *folder
	if start == "" {
		s, err := readSettings(home)
		if err != nil {
			log.Error("settings not read, using the default folder", "err", err)
		}
		if start = s.Folder; start == "" {
			start = home
		}
	}
	for {
		err := d.use(start)
		if err == nil {
			break
		}
		log.Error("cannot open the folder", "path", start, "err", err)
		switch desktop.Retry("Cannot load the project files", err.Error(), start) {
		case desktop.Quit:
			return nil
		case desktop.ChooseOther:
			if path := desktop.ChooseFolder(start); path != "" {
				start, d.fixed = path, false
				if err := (settings{Folder: path}).write(home); err != nil {
					log.Error("settings not saved", "err", err)
				}
			}
		}
	}

	ln, err := net.Listen("tcp", appAddr)
	if err != nil {
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return err
		}
	}
	host := ln.Addr().String()
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second,
		Handler: onlyHost(host, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			d.current.Load().handler.ServeHTTP(w, r)
		}))}
	go func() {
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Error("server stopped", "err", err)
		}
	}()
	page := "http://" + host + "/"
	log.Info("app started", "url", page)
	return desktop.Run(page, d.folder, func() {
		srv.Close()
		done := make(chan struct{})
		go func() { d.current.Load().close(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second): // a stuck query must not block quitting
		}
	})
}

// appLog logs to stderr and to ~/Library/Logs/runbook.log: an app started
// from Finder has no terminal. The file starts over once it passes 5 MB.
func appLog() (*slog.Logger, func()) {
	stderr := slog.New(slog.NewTextHandler(os.Stderr, nil))
	home, err := os.UserHomeDir()
	if err != nil {
		return stderr, func() {}
	}
	path := filepath.Join(home, "Library", "Logs", "runbook.log")
	mode := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > 5<<20 {
		mode |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, mode, 0o600)
	if err != nil {
		stderr.Warn("no log file", "err", err)
		return stderr, func() {}
	}
	return slog.New(slog.NewTextHandler(io.MultiWriter(f, os.Stderr), nil)), func() { f.Close() }
}
