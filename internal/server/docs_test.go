package server

import (
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestDocs(t *testing.T) {
	h := setup(t, &fakeExec{res: refRows()}, WithDocs(os.DirFS("../../docs")))
	_, body := get(h, "/docs")
	mustContain(t, body, "<h1", "runbook docs", `href="/docs/charts"`, `aria-current="page">Overview`)
	_, body = get(h, "/docs/charts")
	mustContain(t, body, `id="checking-a-chart"`, "<table>", `aria-current="page">Charts`)
	_, body2 := get(h, "/docs/app")
	mustContain(t, body2, `href="/docs/projects#connections-env"`)
	if strings.Contains(body, `href="../`) || strings.Contains(body, `.md"`) {
		t.Error("links out of the docs or to .md files left")
	}
	for _, bad := range []string{"/docs/README", "/docs/nope", "/docs/..%2fgo.mod"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", bad, nil))
		if rec.Code != 404 {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	// without docs there is no page and no link
	_, body = get(setup(t, &fakeExec{res: refRows()}), "/")
	if strings.Contains(body, `href="/docs"`) {
		t.Error("docs link without docs")
	}
}

// Every page of docs/ is linked from the index, and every link between
// the pages points to one that exists.
func TestDocsLinks(t *testing.T) {
	h := setup(t, &fakeExec{res: refRows()}, WithDocs(os.DirFS("../../docs")))
	files, _ := os.ReadDir("../../docs")
	index, _ := os.ReadFile("../../docs/README.md")
	for _, f := range files {
		if f.Name() != "README.md" && !strings.Contains(string(index), "("+f.Name()+")") {
			t.Errorf("%s is not in docs/README.md", f.Name())
		}
		name := strings.TrimSuffix(f.Name(), ".md")
		if name == "README" {
			name = ""
		}
		_, body := get(h, "/docs/"+name)
		for _, m := range mdLink.FindAllStringSubmatch(body, -1) {
			t.Errorf("%s: unrewritten link %s", f.Name(), m[0])
		}
		for _, href := range regexpAll(`href="(/docs[^"#]*)(#[^"]*)?"`, body) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", href[1], nil))
			if rec.Code != 200 {
				t.Errorf("%s links to %s: %d", f.Name(), href[1], rec.Code)
				continue
			}
			if href[2] != "" && !strings.Contains(rec.Body.String(), `id="`+href[2][1:]+`"`) {
				t.Errorf("%s links to %s%s: no such heading", f.Name(), href[1], href[2])
			}
		}
	}
}

func regexpAll(re, s string) [][]string { return regexp.MustCompile(re).FindAllStringSubmatch(s, -1) }
