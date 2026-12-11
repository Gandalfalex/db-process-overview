package project

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const valid = `
project: demo
datasources:
  prod: { dsn_env: DEMO_DSN }
queries:
  list:
    params:
      hours: { type: int, default: 2 }
    link: { column: ref_id, query: one }
    sql: |
      SELECT ref_id, status FROM t WHERE ts < SYSDATE - :hours / 24;
  one:
    params:
      order_id: { required: true, pattern: '[0-9]+' }
      since: { type: date }
    chart: timeline
    sql: SELECT ts, state FROM t WHERE ref_id = :order_id AND (:since IS NULL OR ts >= :since)
`

func write(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadValid(t *testing.T) {
	set, err := LoadDir(write(t, "demo.yaml", valid))
	if err != nil {
		t.Fatal(err)
	}
	p := set.Project("demo")
	if p.DefaultDatasource != "prod" {
		t.Errorf("single datasource should become default, got %q", p.DefaultDatasource)
	}
	ds := p.Datasources["prod"]
	if ds.Timeout != DefaultTimeout || ds.MaxRows != DefaultMaxRows {
		t.Errorf("defaults not applied: %+v", ds)
	}
	if ids := []string{p.Queries[0].ID, p.Queries[1].ID}; ids[0] != "list" || ids[1] != "one" {
		t.Errorf("file order lost: %v", ids)
	}
	list := p.Query("list")
	if strings.HasSuffix(list.SQL, ";") {
		t.Errorf("trailing ; kept: %q", list.SQL)
	}
	if list.Chart != ChartTable || list.Title != "list" {
		t.Errorf("chart/title defaults: %q %q", list.Chart, list.Title)
	}
	if l := list.Link; l.Column != "REF_ID" || l.Param != "order_id" {
		t.Errorf("link not resolved: %+v", l)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"typo key", strings.Replace(valid, "chart: timeline", "chrat: timeline", 1), "field chrat not found"},
		{"write sql", strings.Replace(valid, "SELECT ts, state FROM t", "DELETE FROM t", 1), "single SELECT"},
		{"two statements", strings.Replace(valid, "/ 24;", "/ 24; select 1 from dual", 1), "2 statements"},
		{"for update", strings.Replace(valid, "/ 24;", "/ 24 FOR UPDATE", 1), "UPDATE"},
		{"undeclared bind", strings.Replace(valid, ":hours", ":hourz", 1), ":hourz, which is not a param"},
		{"unused param", strings.Replace(valid, "(:since IS NULL OR ts >= :since)", "1 = 1", 1), "since is not used"},
		{"bad default", strings.Replace(valid, "default: 2", "default: two", 1), "default: must be a whole number"},
		{"bad type", strings.Replace(valid, "type: date", "type: dat", 1), `unknown type "dat"`},
		{"bad chart", strings.Replace(valid, "chart: timeline", "chart: pie", 1), `unknown chart "pie"`},
		{"x on table", strings.Replace(valid, "    link:", "    x: A\n    link:", 1), "does not use x"},
		{"link to nowhere", strings.Replace(valid, "query: one", "query: two", 1), `query "two" does not exist`},
		{"bad link param", strings.Replace(valid, "query: one }", "query: one, param: nope }", 1), `no param "nope"`},
		{"no dsn_env", strings.Replace(valid, "{ dsn_env: DEMO_DSN }", "{ timeout: 5s }", 1), "dsn_env is required"},
		{"name mismatch", strings.Replace(valid, "project: demo", "project: other", 1), "does not match the file name"},
		{"duplicate query", valid + "  one:\n    sql: select 1 from dual\n", `"one" defined twice`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadDir(write(t, "demo.yaml", tt.body))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("want error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestBind(t *testing.T) {
	set, err := LoadDir(write(t, "demo.yaml", valid))
	if err != nil {
		t.Fatal(err)
	}
	p := set.Project("demo")

	args, used, err := p.Query("list").Bind(nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := args[0].(sql.NamedArg); n.Name != "hours" || n.Value != int64(2) {
		t.Errorf("default not bound: %+v", n)
	}
	if used["hours"] != "2" {
		t.Errorf("used should record the default: %v", used)
	}

	one := p.Query("one")
	_, _, err = one.Bind(map[string]string{"order_id": "12a", "since": "yesterday", "extra": "x"})
	perr, ok := err.(ParamError)
	if !ok || len(perr) != 3 {
		t.Fatalf("want 3 field errors, got %v", err)
	}
	if !strings.Contains(perr["order_id"], "does not match") || perr["extra"] != "unknown parameter" {
		t.Errorf("unexpected errors: %v", perr)
	}
	if _, _, err := one.Bind(map[string]string{}); err == nil || ParamError(err.(ParamError))["order_id"] != "required" {
		t.Errorf("missing required: %v", err)
	}

	args, _, err = one.Bind(map[string]string{"ORDER_ID": " 123 ", "since": "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	if v := args[0].(sql.NamedArg).Value; v != "123" {
		t.Errorf("order_id: case-insensitive lookup and trim, got %v", v)
	}
	since := args[1].(sql.NamedArg).Value.(time.Time)
	if since.Location() != Zone || since.Day() != 1 {
		t.Errorf("date in %v: %v", Zone, since)
	}

	args, _, _ = one.Bind(map[string]string{"order_id": "1"})
	if v := args[1].(sql.NamedArg).Value; v != nil {
		t.Errorf("absent optional should bind NULL, got %v", v)
	}
}

func TestParseDatetime(t *testing.T) {
	for _, in := range []string{"2026-12-11T14:30", "2026-12-11 14:30", "2026-12-11 14:30:00", "2026-12-11T13:30:00Z"} {
		got, err := parseDatetime(in)
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if got.In(Zone).Hour() != 14 || got.Minute() != 30 {
			t.Errorf("%s: got %v", in, got)
		}
	}
}

func TestResolveChart(t *testing.T) {
	cols := []string{"STATUS", "CNT", "OTHER"}
	tests := []struct {
		q        Query
		want     Chart
		fallback bool
	}{
		{Query{Chart: ChartBar}, Chart{Type: ChartBar, X: "STATUS", Y: []string{"CNT", "OTHER"}}, false},
		{Query{Chart: ChartBar, X: "STATUS", Y: StringList{"CNT"}}, Chart{Type: ChartBar, X: "STATUS", Y: []string{"CNT"}}, false},
		{Query{Chart: ChartTimeline}, Chart{Type: ChartTimeline, X: "STATUS", Y: []string{"CNT"}}, false},
		{Query{Chart: ChartStat}, Chart{Type: ChartStat, Y: []string{"STATUS"}}, false},
		{Query{Chart: ChartLine, X: "TS"}, Chart{Type: ChartTable}, true},
		{Query{Chart: ChartTimeline, Color: "NOPE"}, Chart{Type: ChartTable}, true},
		{Query{Chart: ChartKV}, Chart{Type: ChartKV}, false},
	}
	for _, tt := range tests {
		got, warn := tt.q.ResolveChart(cols)
		if (warn != "") != tt.fallback || got.Type != tt.want.Type || got.X != tt.want.X ||
			strings.Join(got.Y, ",") != strings.Join(tt.want.Y, ",") {
			t.Errorf("%+v: got %+v %q, want %+v", tt.q, got, warn, tt.want)
		}
	}
	if _, warn := (&Query{Chart: ChartBar}).ResolveChart([]string{"ONLY"}); warn == "" {
		t.Error("bar with one column should fall back")
	}
}

func TestStoreKeepsLastGood(t *testing.T) {
	dir := write(t, "demo.yaml", valid)
	s, err := NewStore(dir, discard())
	if err != nil {
		t.Fatal(err)
	}
	good := s.Get()
	os.WriteFile(filepath.Join(dir, "demo.yaml"), []byte("project: demo\nqueries: ["), 0o644)
	s.reloadIfChanged()
	if s.Get() != good {
		t.Fatal("broken file replaced the active set")
	}
	os.WriteFile(filepath.Join(dir, "demo.yaml"), []byte(strings.Replace(valid, "default: 2", "default: 3", 1)), 0o644)
	s.reloadIfChanged()
	if d := *s.Get().Project("demo").Query("list").Params[0].Default; d != "3" {
		t.Fatalf("fixed file not loaded, default %s", d)
	}
}
