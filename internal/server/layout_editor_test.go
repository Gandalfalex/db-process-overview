package server

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayoutEditor(t *testing.T) {
	b := builder(t, shopFile)
	file := filepath.Join(b.dir, "shop.yaml")
	_, body := get(b.h, "/p/shop")
	mustContain(t, body, `href="/layout/shop">+ New page`)
	_, body = get(b.h, "/")
	mustContain(t, body, `href="/overview/shop">Arrange`)

	// a new page
	form := url.Values{"rev": {b.rev(t, "/layout/shop")}, "title": {"Morning check"}, "rows": {"errors-today:1 status-today:2\nstuck"}, "do": {"save"}}
	if rec := b.post("/layout/shop", form, "cross-site"); rec.Code != 403 {
		t.Fatalf("cross-site: %d", rec.Code)
	}
	rec := b.post("/layout/shop", form, "same-origin")
	if rec.Code != 303 || rec.Header().Get("Location") != "/p/shop/morning-check" {
		t.Fatalf("%d %s\n%s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	_, body = get(b.h, "/p/shop/morning-check?hours=4")
	mustContain(t, body, "<h1>Morning check</h1>", `style="grid-column: span 2"`, `id="q-stuck"`, `href="/layout/shop/morning-check">Edit page`)

	// editing it shows the rows; a bad row is refused and nothing written
	_, body = get(b.h, "/layout/shop/morning-check")
	mustContain(t, body, "errors-today:1 status-today:2\nstuck:1", `data-queries="[{&#34;id&#34;:&#34;stuck&#34;`)
	before, _ := os.ReadFile(file)
	form.Set("rev", b.rev(t, "/layout/shop/morning-check"))
	for rows, want := range map[string]string{"errors-today:4 stuck:3": "add up to 7", "nope": "does not exist", "stuck:x": "not a number"} {
		form.Set("rows", rows)
		rec = b.post("/layout/shop/morning-check", form, "same-origin")
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d, want %q", rows, rec.Code, want)
		}
	}
	if now, _ := os.ReadFile(file); string(now) != string(before) {
		t.Error("a refused layout was written")
	}

	// the overview
	rec = b.post("/overview/shop", url.Values{"rev": {b.rev(t, "/overview/shop")}, "rows": {"status-today errors-today"}}, "same-origin")
	src, _ := os.ReadFile(file)
	if rec.Code != 303 || !strings.Contains(string(src), "dashboard: [status-today, errors-today]\n") {
		t.Errorf("overview: %d\n%s", rec.Code, rec.Body)
	}
	rec = b.post("/overview/shop", url.Values{"rev": {b.rev(t, "/overview/shop")}, "rows": {"transfer-prot"}}, "same-origin")
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), "no default") {
		t.Errorf("query that needs input on the overview: %d", rec.Code)
	}

	// delete
	rec = b.post("/layout/shop/morning-check", url.Values{"rev": {b.rev(t, "/layout/shop/morning-check")}, "do": {"delete"}}, "same-origin")
	if code, _ := get(b.h, "/p/shop/morning-check"); rec.Code != 303 || code != 404 {
		t.Errorf("delete: %d, page %d", rec.Code, code)
	}
}

// "+ New query" in the layout editor comes back to it with the query.
func TestBuilderReturnsToLayout(t *testing.T) {
	b := builder(t, shopFile)
	_, body := get(b.h, "/build/shop?then=/layout/shop/stuck-orders")
	mustContain(t, body, `name="then" value="/layout/shop/stuck-orders"`, "back to the layout")
	form := url.Values{"rev": {b.rev(t, "/build/shop")}, "title": {"Errors per hour"}, "chart": {"bar"}, "sql": {"SELECT 1 AS n FROM dual"},
		"do": {"save"}, "then": {"/layout/shop/stuck-orders"}}
	rec := b.post("/build/shop", form, "same-origin")
	if rec.Code != 303 || rec.Header().Get("Location") != "/layout/shop/stuck-orders?add=errors-per-hour" {
		t.Fatalf("%d %s", rec.Code, rec.Header().Get("Location"))
	}
	for _, bad := range []string{"https://evil.example/", "//evil.example/layout/", "/q/shop/stuck", "/layout/shop?x=1"} {
		if returnTo(bad) != "" {
			t.Errorf("returns to %s", bad)
		}
	}
}
