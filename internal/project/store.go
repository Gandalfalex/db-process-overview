package project

import (
	"crypto/sha256"
	"errors"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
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
	// is picked up by the next Reload.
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

// Reload takes over changed project files.
func (s *Store) Reload() {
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
	files, _ := projectFiles(dir)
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
