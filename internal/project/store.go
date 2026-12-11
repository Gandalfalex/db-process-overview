package project

import (
	"context"
	"crypto/sha256"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"time"
)

// Store holds the active projects and swaps them when the files change. A
// load that fails leaves the last good set active.
type Store struct {
	dir string
	set atomic.Pointer[Set]
	sum [32]byte // fingerprint of the files behind set
	log *slog.Logger
}

// NewStore loads dir; the first load must succeed.
func NewStore(dir string, log *slog.Logger) (*Store, error) {
	s := &Store{dir: dir, log: log}
	set, err := LoadDir(dir)
	if err != nil {
		return nil, err
	}
	s.set.Store(set)
	s.sum = fingerprint(dir)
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

func (s *Store) reloadIfChanged() {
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

// fingerprint hashes the names, sizes and contents of the project files.
// Contents rather than mtimes: a git-sync swap may keep mtimes.
func fingerprint(dir string) [32]byte {
	h := sha256.New()
	var files []string
	for _, pat := range []string{"*.yaml", "*.yml"} {
		m, _ := filepath.Glob(filepath.Join(dir, pat))
		files = append(files, m...)
	}
	sort.Strings(files)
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
