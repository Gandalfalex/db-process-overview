package project

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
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

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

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
		{"bad pattern", strings.Replace(valid, "{ type: int, default: 2 }", "{ pattern: '(', default: 2 }", 1), "pattern: error parsing"},
		{"option off its pattern", strings.Replace(valid, "type: int, default: 2", "options: [a, bb], pattern: '.'", 1), `option "bb"`},
		{"reserved name", strings.ReplaceAll(strings.Replace(valid, ":hours", ":refresh", 1), "hours:", "refresh:"), "param refresh: the name"},
		{"mark not a number", strings.Replace(valid, "chart: timeline", "chart: bar\n    marks: [{ y: nan }]", 1), `"nan" is not a number`},
		{"bad type", strings.Replace(valid, "type: date", "type: dat", 1), `unknown type "dat"`},
		{"bad chart", strings.Replace(valid, "chart: timeline", "chart: donut", 1), `unknown chart "donut"`},
		{"value on bar", strings.Replace(valid, "chart: timeline", "chart: bar\n    value: N", 1), "does not use value"},
		{"color with two y", strings.Replace(valid, "chart: timeline", "chart: bar\n    color: S\n    y: [A, B]", 1), "with color takes one y column"},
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
		{Query{Chart: ChartBar, Color: "STATUS"}, Chart{Type: ChartBar, X: "CNT", Y: []string{"OTHER"}}, false},
		{Query{Chart: ChartScatter, Color: "STATUS"}, Chart{Type: ChartScatter, X: "CNT", Y: []string{"OTHER"}}, false},
		{Query{Chart: ChartHeatmap}, Chart{Type: ChartHeatmap, X: "STATUS", Y: []string{"CNT"}}, false},
		{Query{Chart: ChartHeatmap, Value: "NOPE"}, Chart{Type: ChartTable}, true},
		{Query{Chart: ChartPie}, Chart{Type: ChartPie, X: "STATUS", Y: []string{"CNT"}}, false},
		{Query{Chart: ChartSankey}, Chart{Type: ChartSankey, X: "STATUS", Y: []string{"CNT"}}, false},
		{Query{Chart: ChartBoxplot, X: "OTHER"}, Chart{Type: ChartBoxplot, X: "OTHER", Y: []string{"STATUS"}}, false},
		{Query{Chart: ChartHistogram}, Chart{Type: ChartHistogram, X: "STATUS"}, false},
		{Query{Chart: ChartCalendar}, Chart{Type: ChartCalendar, X: "STATUS"}, false},
		{Query{Chart: ChartCalendar, X: "A"}, Chart{Type: ChartTable}, true},
	}
	for _, tt := range tests {
		got, warn := tt.q.ResolveChart(cols, nil)
		if (warn != "") != tt.fallback || got.Type != tt.want.Type || got.X != tt.want.X ||
			strings.Join(got.Y, ",") != strings.Join(tt.want.Y, ",") {
			t.Errorf("%+v: got %+v %q, want %+v", tt.q, got, warn, tt.want)
		}
	}
	if c, _ := (&Query{Chart: ChartHeatmap}).ResolveChart(cols, nil); c.Value != "OTHER" {
		t.Errorf("heatmap value default: %+v", c)
	}
	if c, _ := (&Query{Chart: ChartCalendar}).ResolveChart(cols, nil); c.Value != "CNT" {
		t.Errorf("calendar value default: %+v", c)
	}
	if _, warn := (&Query{Chart: ChartSankey}).ResolveChart([]string{"A", "B"}, nil); warn == "" {
		t.Error("sankey with two columns should fall back")
	}
	if _, warn := (&Query{Chart: ChartHeatmap}).ResolveChart([]string{"A", "B"}, nil); warn == "" {
		t.Error("heatmap with two columns should fall back")
	}
	if _, warn := (&Query{Chart: ChartBar}).ResolveChart([]string{"ONLY"}, nil); warn == "" {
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
	s.Reload()
	if s.Get() != good {
		t.Fatal("broken file replaced the active set")
	}
	os.WriteFile(filepath.Join(dir, "demo.yaml"), []byte(strings.Replace(valid, "default: 2", "default: 3", 1)), 0o644)
	s.Reload()
	if d := *s.Get().Project("demo").Query("list").Params[0].Default; d != "3" {
		t.Fatalf("fixed file not loaded, default %s", d)
	}
}

func TestDraftQuery(t *testing.T) {
	set, err := LoadDir(write(t, "demo.yaml", valid))
	if err != nil {
		t.Fatal(err)
	}
	p := set.Project("demo")
	one := p.Query("one")

	d, err := p.DraftQuery(one, "SELECT ts, state FROM t WHERE ref_id = :order_id ORDER BY ts;")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Params) != 1 || d.Params[0].Name != "order_id" || strings.HasSuffix(d.SQL, ";") {
		t.Errorf("draft: %+v", d)
	}
	if len(one.Params) != 2 || strings.Contains(one.SQL, "ORDER BY") {
		t.Error("draft changed the saved query")
	}
	for sql, want := range map[string]string{
		"":                                       "empty",
		"DELETE FROM t":                          "single SELECT",
		"SELECT 1 FROM dual; SELECT 2 FROM dual": "2 statements",
		"SELECT * FROM t WHERE a = :other":       ":other, which is not a param",
		"SELECT * FROM t FOR UPDATE":             "UPDATE",
		strings.Repeat("x", MaxDraftSQL+1):       "longer than",
	} {
		if _, err := p.DraftQuery(one, sql); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.40q: want %q, got %v", sql, want, err)
		}
	}
}

func TestLinkParamTakesTargetSpelling(t *testing.T) {
	src := strings.Replace(valid, "link: { column: ref_id, query: one }", "link: { column: ref_id, query: one, param: ORDER_ID }", 1)
	set, err := LoadDir(write(t, "demo.yaml", src))
	if err != nil {
		t.Fatal(err)
	}
	if l := set.Project("demo").Query("list").Link; l.Param != "order_id" {
		t.Errorf("link param should take the target's spelling, got %q", l.Param)
	}
}

func TestNumberRejectsNaNInf(t *testing.T) {
	p := &Param{Name: "n", Type: TypeNumber}
	for _, raw := range []string{"NaN", "Inf", "-inf", "+Infinity"} {
		if _, err := p.Convert(raw); err == nil {
			t.Errorf("%q accepted", raw)
		}
	}
	if v, err := p.Convert("1.5"); err != nil || v != 1.5 {
		t.Errorf("1.5: %v %v", v, err)
	}
}

func TestLoadTree(t *testing.T) {
	dir := t.TempDir()
	put := func(rel, name string) {
		path := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(strings.Replace(valid, "project: demo", "project: "+name, 1)), 0o644)
	}
	put("zeta.yaml", "zeta")
	put("ops/transfers/shop.yaml", "shop")
	put("ops/billing.yml", "billing")
	put("crm/opal.yaml", "opal")
	put(".git/x.yaml", "x")                 // hidden: skipped
	put("ops/..2026_01_01/dup.yaml", "dup") // ConfigMap timestamp dir: skipped

	set, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range set.Projects {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "billing,opal,shop,zeta" {
		t.Errorf("projects: %v", names)
	}
	if g := set.Project("shop").Group; strings.Join(g, "/") != "ops/transfers" {
		t.Errorf("group: %v", g)
	}
	r := set.Root
	if len(r.Projects) != 1 || r.Projects[0].Name != "zeta" || len(r.Folders) != 2 ||
		r.Folders[0].Name != "crm" || r.Folders[1].Name != "ops" {
		t.Fatalf("root: %+v", r)
	}
	ops := r.Folders[1]
	if len(ops.Projects) != 1 || ops.Projects[0].Name != "billing" || ops.Folders[0].Name != "transfers" {
		t.Errorf("ops: %+v", ops)
	}
	// same name in two folders: names are the URLs
	put("crm/shop.yaml", "shop")
	if _, err := LoadDir(dir); err == nil || !strings.Contains(err.Error(), `project "shop" already defined`) {
		t.Errorf("duplicate across folders: %v", err)
	}
}

func TestStoreSeesSubfolders(t *testing.T) {
	dir := write(t, "demo.yaml", valid)
	s, err := NewStore(dir, discard())
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "team"), 0o755)
	os.WriteFile(filepath.Join(dir, "team", "more.yaml"), []byte(strings.Replace(valid, "project: demo", "project: more", 1)), 0o644)
	s.Reload()
	if s.Get().Project("more") == nil {
		t.Fatal("new file in a subfolder not loaded")
	}
}

func TestDashboard(t *testing.T) {
	src := strings.Replace(valid, "queries:", "dashboard: [list]\nqueries:", 1)
	set, err := LoadDir(write(t, "demo.yaml", src))
	if err != nil {
		t.Fatal(err)
	}
	if d := set.Project("demo").Dashboard; !slices.Equal(d, []string{"list"}) {
		t.Errorf("dashboard: %v", d)
	}
	for list, want := range map[string]string{
		"[nope]":       `query "nope" does not exist`,
		"[one]":        "needs order_id",
		"[list, list]": "listed twice",
	} {
		src := strings.Replace(valid, "queries:", "dashboard: "+list+"\nqueries:", 1)
		if _, err := LoadDir(write(t, "demo.yaml", src)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %q, got %v", list, want, err)
		}
	}
}

func TestDatasourceFor(t *testing.T) {
	p := &Project{DefaultDatasource: "prod", Datasources: map[string]*Datasource{"prod": {}, "test": {}}}
	for _, tt := range []struct{ pin, requested, want string }{{"", "", "prod"}, {"", "test", "test"}, {"prod", "test", "prod"}, {"", "nope", ""}} {
		if got, _, err := p.DatasourceFor(&Query{Datasource: tt.pin}, tt.requested); got != tt.want || (err != nil) != (tt.want == "") {
			t.Errorf("%+v: %q %v", tt, got, err)
		}
	}
}

func TestLimits(t *testing.T) {
	src := strings.Replace(valid, "{ dsn_env: DEMO_DSN }", "{ dsn_env: DEMO_DSN, max_rows: 1000, cache: 5m }", 1)
	src = strings.Replace(src, "    chart: timeline\n", "    chart: timeline\n    max_rows: 20\n    cache: 0s\n", 1)
	set, err := LoadDir(write(t, "demo.yaml", src))
	if err != nil {
		t.Fatal(err)
	}
	p := set.Project("demo")
	ds := p.Datasources["prod"]
	if n, c := p.Query("list").Limits(ds); n != 1000 || c != 5*time.Minute {
		t.Errorf("list: %d %v", n, c)
	}
	if n, c := p.Query("one").Limits(ds); n != 20 || c != 0 {
		t.Errorf("one: %d %v", n, c)
	}
	set, _ = LoadDir(write(t, "demo.yaml", valid))
	p = set.Project("demo")
	if n, c := p.Query("list").Limits(p.Datasources["prod"]); n != 500 || c != DefaultCache {
		t.Errorf("defaults: %d %v", n, c)
	}
	for from, want := range map[string]string{
		"    chart: timeline\n": "    chart: timeline\n    max_rows: -1\n",
		"{ dsn_env: DEMO_DSN }": "{ dsn_env: DEMO_DSN, cache: -1s }",
	} {
		if _, err := LoadDir(write(t, "demo.yaml", strings.Replace(valid, from, want, 1))); err == nil {
			t.Errorf("%q accepted", want)
		}
	}
}

// The chart gallery is the reference for every chart variant; keep it
// complete when a chart type or key is added.
func TestGalleryCoversEveryChart(t *testing.T) {
	set, err := LoadDir("../../projects")
	if err != nil {
		t.Fatal(err)
	}
	g := set.Project("gallery")
	if g == nil || strings.Join(g.Group, "/") != "examples" {
		t.Fatal("projects/examples/gallery.yaml missing")
	}
	have := map[string]bool{}
	for _, q := range g.Queries {
		have[q.Chart] = true
		switch {
		case q.Color != "" && (q.Chart == ChartBar || q.Chart == ChartLine):
			have[q.Chart+"+color"] = true
		case len(q.Y) > 1:
			have[q.Chart+" several y"] = true
		}
		if q.XEnd != "" {
			have["timeline x_end"] = true
		}
		if len(q.Line) > 0 {
			have["bar+line"] = true
		}
		if q.Range != nil {
			have["range"] = true
		}
		for _, m := range q.Marks {
			have[fmt.Sprintf("mark with %d values", len(m.X)+len(m.Y))] = true
		}
		if q.Link != nil && q.Chart != ChartTable {
			have["link on a chart"] = true
		}
	}
	var want []string
	for _, c := range ChartTypes {
		want = append(want, c.Name)
	}
	want = append(want, "bar+color", "line+color", "bar several y", "line several y", "timeline x_end", "link on a chart",
		"bar+line", "range", "mark with 1 values", "mark with 2 values")
	for _, w := range want {
		if !have[w] {
			t.Errorf("gallery has no %s example", w)
		}
	}
}

func TestPages(t *testing.T) {
	page := func(rows string) string {
		return strings.Replace(valid, "queries:", "pages:\n  inv:\n    title: Investigate\n    rows:\n"+rows+"queries:", 1)
	}
	set, err := LoadDir(write(t, "demo.yaml", page("      - [list, { query: one, width: 2 }]\n")))
	if err != nil {
		t.Fatal(err)
	}
	p := set.Project("demo")
	pg := p.Page("inv")
	if pg == nil || pg.Title != "Investigate" || len(pg.Rows) != 1 {
		t.Fatalf("page: %+v", pg)
	}
	if r := pg.Rows[0]; r[0].Query != "list" || r[0].Width != 1 || r[1].Width != 2 || r.Columns() != 3 {
		t.Errorf("row: %+v", r)
	}
	for rows, want := range map[string]string{
		"      - [nope]\n":                                                `query "nope" does not exist`,
		"      - [list]\n      - [list]\n":                                "list is on the page twice",
		"      - []\n":                                                    "row 1 is empty",
		"      - [{ query: one, width: 7 }]\n":                            "width must be between 1 and 6",
		"      - [{ query: one, widht: 2 }]\n":                            "field widht not found",
		"      - [{ query: one, width: 4 }, { query: list, width: 3 }]\n": "widths add up to 7",
	} {
		if _, err := LoadDir(write(t, "demo.yaml", page(rows))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", rows, want, err)
		}
	}
	if _, err := LoadDir(write(t, "demo.yaml", strings.Replace(valid, "queries:", "pages:\n  inv: { title: x }\nqueries:", 1))); err == nil || !strings.Contains(err.Error(), "no rows") {
		t.Errorf("page without rows: %v", err)
	}
}
