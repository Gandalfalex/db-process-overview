package project

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const gallery = "../../projects/examples/gallery.yaml"

// Saving a query unchanged keeps its meaning and every other line.
func TestSetQueryRoundTrip(t *testing.T) {
	src, err := os.ReadFile(gallery)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Parse(gallery, src)
	if err != nil {
		t.Fatal(err)
	}
	comments := func(b []byte) (out []string) {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "#") {
				out = append(out, l)
			}
		}
		return
	}
	for _, q := range p.Queries {
		out, after, err := reread(SetQuery(gallery, src, q, slices.Contains(p.Dashboard, q.ID)))
		if err != nil {
			t.Fatalf("%s: %v", q.ID, err)
		}
		if !reflect.DeepEqual(q, after.Query(q.ID)) {
			t.Errorf("%s changed:\n%+v\n%+v", q.ID, q, after.Query(q.ID))
		}
		if !slices.Equal(comments(src), comments(out)) {
			t.Errorf("%s: comments changed", q.ID)
		}
	}
}

func TestSetQueryAddAndDashboard(t *testing.T) {
	src := []byte(`# top
project: demo
datasources: { prod: { dsn_env: X } }

# the queries
queries:
  one: # first
    sql: SELECT 1 AS n FROM dual

  # about two
  two:
    sql: SELECT 2 AS n FROM dual
# the end
pages:
  p: { rows: [[one, two]] }
`)
	def, cache := "yes", 5*time.Minute
	q := &Query{ID: "new", Title: "a: b # c", Params: Params{{Name: "d", Type: TypeInt, Default: ptr("007")}, {Name: "s", Type: TypeString, Default: &def, Options: []string{"yes", "1"}}},
		Cache: &cache, Link: &Link{Column: "N", Query: "new", Param: "d"}, SQL: "SELECT :d AS n, :s AS s\n\n  -- note\nFROM dual;\n"}
	out, p, err := reread(SetQuery("demo.yaml", src, q, true))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{"# top\n", "dashboard: [new]\n\n# the queries\nqueries:\n  one: # first\n", "  # about two\n  two:\n", "\n\n  new:\n    title: ", "    cache: 5m\n", "# the end\npages:"} {
		if !strings.Contains(s, want) {
			t.Errorf("lacks %q:\n%s", want, s)
		}
	}
	n := p.Query("new")
	if n.Title != q.Title || *n.Params[0].Default != "007" || *n.Params[1].Default != "yes" || n.Params[1].Options[1] != "1" {
		t.Errorf("%+v", n)
	}
	// off the dashboard again, and replaced in place
	q.SQL, q.Params, q.Link = "SELECT 3 AS n FROM dual", nil, nil
	out, p, err = reread(SetQuery("demo.yaml", out, q, false))
	if err != nil || strings.Contains(string(out), "dashboard") || len(p.Queries) != 3 || !strings.Contains(string(out), "# the end\npages:") {
		t.Errorf("%v\n%s", err, out)
	}

	for sql, want := range map[string]string{"DELETE FROM x": "single SELECT", "SELECT :nope FROM dual": "not a param"} {
		if _, err := SetQuery("demo.yaml", src, &Query{ID: "bad", SQL: sql}, false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", sql, err)
		}
	}
	if _, err := SetQuery("demo.yaml", []byte("datasources: { prod: { dsn_env: X } }\nqueries: { a: { sql: SELECT 1 FROM dual } }\n"), q, false); err == nil {
		t.Error("spliced into a flow mapping")
	}
}

// reread is the project an edit leaves behind.
func reread(out []byte, err error) ([]byte, *Project, error) {
	if err != nil {
		return nil, nil, err
	}
	name := "demo.yaml"
	if strings.Contains(string(out), "project: gallery\n") {
		name = "gallery.yaml"
	}
	p, err := Parse(name, out)
	return out, p, err
}

func ptr(s string) *string { return &s }

func TestNewProjectFile(t *testing.T) {
	if _, err := NewProjectFile("shop.yaml", "shop", `Shop: "A" # 1`, "prod", "SHOP_PROD_DSN"); err != nil {
		t.Error(err)
	}
	if _, err := NewProjectFile("Bad Name.yaml", "Bad Name", "x", "prod", "X"); err == nil {
		t.Error("bad name accepted")
	}
}

const pagesSrc = `project: demo
datasources: { prod: { dsn_env: X } }
dashboard: [one]

# the queries
queries:
  one: { sql: SELECT 1 AS n FROM dual }
  two: { sql: SELECT 2 AS n FROM dual }
  three: { sql: SELECT 3 AS n FROM dual }
`

func TestSetPages(t *testing.T) {
	pg := &Page{ID: "both", Title: "Both: one & two", Rows: []Row{{{Query: "one", Width: 2}, {Query: "two", Width: 1}}, {{Query: "three"}}}}
	out, p, err := reread(SetPage("demo.yaml", []byte(pagesSrc), pg))
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{"dashboard: [one]\n\npages:\n  both:\n", "      - [{query: one, width: 2}, two]\n      - [three]\n\n# the queries\n"} {
		if !strings.Contains(s, want) {
			t.Errorf("lacks %q:\n%s", want, s)
		}
	}
	if got := p.Page("both"); got.Title != pg.Title || got.Rows[0][0].Width != 2 || got.Rows[1][0].Width != 1 {
		t.Errorf("%+v", got)
	}
	// a second page, then the first changed in place
	out, err = SetPage("demo.yaml", out, &Page{ID: "solo", Title: "solo", Rows: []Row{{{Query: "two"}}}})
	if err != nil {
		t.Fatal(err)
	}
	pg.Rows = pg.Rows[:1]
	out, p, err = reread(SetPage("demo.yaml", out, pg))
	if err != nil || len(p.Pages) != 2 || p.Pages[0].ID != "both" || len(p.Pages[0].Rows) != 1 {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := SetPage("demo.yaml", out, &Page{ID: "bad", Rows: []Row{{{Query: "nope"}}}}); err == nil || !strings.Contains(err.Error(), `"nope" does not exist`) {
		t.Errorf("unknown query: %v", err)
	}
	if _, err := SetPage("demo.yaml", out, &Page{ID: "wide", Rows: []Row{{{Query: "one", Width: 4}, {Query: "two", Width: 3}}}}); err == nil {
		t.Error("row wider than 6 saved")
	}
	out, p, err = reread(DeletePage("demo.yaml", out, "both"))
	if err != nil || len(p.Pages) != 1 || strings.Contains(string(out), "\n\n\n") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, p, err = reread(DeletePage("demo.yaml", out, "solo"))
	if err != nil || len(p.Pages) != 0 || string(out) != pagesSrc {
		t.Fatalf("not back to the start: %v\n%s", err, out)
	}
	if _, err := DeletePage("demo.yaml", out, "solo"); err == nil {
		t.Error("deleted a missing page")
	}
}

func TestSetDashboard(t *testing.T) {
	out, p, err := reread(SetDashboard("demo.yaml", []byte(pagesSrc), []string{"three", "one"}))
	if err != nil || !slices.Equal(p.Dashboard, []string{"three", "one"}) || !strings.Contains(string(out), "dashboard: [three, one]\n\n# the queries") {
		t.Fatalf("%v\n%s", err, out)
	}
	out, p, err = reread(SetDashboard("demo.yaml", out, nil))
	if err != nil || len(p.Dashboard) != 0 || strings.Contains(string(out), "dashboard") {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := SetDashboard("demo.yaml", out, []string{"nope"}); err == nil {
		t.Error("unknown query on the dashboard")
	}
}

// Every page of the gallery survives an unchanged save.
func TestSetPageRoundTrip(t *testing.T) {
	src, _ := os.ReadFile(gallery)
	p, err := Parse(gallery, src)
	if err != nil {
		t.Fatal(err)
	}
	for _, pg := range p.Pages {
		out, after, err := reread(SetPage(gallery, src, pg))
		if err != nil || !reflect.DeepEqual(after.Page(pg.ID), pg) {
			t.Errorf("%s: %v", pg.ID, err)
		}
		if strings.Count(string(out), "#") != strings.Count(string(src), "#") {
			t.Errorf("%s: comments changed", pg.ID)
		}
	}
}

func TestSetDatasources(t *testing.T) {
	src := []byte(`project: demo
# where it runs
datasources: { prod: { dsn_env: P, timeout: 30s }, old: { dsn_env: O } }
default_datasource: prod

queries:
  one: { sql: SELECT 1 AS n FROM dual }
`)
	list, err := Datasources(src)
	if err != nil || len(list) != 2 || list[1] != (DatasourceText{Name: "prod", DSNEnv: "P", Timeout: "30s"}) || list[0].Timeout != "" {
		t.Fatalf("%+v %v", list, err)
	}
	list = []DatasourceText{list[1], {Name: "test", DSNEnv: "T", MaxRows: "100", Cache: "0s"}}
	out, p, err := reread(SetDatasources("demo.yaml", src, list, "test"))
	if err != nil {
		t.Fatal(err)
	}
	want := "# where it runs\ndatasources:\n  prod: {dsn_env: P, timeout: 30s}\n  test: {dsn_env: T, max_rows: 100, cache: 0s}\ndefault_datasource: test\n\nqueries:"
	if !strings.Contains(string(out), want) || p.Datasources["test"].MaxRows != 100 || p.Datasources["old"] != nil {
		t.Errorf("%s", out)
	}
	// a query pinned to a data source keeps it
	pinned := strings.Replace(string(src), "one: {", "one: { datasource: old,", 1)
	if _, err := SetDatasources("demo.yaml", []byte(pinned), list, "prod"); err == nil || !strings.Contains(err.Error(), `"old" is not defined`) {
		t.Errorf("removed a data source in use: %v", err)
	}
	if _, err := SetDatasources("demo.yaml", src, list, "gone"); err == nil {
		t.Error("default that is no data source")
	}
	if _, err := SetDatasources("demo.yaml", src, nil, "prod"); err == nil {
		t.Error("no data source at all")
	}
}

func TestHasComments(t *testing.T) {
	src := []byte(`datasources: # by site
  prod: { dsn_env: P }
queries:
  one:
    chart: table # for now
  # about two
  two: { sql: SELECT 1 FROM dual }
`)
	for path, want := range map[string]bool{"datasources": true, "queries one": true, "queries two": false, "queries three": false, "pages": false} {
		if got := HasComments(src, strings.Fields(path)...); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}
