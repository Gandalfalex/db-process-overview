package server

import (
	"strings"
	"testing"
)

func TestLayoutPage(t *testing.T) {
	fx := &fakeExec{res: refRows()}
	code, body := page(t, fx, "/p/shop/stuck-orders?hours=4")
	if code != 200 {
		t.Fatal(code)
	}
	if len(fx.runs) != 2 { // stuck and errors-today; transfer-prot needs order_id
		t.Errorf("ran %d queries, want 2", len(fx.runs))
	}
	mustContain(t, body,
		"<h1>Stuck orders</h1>", `<a href="/p/shop">Shop</a>`,
		`<div class="layout-row" style="grid-template-columns: repeat(3, minmax(0, 1fr))">`,
		`<div class="layout-cell" style="grid-column: span 2">`, `<div class="layout-cell" style="grid-column: span 1">`,
		`id="q-stuck"`, `id="q-errors-today"`, `id="q-transfer-prot"`, "Needs <strong>order_id</strong>",
		// the link target is on the page: stay on it
		`href="/p/shop/stuck-orders?hours=4&amp;order_id=42#q-transfer-prot"`,
		`action="/p/shop/stuck-orders"`, `name="hours"`, `name="order_id"`,
		// sidebar: the page is current, the project link is not
		`<a href="/p/shop/stuck-orders" aria-current="page">Stuck orders</a>`)
	if strings.Contains(body, `id="q-status-today"`) || strings.Contains(body, `name="days"`) {
		t.Error("query or param from outside the page shown")
	}
	if strings.Contains(body, `<a href="/p/shop" aria-current`) {
		t.Error("project link marked current on a page")
	}

	_, body = page(t, &fakeExec{res: refRows()}, "/p/shop")
	mustContain(t, body, `Pages: <a href="/p/shop/stuck-orders">Stuck orders</a>`)

	code, _ = page(t, &fakeExec{}, "/p/shop/nope")
	if code != 404 {
		t.Errorf("unknown page: %d", code)
	}
}
