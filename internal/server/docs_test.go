package server

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
)

func docOf(t *testing.T, h http.Handler, path string) (d docView) {
	t.Helper()
	code, body := get(h, path)
	if err := json.Unmarshal([]byte(body), &d); code != 200 || err != nil {
		t.Fatalf("%s: %d %v", path, code, err)
	}
	return d
}

func TestDocs(t *testing.T) {
	h := setup(t, &fakeExec{}, WithDocs(os.DirFS("../../docs")))
	index := docOf(t, h, "/api/docs")
	mustContain(t, index.HTML, "<h1", "runbook docs", `href="/docs/charts"`)
	if p := index.Pages; p[0].Href != "/docs" || p[1].Href != "/docs/app" {
		t.Errorf("%+v", p)
	}
	charts := docOf(t, h, "/api/docs/charts")
	mustContain(t, charts.HTML, `id="checking-a-chart"`, "<table>")
	if charts.Title != "Charts" || strings.Contains(charts.HTML, `href="../`) || strings.Contains(charts.HTML, `.md"`) {
		t.Error("links out of the docs or to .md files left")
	}
	mustContain(t, docOf(t, h, "/api/docs/app").HTML, `href="/docs/projects#connections-env"`)
	for _, bad := range []string{"/api/docs/README", "/api/docs/nope", "/api/docs/..%2fgo.mod"} {
		if code, _ := get(h, bad); code != 404 {
			t.Errorf("%s: %d", bad, code)
		}
	}
	if code, _ := get(setup(t, &fakeExec{}), "/api/docs"); code != 404 {
		t.Errorf("without docs: %d", code)
	}
}

// Every page of docs/ is linked from the index, and every link between
// the pages points to one that exists.
func TestDocsLinks(t *testing.T) {
	h := setup(t, &fakeExec{}, WithDocs(os.DirFS("../../docs")))
	files, _ := os.ReadDir("../../docs")
	index, _ := os.ReadFile("../../docs/README.md")
	for _, f := range files {
		if f.Name() != "README.md" && !strings.Contains(string(index), "("+f.Name()+")") {
			t.Errorf("%s is not in docs/README.md", f.Name())
		}
		path := "/api/docs"
		if name := strings.TrimSuffix(f.Name(), ".md"); name != "README" {
			path += "/" + name
		}
		html := docOf(t, h, path).HTML
		for _, m := range mdLink.FindAllStringSubmatch(html, -1) {
			t.Errorf("%s: unrewritten link %s", f.Name(), m[0])
		}
		for _, href := range regexp.MustCompile(`href="(/docs[^"#]*)(#[^"]*)?"`).FindAllStringSubmatch(html, -1) {
			code, body := get(h, "/api"+href[1])
			var d docView
			if json.Unmarshal([]byte(body), &d); code != 200 {
				t.Errorf("%s links to %s: %d", f.Name(), href[1], code)
				continue
			}
			if href[2] != "" && !strings.Contains(d.HTML, `id="`+href[2][1:]+`"`) {
				t.Errorf("%s links to %s%s: no such heading", f.Name(), href[1], href[2])
			}
		}
	}
}
