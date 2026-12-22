package server

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourcesPage(t *testing.T) {
	b := builder(t, shopFile)
	file := filepath.Join(b.dir, "shop.yaml")
	_, body := get(b.h, "/sources/shop")
	mustContain(t, body, `name="ds_env" value="SHOP_PROD_DSN"`, `value="30s"`, `name="default" value="prod" checked`)

	form := url.Values{"rev": {b.rev(t, "/sources/shop")}, "default": {"prod"},
		"ds_name": {"prod", "test"}, "ds_env": {"SHOP_PROD_DSN", "SHOP_TEST_DSN"}, "ds_timeout": {"30s", ""}, "ds_max": {"", ""}, "ds_cache": {"", ""},
		"ds_remove": {"test"}, "new_name": {"stage"}}
	if rec := b.post("/sources/shop", form, "cross-site"); rec.Code != 403 {
		t.Fatalf("cross-site: %d", rec.Code)
	}
	rec := b.post("/sources/shop", form, "same-origin")
	if rec.Code != 303 || rec.Header().Get("Location") != "/connections#SHOP_STAGE_DSN" {
		t.Fatalf("%d %s\n%s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
	src, _ := os.ReadFile(file)
	mustContain(t, string(src), "datasources:\n  prod: {dsn_env: SHOP_PROD_DSN, timeout: 30s}\n  stage: {dsn_env: SHOP_STAGE_DSN}\ndefault_datasource: prod\n")
	_, body = get(b.h, "/connections")
	mustContain(t, body, `id="SHOP_STAGE_DSN"`, "shop stage")

	// a default that is no data source is refused
	form = url.Values{"rev": {b.rev(t, "/sources/shop")}, "default": {"nope"}, "ds_name": {"prod", "stage"}, "ds_env": {"SHOP_PROD_DSN", "SHOP_STAGE_DSN"}}
	if rec := b.post("/sources/shop", form, "same-origin"); rec.Code != 422 || !strings.Contains(rec.Body.String(), "default_datasource") {
		t.Errorf("bad default: %d", rec.Code)
	}
	// the last one left becomes the default
	form.Set("default", "prod")
	form["ds_remove"] = []string{"prod"}
	if rec := b.post("/sources/shop", form, "same-origin"); rec.Code != 303 {
		t.Fatalf("%d\n%s", rec.Code, rec.Body)
	}
	src, _ = os.ReadFile(file)
	mustContain(t, string(src), "datasources:\n  stage: {dsn_env: SHOP_STAGE_DSN}\ndefault_datasource: stage\n")
}
