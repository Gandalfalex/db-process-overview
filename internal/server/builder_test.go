package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"runbook/internal/exec"
	"runbook/internal/project"
)

type builderEnv struct {
	h    http.Handler
	dir  string
	fx   *fakeExec
	vars map[string]string
}

func builder(t *testing.T, files ...string) *builderEnv {
	t.Helper()
	b := &builderEnv{dir: t.TempDir(), fx: &fakeExec{res: refRows()}, vars: map[string]string{"SHOP_PROD_DSN": "oracle://prod"}}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(b.dir, filepath.Base(f)), src, 0o644)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store, err := project.NewStoreOrEmpty(b.dir, log)
	if err != nil {
		t.Fatal(err)
	}
	b.h = New(store.Get, b.fx, log, WithEdit(true), WithEnv(func(k string) string { return b.vars[k] }),
		WithBuilder(Files{Dir: b.dir, Reload: store.Reload, FromEnv: func(string) bool { return false },
			SetEnv: func(k, v string) error { b.vars[k] = v; return nil }}))
	return b
}

func (b *builderEnv) post(path string, form url.Values, site string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", site)
	rec := httptest.NewRecorder()
	b.h.ServeHTTP(rec, req)
	return rec
}

func (b *builderEnv) rev(t *testing.T, path string) string {
	t.Helper()
	code, body := get(b.h, path)
	m := regexp.MustCompile(`name="rev" value="([0-9a-f]+)"`).FindStringSubmatch(body)
	if code != 200 || m == nil {
		t.Fatalf("no form at %s: %d", path, code)
	}
	return m[1]
}

const shopFile = "testdata/projects/shop.yaml"

func TestBuilderOffByDefault(t *testing.T) {
	h := setup(t, &fakeExec{res: refRows()}, WithEdit(true))
	for _, p := range []string{"/new", "/connections", "/build/shop", "/build/shop/stuck"} {
		if code, _ := get(h, p); code != 404 {
			t.Errorf("%s: %d", p, code)
		}
	}
	if _, body := get(h, "/q/shop/stuck"); strings.Contains(body, "/build/") {
		t.Error("builder offered")
	}
}

func TestBuilderFromNothing(t *testing.T) {
	b := builder(t)
	_, body := get(b.h, "/")
	mustContain(t, body, "No projects yet", `href="/new"`)

	form := url.Values{"title": {"Aufträge"}, "datasource": {"prod"}, "host": {"db"}, "service": {"SVC"}, "user": {"ro"}, "password": {"p@/'#x"}}
	if rec := b.post("/new", form, "cross-site"); rec.Code != 403 {
		t.Fatalf("cross-site: %d", rec.Code)
	}
	rec := b.post("/new", form, "same-origin")
	if rec.Code != 303 || rec.Header().Get("Location") != "/q/auftraege/connection-test" {
		t.Fatalf("%d %s\n%s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	u, err := url.Parse(b.vars["AUFTRAEGE_PROD_DSN"])
	if err != nil {
		t.Fatal(err)
	}
	if pw, _ := u.User.Password(); pw != "p@/'#x" || u.Host != "db:1521" || u.Path != "/SVC" {
		t.Errorf("dsn %s", u)
	}
	if code, _ := get(b.h, "/q/auftraege/connection-test"); code != 200 {
		t.Error("project not loaded")
	}
	if rec := b.post("/new", form, "same-origin"); rec.Code != 422 || strings.Contains(rec.Body.String(), "#x") {
		t.Errorf("second project of that name: %d", rec.Code)
	}

	// connections: the password is not shown and stays when left empty
	b.vars["AUFTRAEGE_PROD_DSN"] += "?SSL=true"
	_, body = get(b.h, "/connections")
	mustContain(t, body, "AUFTRAEGE_PROD_DSN", `value="SVC"`)
	if strings.Contains(body, "%23x") || strings.Contains(body, "#x") {
		t.Error("password in the page")
	}
	rec = b.post("/connections", url.Values{"key": {"AUFTRAEGE_PROD_DSN"}, "host": {"db2"}, "port": {"1522"}, "service": {"SVC"}, "user": {"ro"}}, "same-origin")
	u, _ = url.Parse(b.vars["AUFTRAEGE_PROD_DSN"])
	if pw, _ := u.User.Password(); rec.Code != 303 || pw != "p@/'#x" || u.Host != "db2:1522" || u.RawQuery != "SSL=true" {
		t.Errorf("%d %s", rec.Code, u)
	}
	if rec := b.post("/connections", url.Values{"key": {"PATH"}, "host": {"x"}}, "same-origin"); rec.Code != 422 {
		t.Errorf("wrote a variable no project uses: %d", rec.Code)
	}
}

func TestBuilderPreviewAndSave(t *testing.T) {
	b := builder(t, shopFile)
	file := filepath.Join(b.dir, "shop.yaml")
	before, _ := os.ReadFile(file)
	form := url.Values{"rev": {b.rev(t, "/build/shop")}, "title": {"Late orders"}, "chart": {"table"}, "x": {"LEFTOVER"},
		"sql":    {"SELECT ref_id, status\r\nFROM transfer_prot  \r\nWHERE status = :status AND ref_id > :min_id"},
		"p_name": {"min_id"}, "p_type": {"int"}, "p_required": {"yes"}, "p_label": {"from"}, "p_default": {""}, "p_options": {""}, "p_pattern": {""}, "p_test": {"7"},
		"link_column": {"ref_id"}, "link_query": {"transfer-prot"}, "do": {"preview"}}

	rec := b.post("/build/shop", form, "same-origin")
	if rec.Code != 200 || len(b.fx.runs) != 1 {
		t.Fatalf("preview: %d, %d runs\n%s", rec.Code, len(b.fx.runs), rec.Body)
	}
	mustContain(t, rec.Body.String(), "<h2>Preview</h2>", `name="p_name" value="status"`, `<option>REF_ID</option>`, `value="7"`)
	if strings.Contains(rec.Body.String(), "Copy link") {
		t.Error("link to an unsaved query")
	}
	if now, _ := os.ReadFile(file); string(now) != string(before) {
		t.Error("preview wrote the file")
	}

	form.Set("do", "save")
	if rec := b.post("/build/shop", form, "same-site"); rec.Code != 403 {
		t.Fatalf("same-site: %d", rec.Code)
	}
	rec = b.post("/build/shop", form, "same-origin")
	if rec.Code != 303 || rec.Header().Get("Location") != "/q/shop/late-orders" {
		t.Fatalf("save: %d\n%s", rec.Code, rec.Body)
	}
	after, _ := os.ReadFile(file)
	if !strings.HasPrefix(string(after), string(before)) {
		t.Error("something before the new query changed")
	}
	_, body := get(b.h, "/q/shop/late-orders?min_id=1")
	mustContain(t, body, `href="/build/shop/late-orders"`, "<h1>Late orders", `href="/q/shop/transfer-prot?order_id=42"`)

	// the form was opened before that save
	form.Set("title", "Other")
	rec = b.post("/build/shop", form, "same-origin")
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "changed since") {
		t.Errorf("stale form: %d", rec.Code)
	}
	form.Set("rev", b.rev(t, "/build/shop"))
	form.Set("title", "Late orders")
	if rec = b.post("/build/shop", form, "same-origin"); rec.Code != 422 || !strings.Contains(rec.Body.String(), "already") {
		t.Errorf("overwrote an existing query: %d", rec.Code)
	}
}

func TestBuilderRefusesAndEdits(t *testing.T) {
	b := builder(t, shopFile)
	path := "/build/shop/errors-today"
	form := url.Values{"rev": {b.rev(t, path)}, "title": {"Errors"}, "chart": {"stat"}, "y": {"ERRORS"}, "dashboard": {"on"}}
	for _, do := range []string{"preview", "save"} {
		form.Set("do", do)
		form.Set("sql", "DELETE FROM transfer_prot")
		rec := b.post(path, form, "same-origin")
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), "single SELECT") || !strings.Contains(rec.Body.String(), "DELETE FROM") {
			t.Errorf("%s: %d", do, rec.Code)
		}
	}
	if len(b.fx.runs) != 0 {
		t.Fatal("ran a DELETE")
	}
	form.Set("sql", "SELECT 5 AS errors FROM dual")
	form.Del("dashboard")
	if rec := b.post(path, form, "same-origin"); rec.Code != 303 {
		t.Fatalf("%d\n%s", rec.Code, rec.Body)
	}
	src, _ := os.ReadFile(filepath.Join(b.dir, "shop.yaml"))
	mustContain(t, string(src), "dashboard: [status-today, started-per-hour]\n", "SELECT 5 AS errors")

	// from the draft editor
	rec := b.post("/build/shop/stuck", url.Values{"do": {"open"}, "sql": {"SELECT :hours AS a, :other AS b FROM dual"}}, "same-origin")
	mustContain(t, rec.Body.String(), "SELECT :hours AS a", `name="p_name" value="other"`, `name="p_default" value="2"`)
}

// A form page sent back for a POST (preview, error) is marked unsaved, so
// leaving it asks; a page opened with GET is not.
func TestUnsavedMark(t *testing.T) {
	b := builder(t, shopFile)
	_, body := get(b.h, "/build/shop")
	if strings.Contains(body, "data-unsaved") {
		t.Error("fresh form marked unsaved")
	}
	rec := b.post("/build/shop", url.Values{"title": {"x"}, "sql": {"DELETE FROM t"}, "do": {"save"}}, "same-origin")
	mustContain(t, rec.Body.String(), "data-unsaved")
}

// A preview says what could make its chart misleading.
func TestPreviewAdvice(t *testing.T) {
	b := builder(t, shopFile)
	b.fx.res = &exec.Result{Columns: []exec.Column{{Name: "STATE", Type: "VARCHAR2"}, {Name: "N", Type: "NUMBER"}},
		Rows: [][]any{{"a", "1"}, {"a", "2"}}}
	rec := b.post("/build/shop", url.Values{"title": {"x"}, "sql": {"SELECT state, COUNT(*) n FROM t GROUP BY state"}, "chart": {"bar"}, "do": {"preview"}}, "same-origin")
	mustContain(t, rec.Body.String(), "Chart check:", "GROUP BY STATE")
}
