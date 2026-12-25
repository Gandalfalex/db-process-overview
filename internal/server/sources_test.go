package server

import (
	"encoding/json"
	"strings"
	"testing"

	"runbook/internal/project"
)

func TestSources(t *testing.T) {
	b := builder(t, shopFile)
	const path = "/api/projects/shop/datasources"
	_, body := get(b.h, path)
	var out sourcesResponse
	json.Unmarshal([]byte(body), &out)
	if len(out.List) != 2 || out.List[0].DSNEnv != "SHOP_PROD_DSN" || out.List[0].Timeout != "30s" || out.Default != "prod" {
		t.Fatalf("%s", body)
	}

	rec := b.send("PUT", path, saveSourcesRequest{Rev: out.Rev, List: out.List[:1], Default: "prod", NewName: "stage"}) // test removed
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"missing_connection": "SHOP_STAGE_DSN"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	mustContain(t, b.file(t), "datasources:\n  prod: {dsn_env: SHOP_PROD_DSN, timeout: 30s}\n  stage: {dsn_env: SHOP_STAGE_DSN}\ndefault_datasource: prod\n")
	_, body = get(b.h, "/api/connections")
	mustContain(t, body, `"key": "SHOP_STAGE_DSN"`, "shop stage")

	// a default that is no data source is refused
	both := []project.DatasourceText{{Name: "prod", DSNEnv: "SHOP_PROD_DSN"}, {Name: "stage", DSNEnv: "SHOP_STAGE_DSN"}}
	if rec := b.send("PUT", path, saveSourcesRequest{Rev: b.rev(t), List: both, Default: "nope"}); rec.Code != 422 || !strings.Contains(rec.Body.String(), "default_datasource") {
		t.Errorf("bad default: %d", rec.Code)
	}
	// the last one left becomes the default
	if rec := b.send("PUT", path, saveSourcesRequest{Rev: b.rev(t), List: both[1:], Default: "prod"}); rec.Code != 200 {
		t.Fatalf("%d\n%s", rec.Code, rec.Body)
	}
	mustContain(t, b.file(t), "datasources:\n  stage: {dsn_env: SHOP_STAGE_DSN}\ndefault_datasource: stage\n")
}
