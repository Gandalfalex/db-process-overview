package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"runbook/internal/exec"
	"runbook/internal/project"
)

type fakeExec struct {
	got exec.Request
	res *exec.Result
	err error
}

func (f *fakeExec) Run(_ context.Context, req exec.Request) (*exec.Result, error) {
	f.got = req
	return f.res, f.err
}

func setup(t *testing.T, fx *fakeExec) http.Handler {
	t.Helper()
	src, err := os.ReadFile("../../projects/linx.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "linx.yaml"), src, 0o644)
	set, err := project.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"LINX_PROD_DSN": "oracle://prod", "LINX_TEST_DSN": "oracle://test"}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(func() *project.Set { return set }, fx, log, WithEnv(func(k string) string { return env[k] }))
}

func do(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if strings.HasPrefix(strings.TrimSpace(rec.Body.String()), "{") {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("bad JSON: %v\n%s", err, rec.Body)
		}
	}
	return rec.Code, out
}

func TestListProjects(t *testing.T) {
	h := setup(t, &fakeExec{})
	req := httptest.NewRequest("GET", "/api/projects", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out []projectJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 {
		t.Fatalf("%d %v", rec.Code, err)
	}
	if len(out) != 1 || out[0].Name != "linx" || len(out[0].Queries) != 3 || out[0].Queries[0].ID != "stuck" {
		t.Fatalf("unexpected: %+v", out)
	}
	if p := out[0].Queries[0].Params[0]; p.Name != "hours" || *p.Default != "2" {
		t.Errorf("param: %+v", p)
	}
	if strings.Contains(rec.Body.String(), "oracle://") || strings.Contains(rec.Body.String(), "DSN") {
		t.Error("DSN or its env name leaked into the listing")
	}
}

func TestRun(t *testing.T) {
	fx := &fakeExec{res: &exec.Result{
		Columns:  []exec.Column{{Name: "TIMEEAN", Type: "DATE"}, {Name: "TIMENEU", Type: "DATE"}, {Name: "NEXT_STATE", Type: "VARCHAR2"}, {Name: "STATUS", Type: "NUMBER"}},
		Rows:     [][]any{{"2026-12-11 10:00:00", "2026-12-11 10:05:00", "SENT", "800"}},
		Duration: 42 * time.Millisecond,
	}}
	h := setup(t, fx)
	code, out := do(t, h, "POST", "/api/projects/linx/queries/transfer-prot/run", `{"params":{"order_id":123456}}`)
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	if fx.got.DSN != "oracle://prod" || fx.got.MaxRows != 5000 || fx.got.Timeout != 30*time.Second {
		t.Errorf("request: %+v", fx.got)
	}
	if a := fx.got.Args[0].(sql.NamedArg); a.Name != "order_id" || a.Value != "123456" {
		t.Errorf("bind: %+v", a)
	}
	if out["url"] != "/q/linx/transfer-prot?order_id=123456" {
		t.Errorf("url: %v", out["url"])
	}
	chart := out["chart"].(map[string]any)
	if chart["type"] != "timeline" || chart["x"] != "TIMEEAN" || chart["color"] != "STATUS" {
		t.Errorf("chart: %v", chart)
	}
	if out["duration_ms"] != 42.0 || out["warnings"] != nil {
		t.Errorf("duration/warnings: %v %v", out["duration_ms"], out["warnings"])
	}
}

func TestRunOtherDatasourceAndFallback(t *testing.T) {
	fx := &fakeExec{res: &exec.Result{Columns: []exec.Column{{Name: "STATUS"}}, Rows: [][]any{{"800"}}, Truncated: true}}
	h := setup(t, fx)
	code, out := do(t, h, "POST", "/api/projects/linx/queries/status-today/run", `{"datasource":"test"}`)
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	if fx.got.DSN != "oracle://test" || out["url"] != "/q/linx/status-today?datasource=test" {
		t.Errorf("datasource: %s %v", fx.got.DSN, out["url"])
	}
	if out["chart"].(map[string]any)["type"] != "table" || len(out["warnings"].([]any)) != 2 {
		t.Errorf("want table fallback and truncation warning: %v %v", out["chart"], out["warnings"])
	}
}

func TestRunDefaultsAndLink(t *testing.T) {
	fx := &fakeExec{res: &exec.Result{Columns: []exec.Column{{Name: "REF_ID"}, {Name: "STATUS"}}}}
	h := setup(t, fx)
	code, out := do(t, h, "POST", "/api/projects/linx/queries/stuck/run", "")
	if code != 200 {
		t.Fatalf("%d %v", code, out)
	}
	if out["url"] != "/q/linx/stuck?hours=2" || out["link"].(map[string]any)["query"] != "transfer-prot" {
		t.Errorf("url/link: %v %v", out["url"], out["link"])
	}
	if rows := out["rows"].([]any); len(rows) != 0 {
		t.Errorf("rows should be [], got %v", rows)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name, path, body string
		exec             error
		code             int
		want             string
	}{
		{"unknown project", "/api/projects/nope/queries/stuck/run", "", nil, 404, "unknown project"},
		{"unknown query", "/api/projects/linx/queries/nope/run", "", nil, 404, "no query"},
		{"bad json", "/api/projects/linx/queries/stuck/run", "{", nil, 400, "request body"},
		{"unknown body key", "/api/projects/linx/queries/stuck/run", `{"param":{}}`, nil, 400, "unknown field"},
		{"missing required", "/api/projects/linx/queries/transfer-prot/run", `{}`, nil, 422, "order_id: required"},
		{"pattern", "/api/projects/linx/queries/transfer-prot/run", `{"params":{"order_id":"12;drop"}}`, nil, 422, "does not match"},
		{"bad datasource", "/api/projects/linx/queries/stuck/run", `{"datasource":"dev"}`, nil, 400, "unknown data source"},
		{"db error", "/api/projects/linx/queries/stuck/run", "", errString("ORA-00942: table or view does not exist"), 502, "ORA-00942"},
		{"timeout", "/api/projects/linx/queries/stuck/run", "", exec.ErrTimeout, 504, "timed out"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := setup(t, &fakeExec{err: tt.exec, res: &exec.Result{}})
			code, out := do(t, h, "POST", tt.path, tt.body)
			if code != tt.code || !strings.Contains(out["error"].(string), tt.want) {
				t.Errorf("got %d %v, want %d %q", code, out, tt.code, tt.want)
			}
		})
	}
}

func TestMissingDSN(t *testing.T) {
	set, _ := project.LoadDir("../../projects")
	h := New(func() *project.Set { return set }, &fakeExec{}, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return "" }))
	code, out := do(t, h, "POST", "/api/projects/linx/queries/stuck/run", "")
	if code != 503 || !strings.Contains(out["error"].(string), "LINX_PROD_DSN is not set") {
		t.Errorf("%d %v", code, out)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
