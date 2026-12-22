package server

import (
	"bytes"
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

func refRows() *exec.Result {
	return &exec.Result{
		Columns: []exec.Column{{Name: "REF_ID", Type: "NUMBER"}, {Name: "STATUS", Type: "NUMBER"}},
		Rows:    [][]any{{"42", "300"}},
	}
}

func TestBoardRunsReadyQueries(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	code, body := page(t, fx, "/p/shop?hours=4")
	if code != 200 {
		t.Fatal(code)
	}
	// transfer-prot needs order_id, everything else runs
	set, _ := project.LoadDir("testdata/projects")
	if want := len(set.Project("shop").Queries) - 1; len(fx.runs) != want {
		t.Errorf("ran %d queries, want %d", len(fx.runs), want)
	}
	mustContain(t, body,
		`id="q-transfer-prot"`, "Needs <strong>order_id</strong>",
		// the stuck query's link stays on the board, keeps hours, jumps to the panel
		`href="/p/shop?hours=4&amp;order_id=42#q-transfer-prot"`,
		`href="/q/shop/stuck?hours=4"`, // Open ↗
		`name="order_id"`, `name="days"`, "Run all")
	if strings.Count(body, `name="hours"`) != 1 {
		t.Error("shared param hours should be one field")
	}
}

func TestBoardWithLinkedValue(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	_, body := page(t, fx, "/p/shop?order_id=42")
	if strings.Contains(body, "Needs <strong>order_id</strong>") {
		t.Error("transfer-prot should have run")
	}
	ran := false
	for _, r := range fx.runs {
		if strings.Contains(r.SQL, "ref_id = :order_id") {
			ran = true
		}
	}
	if !ran {
		t.Error("transfer-prot not run")
	}
}

func TestBoardUnknownProject(t *testing.T) {
	code, _ := page(t, &fakeExec{}, "/p/nope")
	if code != 404 {
		t.Fatal(code)
	}
}

func TestSQLShownWithValues(t *testing.T) {
	_, body := page(t, &fakeExec{res: refRows()}, "/q/shop/stuck?hours=4")
	mustContain(t, body, `<summary>SQL</summary>`, `<mark title="bind variable">:hours<span class="bv">4</span></mark>`)
	if strings.Contains(body, "Edit and run as draft") {
		t.Error("editor shown without -edit")
	}
}

func TestSidebar(t *testing.T) {
	dir := t.TempDir()
	src, _ := os.ReadFile("testdata/projects/shop.yaml")
	os.WriteFile(filepath.Join(dir, "shop.yaml"), src, 0o644)
	os.WriteFile(filepath.Join(dir, "opal.yaml"), []byte(`
project: opal
datasources: { prod: { dsn_env: OPAL_DSN } }
queries:
  backlog:
    title: Open backlog
    sql: SELECT 1 AS n FROM dual
`), 0o644)
	set, err := project.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	h := New(func() *project.Set { return set }, &fakeExec{res: refRows()}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return "x" }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/q/shop/stuck", nil))
	body := rec.Body.String()
	mustContain(t, body, `class="nav-search"`, `<section class="nav-project current">`,
		`<section class="nav-project" data-collapsed>`, `data-search="opal  backlog open backlog `, `href="/p/opal"`)
}

func draftServer(t *testing.T, fx *fakeExec, edit bool) (http.Handler, *bytes.Buffer) {
	t.Helper()
	set, err := project.LoadDir("testdata/projects")
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	h := New(func() *project.Set { return set }, fx, slog.New(slog.NewTextHandler(&logs, nil)),
		WithEnv(func(string) string { return "oracle://x" }), WithEdit(edit))
	return h, &logs
}

func postDraft(t *testing.T, h http.Handler, form url.Values, site string) (int, string) {
	t.Helper()
	req := httptest.NewRequest("POST", "/q/shop/transfer-prot/draft", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Forwarded-Email", "felix@example.test")
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

const draftSQL = "SELECT timeean, next_state FROM transfer_prot WHERE ref_id = :order_id AND status = 900"

func TestDraftOffByDefault(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	h, _ := draftServer(t, fx, false)
	code, _ := postDraft(t, h, url.Values{"sql": {draftSQL}, "order_id": {"1"}}, "same-origin")
	if code != 404 || len(fx.runs) != 0 {
		t.Fatalf("%d, %d runs", code, len(fx.runs))
	}
}

func TestDraftOnlyFromOwnPages(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	h, _ := draftServer(t, fx, true)
	for _, site := range []string{"cross-site", "same-site", ""} {
		code, _ := postDraft(t, h, url.Values{"sql": {draftSQL}, "order_id": {"1"}}, site)
		if code != 403 {
			t.Errorf("Sec-Fetch-Site %q: %d", site, code)
		}
	}
	// a GET never runs a draft
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/q/shop/transfer-prot/draft?sql=x", nil))
	if rec.Code == 200 || len(fx.runs) != 0 {
		t.Errorf("GET: %d, %d runs", rec.Code, len(fx.runs))
	}
}

func TestDraftRuns(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	h, logs := draftServer(t, fx, true)
	code, body := postDraft(t, h, url.Values{"sql": {draftSQL + ";"}, "order_id": {"42"}}, "same-origin")
	if code != 200 || len(fx.runs) != 1 {
		t.Fatalf("%d, %d runs\n%s", code, len(fx.runs), body)
	}
	if fx.got.SQL != draftSQL {
		t.Errorf("ran %q", fx.got.SQL)
	}
	mustContain(t, body, "Edited — not the saved query", "data-copy-text=\"sql: |", "Reset to saved",
		`:order_id<span class="bv">42</span>`)
	if strings.Contains(body, "data-copy=\"/q/") {
		t.Error("a draft must not offer a shareable link")
	}
	if l := logs.String(); !strings.Contains(l, "draft run") || !strings.Contains(l, "felix@example.test") || !strings.Contains(l, "status = 900") {
		t.Errorf("not logged: %s", l)
	}
}

func TestDraftRefused(t *testing.T) {
	for sql, want := range map[string]string{
		"DELETE FROM transfer_prot":                     "single SELECT",
		"SELECT * FROM transfer_prot WHERE ref_id = :x": ":x, which is not a param",
		"SELECT 1 FROM dual; SELECT 2 FROM dual":        "2 statements",
		"BEGIN DELETE FROM transfer_prot; END;":         "procedural block",
	} {
		fx := &fakeExec{res: refRows()}
		h, _ := draftServer(t, fx, true)
		code, body := postDraft(t, h, url.Values{"sql": {sql}, "order_id": {"42"}}, "same-origin")
		if code != 422 || len(fx.runs) != 0 || !strings.Contains(body, want) || !strings.Contains(body, "Draft refused") {
			t.Errorf("%q: %d, %d runs, want %q", sql, code, len(fx.runs), want)
		}
	}
}

func TestEditorShownWithEdit(t *testing.T) {
	h, _ := draftServer(t, &fakeExec{res: refRows()}, true)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/q/shop/transfer-prot?order_id=42", nil))
	mustContain(t, rec.Body.String(), "Edit and run as draft", `action="/q/shop/transfer-prot/draft"`,
		`<input type="hidden" name="order_id" value="42">`)
}

func TestBoardKeepsPinnedDatasource(t *testing.T) {
	src, err := os.ReadFile("testdata/projects/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// pin status-today to test
	pinned := strings.Replace(string(src), "    title: Status distribution today\n", "    title: Status distribution today\n    datasource: test\n", 1)
	if pinned == string(src) {
		t.Fatal("fixture changed: status-today not found")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "shop.yaml"), []byte(pinned), 0o644)
	set, err := project.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"SHOP_PROD_DSN": "oracle://prod", "SHOP_TEST_DSN": "oracle://test"}
	fx := &fakeExec{res: refRows()}
	h := New(func() *project.Set { return set }, fx, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(k string) string { return env[k] }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/p/shop?hours=4&datasource=prod", nil))
	if rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	status := set.Project("shop").Query("status-today").SQL
	for _, r := range fx.runs {
		want := "oracle://prod"
		if r.SQL == status {
			want = "oracle://test"
		}
		if r.DSN != want {
			t.Errorf("ran %.40q on %s, want %s", r.SQL, r.DSN, want)
		}
	}
	mustContain(t, rec.Body.String(), `href="/q/shop/status-today?datasource=test"`)
}
