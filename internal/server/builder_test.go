package server

import (
	"encoding/json"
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

func (b *builderEnv) send(method, path string, body any) *httptest.ResponseRecorder {
	return send(b.h, method, path, body, "same-origin")
}

func (b *builderEnv) rev(t *testing.T) string {
	t.Helper()
	code, body := get(b.h, "/api/projects/shop/file")
	var f fileResponse
	if json.Unmarshal([]byte(body), &f); code != 200 || f.Rev == "" {
		t.Fatalf("%d %s", code, body)
	}
	return f.Rev
}

func (b *builderEnv) file(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(b.dir, "shop.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

const shopFile = "testdata/projects/shop.yaml"

func TestBuilderOffByDefault(t *testing.T) {
	h := setup(t, &fakeExec{res: refRows()}, WithEdit(true))
	for _, p := range []string{"/api/connections", "/api/projects/shop/builder", "/api/projects/shop/queries/stuck/builder", "/api/projects/shop/file", "/api/projects/shop/datasources"} {
		if code, _ := get(h, p); code != 404 {
			t.Errorf("%s: %d", p, code)
		}
	}
	if rec := send(h, "PUT", "/api/projects/shop/queries/stuck", map[string]any{}, "same-origin"); rec.Code != 404 {
		t.Errorf("save: %d", rec.Code)
	}
}

func TestBuilderFromNothing(t *testing.T) {
	b := builder(t)
	form := createProjectRequest{Title: "Aufträge", Datasource: "prod", Conn: connForm{Host: "db", Service: "SVC", User: "ro"}, Password: "p@/'#x"}
	rec := b.send("POST", "/api/projects", form)
	if out := decode[createProjectResponse](t, rec); rec.Code != 201 || out.Project != "auftraege" || out.Query != "connection-test" || out.Warning != "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	u, err := url.Parse(b.vars["AUFTRAEGE_PROD_DSN"])
	if err != nil {
		t.Fatal(err)
	}
	if pw, _ := u.User.Password(); pw != "p@/'#x" || u.Host != "db:1521" || u.Path != "/SVC" {
		t.Errorf("dsn %s", u)
	}
	if code, _ := do(t, b.h, "POST", "/api/projects/auftraege/queries/connection-test/run", ""); code != 200 {
		t.Error("project not loaded")
	}
	if rec := b.send("POST", "/api/projects", form); rec.Code != 422 || strings.Contains(rec.Body.String(), "#x") {
		t.Errorf("second project of that name: %d", rec.Code)
	}

	// connections: the password is not shown and stays when left empty
	b.vars["AUFTRAEGE_PROD_DSN"] += "?SSL=true"
	_, body := get(b.h, "/api/connections")
	mustContain(t, body, "AUFTRAEGE_PROD_DSN", `"service": "SVC"`)
	if strings.Contains(body, "%23x") || strings.Contains(body, "#x") {
		t.Error("password in the response")
	}
	rec = b.send("PUT", "/api/connections/AUFTRAEGE_PROD_DSN", map[string]any{"conn": connForm{Host: "db2", Port: "1522", Service: "SVC", User: "ro"}})
	u, _ = url.Parse(b.vars["AUFTRAEGE_PROD_DSN"])
	if pw, _ := u.User.Password(); rec.Code != 204 || pw != "p@/'#x" || u.Host != "db2:1522" || u.RawQuery != "SSL=true" {
		t.Errorf("%d %s", rec.Code, u)
	}
	if rec := b.send("PUT", "/api/connections/PATH", map[string]any{"conn": connForm{Host: "x"}}); rec.Code != 422 {
		t.Errorf("wrote a variable no project uses: %d", rec.Code)
	}
}

func TestBuilderPreviewAndSave(t *testing.T) {
	b := builder(t, shopFile)
	before := b.file(t)
	form := queryForm{Title: "Late orders", Chart: "table", X: "LEFTOVER",
		SQL:        "SELECT ref_id, status\r\nFROM transfer_prot  \r\nWHERE status = :status AND ref_id > :min_id",
		Params:     []buildParam{{Name: "min_id", Type: "int", Required: true, Label: "from", Test: "7"}, {Name: "gone", Type: "int"}},
		LinkColumn: "ref_id", LinkQuery: "transfer-prot"}

	rec := b.send("POST", "/api/projects/shop/preview", map[string]any{"new": true, "form": form})
	if rec.Code != 200 || len(b.fx.runs) != 1 {
		t.Fatalf("preview: %d, %d runs\n%s", rec.Code, len(b.fx.runs), rec.Body)
	}
	if res := decode[RunResult](t, rec); res.URL != "" || res.Params["min_id"] != "7" {
		t.Errorf("%+v", res)
	}
	if b.file(t) != before {
		t.Error("preview wrote the file")
	}

	// a test value that does not fit is named
	bad := form
	bad.Params = []buildParam{{Name: "min_id", Type: "int", Test: "x"}}
	rec = b.send("POST", "/api/projects/shop/preview", map[string]any{"new": true, "form": bad})
	if out := decode[errorResponse](t, rec); rec.Code != 422 || out.Error != "test values: min_id: must be a whole number" {
		t.Errorf("%d %+v", rec.Code, out)
	}

	save := saveQueryRequest{Rev: b.rev(t), Form: form}
	rec = b.send("POST", "/api/projects/shop/queries", save)
	if rec.Code != 200 || decode[saved](t, rec).ID != "late-orders" {
		t.Fatalf("save: %d\n%s", rec.Code, rec.Body)
	}
	after := b.file(t)
	if !strings.HasPrefix(after, before) {
		t.Error("something before the new query changed")
	}
	if strings.Contains(after, "LEFTOVER") || strings.Contains(after, "gone") {
		t.Error("saved a column the chart does not use, or a param not in the SQL")
	}
	code, out := do(t, b.h, "POST", "/api/projects/shop/queries/late-orders/run", `{"params":{"min_id":"1"}}`)
	if code != 200 || out["link"].(map[string]any)["param"] != "order_id" {
		t.Errorf("%d %v", code, out["link"])
	}

	// the form was opened before that save; saving again is meant
	save.Form.Title = "Other"
	rec = b.send("POST", "/api/projects/shop/queries", save)
	stale := decode[errorResponse](t, rec)
	if rec.Code != 409 || !strings.Contains(stale.Error, "changed since") || stale.Rev != b.rev(t) {
		t.Errorf("stale form: %d %+v", rec.Code, stale)
	}
	save.Rev, save.Form.Title = stale.Rev, "Late orders"
	if rec = b.send("POST", "/api/projects/shop/queries", save); rec.Code != 422 || !strings.Contains(rec.Body.String(), "already") {
		t.Errorf("overwrote an existing query: %d", rec.Code)
	}
}

func TestBuilderRefusesAndEdits(t *testing.T) {
	b := builder(t, shopFile)
	form := queryForm{Title: "Errors", Chart: "stat", Y: "ERRORS", Dashboard: true, SQL: "DELETE FROM transfer_prot"}
	for _, rec := range []*httptest.ResponseRecorder{
		b.send("POST", "/api/projects/shop/preview", map[string]any{"form": form}),
		b.send("PUT", "/api/projects/shop/queries/errors-today", saveQueryRequest{Rev: b.rev(t), Form: form}),
	} {
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), "single SELECT") {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
	}
	if len(b.fx.runs) != 0 {
		t.Fatal("ran a DELETE")
	}
	form.SQL, form.Dashboard, form.ID = "SELECT 5 AS errors FROM dual", false, "renamed" // the id of a saved query stays
	if rec := b.send("PUT", "/api/projects/shop/queries/errors-today", saveQueryRequest{Rev: b.rev(t), Form: form}); rec.Code != 200 {
		t.Fatalf("%d\n%s", rec.Code, rec.Body)
	}
	mustContain(t, b.file(t), "dashboard: [status-today, started-per-hour]\n", "SELECT 5 AS errors")
	if strings.Contains(b.file(t), "renamed") {
		t.Error("query renamed")
	}
}

func TestBuilderForm(t *testing.T) {
	b := builder(t, shopFile)
	_, body := get(b.h, "/api/projects/shop/queries/stuck/builder")
	var out builderResponse
	json.Unmarshal([]byte(body), &out)
	if f := out.Form; f.ID != "stuck" || f.LinkQuery != "transfer-prot" || f.Params[0].Default != "2" || out.Rev != b.rev(t) {
		t.Errorf("%s", body)
	}
	_, body = get(b.h, "/api/projects/shop/builder")
	mustContain(t, body, `"chart": "table"`, `"params": []`)
	rec := b.send("POST", "/api/binds", map[string]string{"sql": "SELECT ':no' FROM t WHERE a = :Hours AND b = :other -- :nope"})
	if got := strings.Join(decode[[]string](t, rec), ","); got != "hours,other" {
		t.Error(got)
	}
}

// A preview says what could make its chart misleading.
func TestPreviewAdvice(t *testing.T) {
	b := builder(t, shopFile)
	b.fx.res = &exec.Result{Columns: []exec.Column{{Name: "STATE", Type: "VARCHAR2"}, {Name: "N", Type: "NUMBER"}},
		Rows: [][]any{{"a", "1"}, {"a", "2"}}}
	rec := b.send("POST", "/api/projects/shop/preview", map[string]any{"new": true,
		"form": queryForm{Title: "x", SQL: "SELECT state, COUNT(*) n FROM t GROUP BY state", Chart: "bar"}})
	if adv := decode[RunResult](t, rec).Advice; len(adv) == 0 || !strings.Contains(adv[0], "GROUP BY STATE") {
		t.Errorf("%d %v", rec.Code, adv)
	}
}

func TestPagesAndDashboard(t *testing.T) {
	b := builder(t, shopFile)
	const pages = "/api/projects/shop/pages"
	ref := func(q string, w int) project.PanelRef { return project.PanelRef{Query: q, Width: w} }
	page := savePageRequest{Rev: b.rev(t), Title: "Morning check",
		Rows: [][]project.PanelRef{{ref("errors-today", 1), ref("status-today", 2)}, {}, {ref("stuck", 1)}}}
	rec := b.send("POST", pages, page)
	if rec.Code != 200 || decode[saved](t, rec).ID != "morning-check" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	shop := appOf(t, b.h).Root.Projects[0]
	if pg := shop.Pages[1]; pg.Title != "Morning check" || len(pg.Rows) != 2 || pg.Rows[0][1] != ref("status-today", 2) {
		t.Errorf("%+v", pg)
	}

	// a bad row is refused and nothing written
	before := b.file(t)
	page.Rev = b.rev(t)
	for want, rows := range map[string][][]project.PanelRef{
		"add up to 7":    {{ref("errors-today", 4), ref("stuck", 3)}},
		"does not exist": {{ref("nope", 1)}},
	} {
		page.Rows = rows
		if rec = b.send("PUT", pages+"/morning-check", page); rec.Code != 422 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%d %s, want %q", rec.Code, rec.Body, want)
		}
	}
	if rec = b.send("PUT", pages+"/nope", page); rec.Code != 404 {
		t.Errorf("unknown page: %d", rec.Code)
	}
	if b.file(t) != before {
		t.Error("a refused layout was written")
	}

	// the overview
	dash := func(ids ...string) *httptest.ResponseRecorder {
		return b.send("PUT", "/api/projects/shop/dashboard", map[string]any{"rev": b.rev(t), "queries": ids})
	}
	if rec = dash("status-today", "errors-today"); rec.Code != 204 || !strings.Contains(b.file(t), "dashboard: [status-today, errors-today]\n") {
		t.Errorf("overview: %d\n%s", rec.Code, rec.Body)
	}
	if rec = dash("transfer-prot"); rec.Code != 422 || !strings.Contains(rec.Body.String(), "without input") {
		t.Errorf("query that needs input on the overview: %d", rec.Code)
	}

	// delete
	if rec = b.send("DELETE", pages+"/morning-check?rev=0", nil); rec.Code != 409 {
		t.Errorf("stale delete: %d", rec.Code)
	}
	if rec = b.send("DELETE", pages+"/morning-check?rev="+b.rev(t), nil); rec.Code != 204 || len(appOf(t, b.h).Root.Projects[0].Pages) != 1 {
		t.Errorf("delete: %d", rec.Code)
	}
}

// An edit made outside is in the form as soon as its revision is, also
// before the server took it over; so saving cannot undo it unseen.
func TestFormIsAsFresh(t *testing.T) {
	b := builder(t, shopFile)
	src := strings.Replace(b.file(t), "title: Errors today", "title: Changed outside", 1)
	os.WriteFile(filepath.Join(b.dir, "shop.yaml"), []byte(src), 0o644)
	_, body := get(b.h, "/api/projects/shop/queries/errors-today/builder")
	mustContain(t, body, `"title": "Changed outside"`)
	_, body = get(b.h, "/api/projects/shop/file")
	mustContain(t, body, `"title": "Changed outside"`)
	os.WriteFile(filepath.Join(b.dir, "shop.yaml"), []byte("nope: 1"), 0o644)
	if code, body := get(b.h, "/api/projects/shop/file"); code != 422 || !strings.Contains(body, "field nope not found") {
		t.Errorf("broken file: %d %s", code, body)
	}
}

// a_b and a-b would share a variable: the second must not replace the
// connection of the first.
func TestConnectionNotTakenOver(t *testing.T) {
	b := builder(t)
	form := createProjectRequest{Name: "a-b", Datasource: "prod", Conn: connForm{Host: "one", Service: "S", User: "u"}, Password: "p"}
	if rec := b.send("POST", "/api/projects", form); rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	form.Name, form.Conn.Host = "a_b", "two"
	rec := b.send("POST", "/api/projects", form)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "A_B_PROD_DSN is in use") || !strings.Contains(b.vars["A_B_PROD_DSN"], "@one:") {
		t.Errorf("%d %s %s", rec.Code, rec.Body, b.vars["A_B_PROD_DSN"])
	}
}
