package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"runbook/internal/exec"
	"runbook/internal/project"
)

func get(h http.Handler, path string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec.Code, rec.Body.String()
}

func TestHomeDashboard(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	code, body := page(t, fx, "/")
	if code != 200 {
		t.Fatal(code)
	}
	set, _ := project.LoadDir("testdata/projects")
	want := set.Project("shop").Dashboard
	if len(fx.runs) != len(want) {
		t.Errorf("ran %d queries, want the %d of the dashboard", len(fx.runs), len(want))
	}
	mustContain(t, body, `class="dash"`, `href="/p/shop">Shop</a>`, `id="q-shop-errors-today"`,
		`href="/q/shop/status-today"`, // Open ↗
		"Overview")
	if strings.Contains(body, `id="q-shop-transfer-prot"`) {
		t.Error("a query off the dashboard is shown")
	}
}

func TestHomeWithoutDashboards(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "opal.yaml"), []byte(`
project: opal
datasources: { prod: { dsn_env: OPAL_DSN } }
queries:
  backlog: { sql: SELECT 1 AS n FROM dual }
`), 0o644)
	set, err := project.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	fx := &fakeExec{}
	h := New(func() *project.Set { return set }, fx, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, body := get(h, "/")
	mustContain(t, body, "No dashboards yet", "dashboard: [")
	if len(fx.runs) != 0 {
		t.Error("ran queries without a dashboard")
	}
}

// The real cache in front of the fake: pages reuse results, show their
// age and offer a refresh; drafts never touch it.
func TestPagesUseCache(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	set, _ := project.LoadDir("testdata/projects")
	cached := New(func() *project.Set { return set }, exec.NewCache(fx, 1000), slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return "oracle://x" }), WithEdit(true))

	_, body := get(cached, "/")
	n := len(fx.runs)
	if strings.Contains(body, "cached ·") {
		t.Error("first visit claims cached")
	}
	// the project page runs the dashboard queries again with the same
	// params: those come from the cache
	_, body = get(cached, "/p/shop?hours=4")
	board := len(fx.runs) - n
	if board >= len(set.Project("shop").Queries)-1 {
		t.Errorf("board ran %d queries, the dashboard ones should be cached", board)
	}
	mustContain(t, body, "cached · ", "ago</span>", "Refresh all", `href="/p/shop?hours=4&amp;refresh=1"`,
		`href="/p/shop?hours=4&amp;refresh=1#q-errors-today"`)

	n = len(fx.runs)
	_, body = get(cached, "/q/shop/errors-today")
	if len(fx.runs) != n {
		t.Error("query page did not use the cache")
	}
	mustContain(t, body, `href="/q/shop/errors-today?refresh=1#result"`)

	_, body = get(cached, "/q/shop/errors-today?refresh=1")
	if len(fx.runs) != n+1 || strings.Contains(body, "cached ·") {
		t.Error("refresh did not fetch")
	}
	mustContain(t, body, `data-copy="/q/shop/errors-today"`) // the link to share has no refresh

	// drafts: always fetched
	n = len(fx.runs)
	form := url.Values{"sql": {"SELECT COUNT(*) AS errors FROM transfer_prot WHERE status = 900"}}
	for range 2 {
		req := httptest.NewRequest("POST", "/q/shop/errors-today/draft", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		rec := httptest.NewRecorder()
		cached.ServeHTTP(rec, req)
		if strings.Contains(rec.Body.String(), "cached ·") {
			t.Error("draft served from cache")
		}
	}
	if len(fx.runs) != n+2 {
		t.Errorf("drafts ran %d times, want 2", len(fx.runs)-n)
	}
}

func TestSidebarTree(t *testing.T) {
	dir := t.TempDir()
	src, _ := os.ReadFile("testdata/projects/shop.yaml")
	os.MkdirAll(filepath.Join(dir, "ops", "transfers"), 0o755)
	os.MkdirAll(filepath.Join(dir, "crm"), 0o755)
	os.WriteFile(filepath.Join(dir, "ops", "transfers", "shop.yaml"), src, 0o644)
	os.WriteFile(filepath.Join(dir, "crm", "opal.yaml"), []byte(`
project: opal
datasources: { prod: { dsn_env: OPAL_DSN } }
queries:
  backlog: { title: Open backlog, sql: SELECT 1 AS n FROM dual }
`), 0o644)
	set, err := project.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := New(func() *project.Set { return set }, &fakeExec{res: refRows()}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return "x" }))

	_, body := get(h, "/q/shop/stuck")
	mustContain(t, body,
		"<details class=\"nav-group\">\n  <summary>crm</summary>", // not the current project: folded
		"<details class=\"nav-group\" open>\n  <summary>ops</summary>",
		"<details class=\"nav-group\" open>\n  <summary>transfers</summary>",
		`<p class="crumb">ops / transfers / <a href="/p/shop">`)

	_, body = get(h, "/")
	if strings.Count(body, `<details class="nav-group" open>`) != 3 {
		t.Error("main page should open every folder")
	}
	mustContain(t, body, `<span class="muted">ops / transfers /</span> <a href="/p/shop">`)
}
