package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyHost(t *testing.T) {
	h := onlyHost("127.0.0.1:1", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	for host, want := range map[string]int{"127.0.0.1:1": 200, "evil.example:1": 403, "localhost:1": 403} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("%s: %d, want %d", host, rec.Code, want)
		}
	}
}

func TestOpenFolder(t *testing.T) {
	d := &desk{edit: true, cacheRows: 100, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	dir := t.TempDir()
	if _, err := d.openFolder(dir); err == nil {
		t.Error("opened a folder without projects")
	}
	src, err := os.ReadFile("projects/examples/gallery.yaml")
	if err != nil {
		t.Fatal(err)
	}
	checkout := t.TempDir() // projects may be a link
	os.WriteFile(filepath.Join(checkout, "gallery.yaml"), src, 0o644)
	os.Symlink(checkout, filepath.Join(dir, "projects"))
	ws, err := d.openFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws.close()
}

func TestPrepareFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "runbook")
	if err := prepareFolder(dir); err != nil {
		t.Fatal(err)
	}
	env := filepath.Join(dir, ".env")
	if fi, err := os.Stat(env); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf(".env: %v %v", fi, err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "projects")); err != nil || !fi.IsDir() {
		t.Fatal("no projects folder", err)
	}
	os.WriteFile(env, []byte("A=b\n"), 0o600)
	if err := prepareFolder(dir); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(env); string(b) != "A=b\n" {
		t.Errorf("overwrote .env: %q", b)
	}
}

func TestDeskSettings(t *testing.T) {
	root := t.TempDir()
	home, other := filepath.Join(root, "home"), filepath.Join(root, "other")
	os.Mkdir(other, 0o755)
	d := &desk{home: home, edit: true, cacheRows: 100, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if err := d.use(home); err != nil { // created on first start
		t.Fatal(err)
	}
	first := d.current.Load()
	for _, bad := range []string{"relative", filepath.Join(root, "missing")} {
		if d.change(bad) == nil || d.current.Load() != first {
			t.Errorf("%s: accepted", bad)
		}
	}
	os.MkdirAll(filepath.Join(root, "broken", "projects"), 0o755)
	os.WriteFile(filepath.Join(root, "broken", "projects", "x.yaml"), []byte("nope: 1"), 0o644)
	if d.change(filepath.Join(root, "broken")) == nil || d.current.Load() != first {
		t.Error("left a working folder for a broken one")
	}
	if s, _ := readSettings(home); s.Folder != "" {
		t.Errorf("remembered a folder that failed: %q", s.Folder)
	}
	if err := d.change(other); err != nil {
		t.Fatal(err)
	}
	if s, err := readSettings(home); err != nil || s.Folder != other || d.current.Load() == first {
		t.Errorf("%+v %v", s, err)
	}
	if err := d.change(""); err != nil {
		t.Fatal(err)
	}
	if s, _ := readSettings(home); s.Folder != "" || d.folder != home {
		t.Errorf("default: %+v %s", s, d.folder)
	}
	d.current.Load().close()
	if err := d.use(filepath.Join(root, "unmounted")); err == nil {
		t.Error("created a folder that is gone")
	}
}
