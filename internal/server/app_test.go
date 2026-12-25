package server

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"runbook/internal/project"
)

func appOf(t *testing.T, h http.Handler) (a appResponse) {
	t.Helper()
	code, body := get(h, "/api/app")
	if err := json.Unmarshal([]byte(body), &a); code != 200 || err != nil {
		t.Fatal(code, err)
	}
	if strings.Contains(body, "oracle://") || strings.Contains(body, "DSN") {
		t.Error("DSN or its env name leaked")
	}
	return a
}

func TestAppInfo(t *testing.T) {
	a := appOf(t, setup(t, &fakeExec{}))
	if a.Desktop || a.Edit || a.Build || a.Settings || a.Docs {
		t.Errorf("something is on by default: %+v", a)
	}
	shop := a.Root.Projects[0]
	if shop.Name != "shop" || shop.Pages[0].ID != "stuck-orders" || shop.Pages[0].Rows[0][0].Width != 2 || len(shop.Dashboard) != 3 {
		t.Errorf("%+v", shop)
	}
	i := slices.IndexFunc(a.Charts, func(c project.ChartType) bool { return c.Name == project.ChartTimeline })
	if c := a.Charts[i]; !c.Drawn || !c.Wide || !slices.Contains(c.Keys, "x_end") {
		t.Errorf("%+v", c)
	}
	a = appOf(t, setup(t, &fakeExec{}, WithDesktop(), WithEdit(true), WithSettings(Settings{}), WithDocs(os.DirFS("../../docs")), WithBuilder(Files{})))
	if !a.Desktop || !a.Edit || !a.Build || !a.Settings || !a.Docs {
		t.Errorf("%+v", a)
	}
}

func TestAppFolders(t *testing.T) {
	dir := t.TempDir()
	src, _ := os.ReadFile(shopFile)
	os.MkdirAll(filepath.Join(dir, "ops", "transfers"), 0o755)
	os.WriteFile(filepath.Join(dir, "ops", "transfers", "shop.yaml"), src, 0o644)
	set, err := project.LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := appOf(t, New(func() *project.Set { return set }, &fakeExec{}, slog.New(slog.NewTextHandler(io.Discard, nil))))
	if p := a.Root.Folders[0].Folders[0].Projects[0]; p.Name != "shop" || strings.Join(p.Group, "/") != "ops/transfers" {
		t.Errorf("%+v", p)
	}
}

func TestFrontend(t *testing.T) {
	ui := fstest.MapFS{"index.html": {Data: []byte("<html>app")}, "assets/app-1a2b.js": {Data: []byte("js")}}
	h := setup(t, &fakeExec{}, func(s *Server) { s.ui = ui })
	for path, want := range map[string]struct {
		code        int
		body, cache string
	}{
		"/":                      {200, "<html>app", "no-cache"},
		"/q/shop/stuck?hours=4":  {200, "<html>app", "no-cache"}, // links in tickets
		"/p/shop/stuck-orders":   {200, "<html>app", "no-cache"},
		"/assets/app-1a2b.js":    {200, "js", "public, max-age=31536000, immutable"},
		"/assets/old.js":         {404, "", ""}, // not index.html as a script
		"/assets":                {200, "<html>app", "no-cache"},
		"/api/nope":              {404, `"error"`, "no-store"},
		"/api/projects/shop/pag": {404, `"error"`, "no-store"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want.code || !strings.Contains(rec.Body.String(), want.body) || rec.Header().Get("Cache-Control") != want.cache {
			t.Errorf("%s: %d %q %q", path, rec.Code, rec.Header().Get("Cache-Control"), rec.Body)
		}
	}
	if code, body := get(setup(t, &fakeExec{}, func(s *Server) { s.ui = fstest.MapFS{} }), "/"); code != 503 || !strings.Contains(body, "make ui") {
		t.Errorf("without a build: %d %s", code, body)
	}
}

// Every endpoint that changes something refuses other sites.
func TestOwnPagesOnly(t *testing.T) {
	b := builder(t, shopFile)
	for _, e := range []string{"POST /api/projects", "POST /api/projects/shop/preview", "POST /api/projects/shop/queries", "PUT /api/projects/shop/queries/stuck",
		"POST /api/projects/shop/pages", "PUT /api/projects/shop/pages/stuck-orders", "DELETE /api/projects/shop/pages/stuck-orders",
		"PUT /api/projects/shop/dashboard", "PUT /api/projects/shop/datasources", "PUT /api/connections/SHOP_PROD_DSN", "POST /api/binds"} {
		method, path, _ := strings.Cut(e, " ")
		for _, site := range []string{"cross-site", "same-site", ""} {
			if rec := send(b.h, method, path, map[string]any{}, site); rec.Code != 403 {
				t.Errorf("%s from %q: %d", e, site, rec.Code)
			}
		}
	}
}
