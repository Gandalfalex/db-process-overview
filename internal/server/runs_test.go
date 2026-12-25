package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"runbook/internal/exec"
	"runbook/internal/project"
)

func refRows() *exec.Result {
	return &exec.Result{
		Columns: []exec.Column{{Name: "REF_ID", Type: "NUMBER"}, {Name: "STATUS", Type: "NUMBER"}},
		Rows:    [][]any{{"42", "300"}},
	}
}

func get(h http.Handler, path string) (int, string) {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec.Code, rec.Body.String()
}

// send is a request as the frontend makes it, from site.
func send(h http.Handler, method, path string, body any, site string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.Header.Set("X-Forwarded-Email", "felix@example.test")
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func mustContain(t *testing.T, body string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("missing %q in\n%.2000s", w, body)
		}
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) (v T) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%d: %v\n%s", rec.Code, err, rec.Body)
	}
	return v
}

const stuckRun = "/api/projects/shop/queries/stuck/run"

func slowServer(t *testing.T) (*fakeExec, http.Handler) {
	fx := &fakeExec{res: refRows(), hold: "status <> 800", release: make(chan struct{})} // the stuck query
	return fx, setup(t, fx, WithRunWait(10*time.Millisecond))
}

// A slow run is answered with a token and fetched once done, without
// running again, also when the request that started it is over.
func TestSlowRunLoadsLater(t *testing.T) {
	fx, h := slowServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("POST", stuckRun, strings.NewReader(`{"async":true,"params":{"hours":"4"}}`)).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	cancel()
	run := decode[tokenResponse](t, rec).Run
	if rec.Code != 202 || !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(run) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if code, body := get(h, "/api/runs/"+run); code != 202 || !strings.Contains(body, run) {
		t.Errorf("still running: %d %s", code, body)
	}
	close(fx.release)
	code, body := get(h, "/api/runs/"+run)
	if code != 200 {
		t.Fatal(code, body)
	}
	mustContain(t, body, `"url": "/q/shop/stuck?hours=4"`, `"REF_ID"`)
	if len(fx.runs) != 1 {
		t.Errorf("ran %d times", len(fx.runs))
	}
	if code, _ := get(h, "/api/runs/"+run); code != 404 {
		t.Errorf("second fetch: %d", code)
	}
}

func TestQuickRunIsInline(t *testing.T) {
	h := setup(t, &fakeExec{res: refRows()})
	code, out := do(t, h, "POST", stuckRun, `{"async":true}`)
	if code != 200 || out["url"] != "/q/shop/stuck?hours=2" {
		t.Errorf("%d %v", code, out)
	}
	code, out = do(t, h, "POST", "/api/projects/shop/queries/transfer-prot/run", `{"async":true}`)
	if code != 422 || out["fields"].(map[string]any)["order_id"] != "required" {
		t.Errorf("%d %v", code, out)
	}
}

func TestCancelRun(t *testing.T) {
	_, h := slowServer(t) // never released
	run := decode[tokenResponse](t, send(h, "POST", stuckRun, map[string]any{"async": true}, "")).Run
	cancel := func(site string) int { return send(h, "POST", "/api/runs/"+run+"/cancel", nil, site).Code }
	if code := cancel("cross-site"); code != 403 {
		t.Errorf("cross-site cancel: %d", code)
	}
	if code := cancel("same-origin"); code != 204 {
		t.Fatalf("cancel: %d", code)
	}
	code, body := get(h, "/api/runs/"+run)
	if code != 409 {
		t.Errorf("cancelled run: %d", code)
	}
	mustContain(t, body, "Cancelled. Run it again")
	if code := cancel("same-origin"); code != 404 {
		t.Errorf("cancel after the end: %d", code)
	}
}

// The real cache in front of the fake: runs reuse results until asked not
// to; drafts never touch it.
func TestRunsUseCache(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	set, _ := project.LoadDir("testdata/projects")
	h := New(func() *project.Set { return set }, exec.NewCache(fx, 1000), slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return "oracle://x" }), WithEdit(true))
	for i, want := range []struct {
		body   string
		cached bool
		runs   int
	}{{`{}`, false, 1}, {`{}`, true, 1}, {`{"refresh":true}`, false, 2}, {`{}`, true, 2}} {
		_, out := do(t, h, "POST", "/api/projects/shop/queries/errors-today/run", want.body)
		if out["cached"] != want.cached || len(fx.runs) != want.runs {
			t.Errorf("run %d: cached %v, %d runs", i, out["cached"], len(fx.runs))
		}
	}
	for range 2 {
		rec := send(h, "POST", "/api/projects/shop/queries/errors-today/draft",
			draftRequest{SQL: "SELECT COUNT(*) AS errors FROM transfer_prot WHERE status = 900"}, "same-origin")
		if rec.Code != 200 || decode[runResponse](t, rec).Cached {
			t.Errorf("draft: %d %s", rec.Code, rec.Body)
		}
	}
	if len(fx.runs) != 4 {
		t.Errorf("%d runs, want 4", len(fx.runs))
	}
}

func TestQuerySQL(t *testing.T) {
	h := setup(t, &fakeExec{})
	code, body := get(h, "/api/projects/shop/queries/transfer-prot/sql")
	if code != 200 {
		t.Fatal(code)
	}
	mustContain(t, body, `"text": ":order_id",`, `"bind": "ORDER_ID"`)
	var out sqlResponse
	json.Unmarshal([]byte(body), &out)
	joined := ""
	for _, p := range out.Parts {
		joined += p.Text
	}
	if joined != out.SQL {
		t.Errorf("parts do not add up to the statement: %q", joined)
	}
}

func TestTimelineNeedsTime(t *testing.T) {
	h := setup(t, &fakeExec{res: &exec.Result{
		Columns: []exec.Column{{Name: "TIMEEAN", Type: "VARCHAR2"}, {Name: "NEXT_STATE", Type: "VARCHAR2"}, {Name: "STATUS", Type: "NUMBER"}},
		Rows:    [][]any{{"x", "SENT", "300"}},
	}})
	_, out := do(t, h, "POST", "/api/projects/shop/queries/transfer-prot/run", `{"params":{"order_id":"1"}}`)
	if w := out["warnings"].([]any); w[0] != "shown as table: timeline needs a DATE or TIMESTAMP column, TIMEEAN is VARCHAR2" {
		t.Error(w)
	}
	if typ := out["chart"].(map[string]any)["type"]; typ != "table" {
		t.Error(typ)
	}
}

// --- drafts

const draftURL = "/api/projects/shop/queries/transfer-prot/draft"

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

func draft(sql string) draftRequest {
	return draftRequest{SQL: sql, Params: map[string]string{"order_id": "42"}}
}

const draftSQL = "SELECT timeean, next_state FROM transfer_prot WHERE ref_id = :order_id AND status = 900"

func TestDraftOffByDefault(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	h, _ := draftServer(t, fx, false)
	if rec := send(h, "POST", draftURL, draft(draftSQL), "same-origin"); rec.Code != 404 || len(fx.runs) != 0 {
		t.Fatalf("%d, %d runs", rec.Code, len(fx.runs))
	}
}

func TestDraftOnlyFromOwnPages(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	h, _ := draftServer(t, fx, true)
	for _, site := range []string{"cross-site", "same-site", ""} {
		if rec := send(h, "POST", draftURL, draft(draftSQL), site); rec.Code != 403 {
			t.Errorf("Sec-Fetch-Site %q: %d", site, rec.Code)
		}
	}
	if code, _ := get(h, draftURL+"?sql=x"); code == 200 || len(fx.runs) != 0 { // a GET never runs a draft
		t.Errorf("GET: %d, %d runs", code, len(fx.runs))
	}
}

func TestDraftRuns(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	h, logs := draftServer(t, fx, true)
	rec := send(h, "POST", draftURL, draft(draftSQL+";"), "same-origin")
	if rec.Code != 200 || len(fx.runs) != 1 || fx.got.SQL != draftSQL {
		t.Fatalf("%d, ran %q\n%s", rec.Code, fx.got.SQL, rec.Body)
	}
	res := decode[runResponse](t, rec)
	if res.URL != "" {
		t.Error("a draft must not offer a shareable link")
	}
	if !strings.HasPrefix(res.DraftYAML, "sql: |\n  SELECT") || len(res.SQL) != 3 || res.Params["order_id"] != "42" {
		t.Errorf("%+v", res)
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
		rec := send(h, "POST", draftURL, draft(sql), "same-origin")
		if out := decode[errorResponse](t, rec); rec.Code != 422 || len(fx.runs) != 0 || !strings.Contains(out.Error, want) || !out.Refused {
			t.Errorf("%q: %d, %d runs, %+v, want %q", sql, rec.Code, len(fx.runs), out, want)
		}
	}
}
