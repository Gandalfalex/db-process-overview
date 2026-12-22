package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"runbook/internal/exec"
)

func page(t *testing.T, fx *fakeExec, path string) (int, string) {
	t.Helper()
	h := setup(t, fx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec.Code, rec.Body.String()
}

func mustContain(t *testing.T, body string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("page lacks %q", w)
		}
	}
}

func TestHomePage(t *testing.T) {
	code, body := page(t, &fakeExec{res: refRows()}, "/")
	if code != 200 {
		t.Fatal(code)
	}
	mustContain(t, body, `href="/q/shop/stuck"`, "Transfer protocol of one order", "/static/style.css")
}

func TestQueryPageWaitsForRequired(t *testing.T) {
	fx := &fakeExec{}
	code, body := page(t, fx, "/q/shop/transfer-prot")
	if code != 200 || fx.got.SQL != "" {
		t.Fatalf("should not run without order_id: %d %q", code, fx.got.SQL)
	}
	mustContain(t, body, `name="order_id"`, "required", "Fill in the parameters")
}

func TestQueryPageRunsWithLinks(t *testing.T) {
	fx := &fakeExec{res: &exec.Result{
		Columns: []exec.Column{{Name: "REF_ID", Type: "NUMBER"}, {Name: "STATUS", Type: "NUMBER"}, {Name: "NOTE", Type: "VARCHAR2"}},
		Rows:    [][]any{{"900000000000000002", "300", nil}},
	}}
	code, body := page(t, fx, "/q/shop/stuck?hours=4&datasource=test")
	if code != 200 || fx.got.DSN != "oracle://test" {
		t.Fatalf("%d %q", code, fx.got.DSN)
	}
	mustContain(t, body,
		`<a href="/q/shop/transfer-prot?datasource=test&amp;order_id=900000000000000002">900000000000000002</a>`,
		`<span class="null">NULL</span>`, `value="4"`, `<option selected>test</option>`,
		`data-copy="/q/shop/stuck?datasource=test&amp;hours=4"`, `class="num"`)
}

func TestQueryPageParamError(t *testing.T) {
	fx := &fakeExec{}
	code, body := page(t, fx, "/q/shop/transfer-prot?order_id=abc")
	if code != 422 || fx.got.SQL != "" {
		t.Fatalf("%d", code)
	}
	mustContain(t, body, `class="invalid"`, "does not match")
}

func TestQueryPageDBError(t *testing.T) {
	code, body := page(t, &fakeExec{err: errString("ORA-00942: table or view does not exist")}, "/q/shop/status-today")
	if code != 502 {
		t.Fatal(code)
	}
	mustContain(t, body, "Query failed", "ORA-00942")
}

func TestQueryPagePlannedChart(t *testing.T) {
	fx := &fakeExec{res: &exec.Result{Columns: []exec.Column{{Name: "STATUS"}, {Name: "CNT"}}, Rows: [][]any{{"800", "3"}}}}
	_, body := page(t, fx, "/q/shop/status-today")
	mustContain(t, body, `class="chart chart-bar"`, `data-chart="{&#34;type&#34;:&#34;bar&#34;`,
		"/static/vendor/echarts/echarts.min.js", "<summary>Table</summary>")
}

func TestNotFoundPages(t *testing.T) {
	for _, path := range []string{"/q/nope/x", "/q/shop/nope", "/nothing"} {
		code, _ := page(t, &fakeExec{}, path)
		if code != 404 {
			t.Errorf("%s: %d", path, code)
		}
	}
}

func TestStatic(t *testing.T) {
	code, body := page(t, &fakeExec{}, "/static/app.js")
	if code != 200 || !strings.Contains(body, "sortBy") {
		t.Errorf("%d", code)
	}
}

func TestTimelineNeedsTime(t *testing.T) {
	fx := &fakeExec{res: &exec.Result{
		Columns: []exec.Column{{Name: "TIMEEAN", Type: "VARCHAR2"}, {Name: "NEXT_STATE", Type: "VARCHAR2"}, {Name: "STATUS", Type: "NUMBER"}},
		Rows:    [][]any{{"x", "SENT", "300"}},
	}}
	_, body := page(t, fx, "/q/shop/transfer-prot?order_id=1")
	mustContain(t, body, "timeline needs a DATE or TIMESTAMP column, TIMEEAN is VARCHAR2")
	if strings.Contains(body, "data-chart") {
		t.Error("chart drawn despite fallback")
	}
}

func TestTimelineChart(t *testing.T) {
	fx := &fakeExec{res: &exec.Result{
		Columns: []exec.Column{{Name: "TIMEEAN", Type: "DATE"}, {Name: "TIMENEU", Type: "DATE"}, {Name: "NEXT_STATE", Type: "VARCHAR2"}, {Name: "STATUS", Type: "NUMBER"}},
		Rows:    [][]any{{"2026-12-11 10:00:00", "2026-12-11 10:05:00", "SENT", "300"}},
	}}
	_, body := page(t, fx, "/q/shop/transfer-prot?order_id=1")
	mustContain(t, body, `class="chart chart-timeline"`, `&#34;color&#34;:&#34;STATUS&#34;`)
}

func TestQueryPageUnknownParamShown(t *testing.T) {
	fx := &fakeExec{}
	code, body := page(t, fx, "/q/shop/stuck?hours=4&utm_source=mail")
	if code != 422 || fx.got.SQL != "" {
		t.Fatalf("%d", code)
	}
	mustContain(t, body, "Query failed", "utm_source: unknown parameter")
}

func TestQueryPageParamCaseInsensitive(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	code, body := page(t, fx, "/q/shop/transfer-prot?ORDER_ID=42")
	if code != 200 || fx.got.SQL == "" {
		t.Fatalf("should run with ORDER_ID: %d", code)
	}
	mustContain(t, body, `value="42"`)
}
