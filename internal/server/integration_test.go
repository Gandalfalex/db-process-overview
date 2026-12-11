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
func TestLinxEndToEnd(t *testing.T) {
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

	// stuck: rows not in 800 older than 4 hours; order ...002 sits in 300
	code, out := do(t, h, "POST", "/api/projects/linx/queries/stuck/run", `{"params":{"hours":4}}`)
	if code != 200 {
		t.Fatalf("stuck: %d %v", code, out)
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
	code, out = do(t, h, "POST", "/api/projects/linx/queries/transfer-prot/run", `{"params":{"order_id":"900000000000000001"}}`)
	if code != 200 {
		t.Fatalf("transfer-prot: %d %v", code, out)
	}
	if n := len(out["rows"].([]any)); n != 3 {
		t.Errorf("transfer-prot rows: %d", n)
	}
	if c := out["chart"].(map[string]any); c["type"] != "timeline" || out["warnings"] != nil {
		t.Errorf("chart %v warnings %v", c, out["warnings"])
	}

	code, out = do(t, h, "POST", "/api/projects/linx/queries/status-today/run", "")
	if code != 200 || out["chart"].(map[string]any)["type"] != "bar" {
		t.Fatalf("status-today: %d %v", code, out)
	}
}
