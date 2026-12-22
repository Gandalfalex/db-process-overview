package server

import (
	"strings"
	"testing"

	"runbook/internal/exec"
	"runbook/internal/project"
)

func TestDesktopPage(t *testing.T) {
	h := setup(t, &fakeExec{res: refRows()}, WithDesktop())
	_, body := get(h, "/q/shop/stuck?hours=4")
	mustContain(t, body, "Copy result", `data-history="back"`, "hours = 4")
	if strings.Contains(body, "Copy link") {
		t.Error("the app offers a link that only works on this machine")
	}
	_, body = get(setup(t, &fakeExec{res: refRows()}), "/q/shop/stuck?hours=4")
	mustContain(t, body, "Copy link")
	if strings.Contains(body, "Copy result") || strings.Contains(body, "data-history") {
		t.Error("app controls in the browser")
	}
}

func TestMarkdown(t *testing.T) {
	res := &runResponse{Project: "p", Query: "q", Datasource: "prod", Params: map[string]string{"b": "2", "a": "x|y"},
		Columns: []exec.Column{{Name: "ID"}, {Name: "MSG"}}, Rows: [][]any{{"1", "a|b\nc"}, {"2", nil}}}
	pn := &panel{Query: &project.Query{Title: "Errors"}, Result: res}
	mustContain(t, markdown(pn), "**Errors** (p/q, prod, ", "\na = x\\|y, b = 2\n", "\n| ID | MSG |\n| --- | --- |\n| 1 | a\\|b c |\n| 2 | NULL |\n")
	for range markdownRows {
		res.Rows = append(res.Rows, []any{"3", "z"})
	}
	mustContain(t, markdown(pn), "First 100 of 102 rows.")
}
