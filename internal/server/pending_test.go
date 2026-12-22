package server

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"runbook/internal/project"
)

// A slow query does not hold up the page: it is sent as a placeholder and
// fetched from /panel/{token} once done, without running again.
func TestSlowPanelLoadsLater(t *testing.T) {
	fx := &fakeExec{res: refRows(), hold: "status <> 800", release: make(chan struct{})} // the stuck query
	set, _ := project.LoadDir("testdata/projects")
	h := New(func() *project.Set { return set }, fx, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return "x" }), WithInlineWait(20*time.Millisecond))

	start := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("GET", "/p/shop?hours=4", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	cancel() // the browser has the page; the query must keep running
	if time.Since(start) > 2*time.Second || rec.Code != 200 {
		t.Fatalf("page waited for the slow query: %v %d", time.Since(start), rec.Code)
	}
	body := rec.Body.String()
	m := regexp.MustCompile(`data-load="(/panel/[0-9a-f]{32})"`).FindAllStringSubmatch(body, -1)
	if len(m) != 1 {
		t.Fatalf("want one placeholder, got %d", len(m))
	}
	mustContain(t, body, `id="q-stuck"`, "Running…", `href="/q/shop/stuck?hours=4">open the query`,
		`id="q-status-today"`, "<strong>1</strong> rows") // the fast ones are inline
	stuck := body[strings.Index(body, `id="q-stuck"`):]
	stuck = stuck[:strings.Index(stuck, "</section>")]
	if strings.Contains(stuck, "<table") || !strings.Contains(stuck, "data-load") {
		t.Errorf("the slow panel should be a placeholder: %s", stuck)
	}

	runsBefore := func() int { fx.mu.Lock(); defer fx.mu.Unlock(); return len(fx.runs) }()
	got := make(chan string)
	go func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", m[0][1], nil))
		got <- rec.Body.String()
	}()
	time.Sleep(20 * time.Millisecond)
	close(fx.release)
	frag := <-got
	mustContain(t, frag, `<section class="card panel" id="q-stuck">`,
		`href="/p/shop?hours=4&amp;order_id=42#q-transfer-prot"`) // board links, as inline
	if strings.Contains(frag, "<html") || strings.Contains(frag, "Running…") {
		t.Errorf("fragment: %.200s", frag)
	}
	fx.mu.Lock()
	if len(fx.runs) != runsBefore+1 {
		t.Errorf("slow query ran %d more times, want 1", len(fx.runs)-runsBefore)
	}
	fx.mu.Unlock()

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", m[0][1], nil))
	if rec.Code != 404 {
		t.Errorf("second fetch of a token: %d", rec.Code)
	}
}

// A query page is sent before its query is done, too; the fragment is the
// query page's panel, not a board card.
func TestSlowQueryPageLoadsLater(t *testing.T) {
	fx := &fakeExec{res: refRows(), hold: "status <> 800", release: make(chan struct{})}
	h := setup(t, fx, WithInlineWait(20*time.Millisecond))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/q/shop/stuck?hours=4", nil))
	body := rec.Body.String()
	m := regexp.MustCompile(`data-load="(/panel/[0-9a-f]{32})"`).FindStringSubmatch(body)
	if rec.Code != 200 || m == nil {
		t.Fatalf("want a placeholder: %d %s", rec.Code, body)
	}
	mustContain(t, body, `<form class="params"`, "Running…")
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q: going back would show a spent placeholder", cc)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", m[1], nil))
	if rec.Code != 202 {
		t.Errorf("a panel still running: %d, want 202", rec.Code)
	}

	close(fx.release)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", m[1], nil))
	frag := rec.Body.String()
	mustContain(t, frag, `<div class="query-result">`, `<div class="card result" id="result">`, "Copy link", "<table")
	if strings.Contains(frag, "<html") || strings.Contains(frag, "Running…") {
		t.Errorf("fragment: %.200s", frag)
	}
}

// A running query can be stopped from its placeholder.
func TestCancelRunningPanel(t *testing.T) {
	fx := &fakeExec{res: refRows(), hold: "status <> 800", release: make(chan struct{})} // never released
	h := setup(t, fx, WithInlineWait(10*time.Millisecond))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/q/shop/stuck?hours=4", nil))
	m := regexp.MustCompile(`data-cancel="(/panel/[0-9a-f]{32}/cancel)"`).FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatal("no cancel button")
	}
	post := func(site string) int {
		req := httptest.NewRequest("POST", m[1], nil)
		req.Header.Set("Sec-Fetch-Site", site)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := post("cross-site"); code != 403 {
		t.Errorf("cross-site cancel: %d", code)
	}
	if code := post("same-origin"); code != 204 {
		t.Fatalf("cancel: %d", code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", strings.TrimSuffix(m[1], "/cancel"), nil))
	mustContain(t, rec.Body.String(), "Cancelled. Run it again")
	if code := post("same-origin"); code != 404 {
		t.Errorf("cancel after the end: %d", code)
	}
}
