//go:build integration

package server

import (
	"io"
	"log/slog"
	"os"
	"testing"

	"runbook/internal/exec"
	"runbook/internal/project"
)

// The example project file against the dev database, through the real
// executor: make dev-db-up && make test-integration.
func TestShopEndToEnd(t *testing.T) {
	dsn := os.Getenv("RUNBOOK_TEST_DSN")
	if dsn == "" {
		t.Skip("RUNBOOK_TEST_DSN not set")
	}
	set, err := project.LoadDir("testdata/projects")
	if err != nil {
		t.Fatal(err)
	}
	ora := exec.NewOracle()
	defer ora.Close()
	h := New(func() *project.Set { return set }, ora, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return dsn }))

	// The demo orders put several hundred unfinished rows in front of
	// ...002 (oldest first): the default cap cuts them off, through the
	// top-N wrapper on the server.
	code, out := do(t, h, "POST", "/api/projects/shop/queries/stuck/run", `{"params":{"hours":4}}`)
	if code != 200 || out["truncated"] != true || len(out["rows"].([]any)) != project.DefaultMaxRows {
		t.Fatalf("stuck with the default cap: %d truncated=%v", code, out["truncated"])
	}

	// stuck: rows not in 800 older than 4 hours; order ...002 sits in 300
	set.Project("shop").Query("stuck").MaxRows = 5000
	code, out = do(t, h, "POST", "/api/projects/shop/queries/stuck/run", `{"params":{"hours":4}}`)
	if code != 200 || out["truncated"] != false {
		t.Fatalf("stuck: %d %v", code, out["error"])
	}
	found := false
	for _, r := range out["rows"].([]any) {
		r := r.([]any)
		if r[1] == "800" {
			t.Errorf("finished row listed: %v", r)
		}
		found = found || (r[0] == "900000000000000002" && r[1] == "300")
	}
	if !found {
		t.Errorf("order ...002 in 300 missing: %v", out["rows"])
	}

	// follow the link to the order's protocol
	code, out = do(t, h, "POST", "/api/projects/shop/queries/transfer-prot/run", `{"params":{"order_id":"900000000000000001"}}`)
	if code != 200 {
		t.Fatalf("transfer-prot: %d %v", code, out)
	}
	if n := len(out["rows"].([]any)); n != 3 {
		t.Errorf("transfer-prot rows: %d", n)
	}
	if c := out["chart"].(map[string]any); c["type"] != "timeline" || out["warnings"] != nil {
		t.Errorf("chart %v warnings %v", c, out["warnings"])
	}

	code, out = do(t, h, "POST", "/api/projects/shop/queries/status-today/run", "")
	if code != 200 || out["chart"].(map[string]any)["type"] != "bar" {
		t.Fatalf("status-today: %d %v", code, out)
	}
}

// Every query of the chart gallery, the reference, runs on the dev data and
// draws the chart it asks for: no fallback to a table, and no advice.
func TestGalleryEndToEnd(t *testing.T) {
	dsn := os.Getenv("RUNBOOK_TEST_DSN")
	if dsn == "" {
		t.Skip("RUNBOOK_TEST_DSN not set")
	}
	set, err := project.LoadDir("../../projects")
	if err != nil {
		t.Fatal(err)
	}
	ora := exec.NewOracle()
	defer ora.Close()
	h := New(func() *project.Set { return set }, ora, slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithEnv(func(string) string { return dsn }))

	// an order from the demo data, for the queries that need one
	code, out := do(t, h, "POST", "/api/projects/gallery/queries/orders/run", `{"params":{"days":3}}`)
	if code != 200 || len(out["rows"].([]any)) == 0 {
		t.Fatalf("orders: %d %v", code, out["error"])
	}
	order := out["rows"].([]any)[0].([]any)[0].(string)

	for _, q := range set.Project("gallery").Queries {
		params := map[string]string{}
		if q.Param("order_id") != nil {
			params["order_id"] = order
		}
		res, rerr := h.Run(t.Context(), set.Project("gallery"), q, params, RunOptions{Advice: true})
		if rerr != nil {
			t.Errorf("%s: %s", q.ID, rerr.Msg)
			continue
		}
		if res.Chart.Type != q.Chart || len(res.Warnings)+len(res.Advice) > 0 {
			t.Errorf("%s: chart %s, warnings %v, advice %v", q.ID, res.Chart.Type, res.Warnings, res.Advice)
		}
		if len(res.Rows) == 0 {
			t.Errorf("%s: no rows on the demo data", q.ID)
		}
	}
}
