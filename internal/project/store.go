package project

import (
	"context"
	"crypto/sha256"
	"errors"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Store holds the active projects and swaps them when the files change. A
// load that fails leaves the last good set active.
type Store struct {
	dir string
	set atomic.Pointer[Set]
	mu  sync.Mutex // guards sum
	sum [32]byte   // fingerprint of the files behind set
	log *slog.Logger
}

// NewStoreOrEmpty is NewStore for a directory that may not hold a project
// yet.
func NewStoreOrEmpty(dir string, log *slog.Logger) (*Store, error) {
	s, err := NewStore(dir, log)
	if errors.Is(err, ErrNoFiles) {
		s = &Store{dir: dir, log: log, sum: fingerprint(dir)}
		s.set.Store(&Set{Root: &Folder{}})
		return s, nil
	}
	return s, err
}

// NewStore loads dir; the first load must succeed.
func NewStore(dir string, log *slog.Logger) (*Store, error) {
	// Fingerprint first: a change during the load then differs from it and
	// is picked up by the next Watch tick.
	s := &Store{dir: dir, log: log, sum: fingerprint(dir)}
	set, err := LoadDir(dir)
	if err != nil {
		return nil, err
	}
	s.set.Store(set)
	return s, nil
}

// Get returns the active projects.
func (s *Store) Get() *Set { return s.set.Load() }

// Watch reloads when a project file changes, checking every interval,
// until ctx ends. Polling keeps it working on ConfigMap and git-sync
// volumes, where files are swapped through symlinks.
func (s *Store) Watch(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.reloadIfChanged()
		}
	}
}

// Dir is the directory of the project files.
func (s *Store) Dir() string { return s.dir }

// Reload picks up a change now rather than at the next Watch tick.
func (s *Store) Reload() { s.reloadIfChanged() }

func (s *Store) reloadIfChanged() {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := fingerprint(s.dir)
	if sum == s.sum {
		return
	}
	s.sum = sum
	set, err := LoadDir(s.dir)
	if err != nil {
		s.log.Error("project files rejected, keeping the last good version", "err", err)
		return
	}
	s.set.Store(set)
	s.log.Info("project files reloaded", "projects", len(set.Projects))
}

// fingerprint hashes the paths and contents of the project files, in
// subfolders too.
// Contents rather than mtimes: a git-sync swap may keep mtimes.
func fingerprint(dir string) [32]byte {
	h := sha256.New()
	files, _ := ProjectFiles(dir)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		h.Write([]byte(f))
		h.Write([]byte{0})
		h.Write(b)
		h.Write([]byte{0})
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}
