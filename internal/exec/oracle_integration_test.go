//go:build integration

package exec

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"runbook/internal/project"
)

// Needs the dev database: make dev-db-up && make test-integration.
func dsn(t *testing.T) string {
	t.Helper()
	d := os.Getenv("RUNBOOK_TEST_DSN")
	if d == "" {
		t.Skip("RUNBOOK_TEST_DSN not set")
	}
	return d
}

func run(t *testing.T, o *Oracle, sqlText string, args ...any) *Result {
	t.Helper()
	res, err := o.Run(context.Background(), Request{DSN: dsn(t), SQL: sqlText, Args: args, MaxRows: 100, Timeout: 10 * time.Second})
	if err != nil {
		t.Fatalf("%s: %v", sqlText, err)
	}
	return res
}

func TestOracleNamedBindsAndTypes(t *testing.T) {
	o := NewOracle()
	defer o.Close()

	// the same bind twice, a NULL bind, binds in a different order than used
	res := run(t, o, `SELECT ref_id, status, next_state, timeean, logged_at, note
		FROM transfer_prot
		WHERE ref_id = :order_id AND (:min_status IS NULL OR status >= :min_status)
		ORDER BY timeean`,
		sql.Named("min_status", nil), sql.Named("order_id", "900000000000000001"))
	if len(res.Rows) != 3 {
		t.Fatalf("rows: %d", len(res.Rows))
	}
	wantCols := "REF_ID NUMBER,STATUS NUMBER,NEXT_STATE VARCHAR2,TIMEEAN DATE,LOGGED_AT TIMESTAMP WITH TIME ZONE,NOTE CLOB"
	var cols []string
	for _, c := range res.Columns {
		cols = append(cols, c.Name+" "+c.Type)
	}
	if got := strings.Join(cols, ","); got != wantCols {
		t.Errorf("columns:\n got %s\nwant %s", got, wantCols)
	}
	first := res.Rows[0]
	if first[0] != "900000000000000001" {
		t.Errorf("NUMBER above 2^53 not exact: %v", first[0])
	}
	if first[1] != "100" || first[2] != "RECEIVED" || first[5] != "first" {
		t.Errorf("values: %v", first)
	}
	if s, _ := first[3].(string); len(s) != len("2006-01-02 15:04:05") {
		t.Errorf("DATE format: %q", first[3])
	}
	if first[4] != "2026-07-01 12:00:00 +02:00" {
		t.Errorf("TIMESTAMP WITH TIME ZONE not in Europe/Berlin: %v", first[4])
	}
	if res.Rows[1][4] != nil || res.Rows[1][5] != nil {
		t.Errorf("NULLs: %v", res.Rows[1])
	}

	res = run(t, o, `SELECT COUNT(*) n FROM transfer_prot WHERE ref_id = :order_id AND status >= :min_status`,
		sql.Named("order_id", int64(900000000000000001)), sql.Named("min_status", int64(300)))
	if res.Rows[0][0] != "2" {
		t.Errorf("int binds: %v", res.Rows[0])
	}
}

func TestOracleDateBindAndSessionZone(t *testing.T) {
	o := NewOracle()
	defer o.Close()
	since := time.Now().In(project.Zone).Truncate(24*time.Hour).AddDate(0, 0, -1)
	res := run(t, o, `SELECT COUNT(DISTINCT ref_id) n FROM transfer_prot WHERE timeean >= :since`, sql.Named("since", since))
	if res.Rows[0][0] == "0" {
		t.Errorf("date bind matched nothing")
	}
	res = run(t, o, `SELECT SESSIONTIMEZONE tz FROM dual`)
	if res.Rows[0][0] != "Europe/Berlin" {
		t.Errorf("session time zone: %v", res.Rows[0][0])
	}
}

func TestOracleTruncated(t *testing.T) {
	o := NewOracle()
	defer o.Close()
	res, err := o.Run(context.Background(), Request{DSN: dsn(t), SQL: "SELECT id FROM transfer_prot", MaxRows: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 2 || !res.Truncated {
		t.Errorf("rows %d truncated %v", len(res.Rows), res.Truncated)
	}
}

func TestOracleTimeout(t *testing.T) {
	o := NewOracle()
	defer o.Close()
	_, err := o.Run(context.Background(), Request{
		DSN: dsn(t), Timeout: 500 * time.Millisecond,
		SQL: "SELECT COUNT(*) FROM all_objects a, all_objects b, all_objects c",
	})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("want ErrTimeout, got %v", err)
	}
	// the pool must still work after a cancelled query
	run(t, o, "SELECT 1 x FROM dual")
}

func TestOracleRefusesWrites(t *testing.T) {
	o := NewOracle()
	defer o.Close()
	_, err := o.Run(context.Background(), Request{DSN: dsn(t), SQL: "DELETE FROM transfer_prot"})
	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("guard: %v", err)
	}
	// past the guard: the read-only transaction stops it on the server
	db, err := o.pool(dsn(t))
	if err != nil {
		t.Fatal(err)
	}
	_, err = o.run(context.Background(), db, Request{SQL: "SELECT * FROM transfer_prot FOR UPDATE"})
	if err == nil || !strings.Contains(err.Error(), "ORA-") {
		t.Fatalf("FOR UPDATE in read-only transaction should fail on the server, got %v", err)
	}
}

func TestOracleBadSQL(t *testing.T) {
	o := NewOracle()
	defer o.Close()
	_, err := o.Run(context.Background(), Request{DSN: dsn(t), SQL: "SELECT * FROM no_such_table"})
	if err == nil || !strings.Contains(err.Error(), "ORA-00942") {
		t.Fatalf("want ORA-00942, got %v", err)
	}
}
