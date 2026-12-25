package project

import (
	"reflect"
	"strings"
	"testing"
)

const windowFile = `project: demo
datasources: { prod: { dsn_env: X } }
queries:
  overview:
    chart: CHART
    sql: SELECT d, n, a FROM t
  list:
    params: { t_from: { type: datetime }, t_to: { type: datetime }, day: { type: date }, name: { type: string } }
    sql: SELECT 1 FROM t WHERE d >= :t_from AND d < :t_to AND x = :day AND y = :name
`

func parseChart(chart string) (*Project, error) {
	return Parse("demo.yaml", []byte(strings.Replace(windowFile, "CHART", strings.ReplaceAll(chart, "\n", "\n    "), 1)))
}

func TestMarksAndRange(t *testing.T) {
	p, err := parseChart(`bar
x: d
y: n
line: a
marks:
  - { y: 60, label: SLA }
  - { y: [1.5, 20] }
  - { x: 2026-01-05 }
  - { x: [2026-01-05 10:00, 2026-01-05 11:30], label: outage }
range: { from: T_From, to: T_TO }`)
	if err != nil {
		t.Fatal(err)
	}
	q := p.Query("overview")
	want := []Mark{{Y: StringList{"60"}, Label: "SLA"}, {Y: StringList{"1.5", "20"}}, {X: StringList{"2026-01-05"}},
		{X: StringList{"2026-01-05 10:00", "2026-01-05 11:30"}, Label: "outage"}}
	if !reflect.DeepEqual(q.Marks, want) || q.Line[0] != "A" || *q.Range != (Range{From: "t_from", To: "t_to"}) {
		t.Errorf("%+v %+v %+v", q.Marks, q.Line, q.Range)
	}

	// what the builder writes reads back the same
	src := []byte(strings.Replace(windowFile, "CHART", "table", 1))
	out, after, err := SetQuery("demo.yaml", src, q, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := after.Query("overview"); !reflect.DeepEqual(got.Marks, want) || !reflect.DeepEqual(got.Range, q.Range) || !reflect.DeepEqual(got.Line, q.Line) {
		t.Errorf("after saving: %+v\n%s", got, out)
	}
	if !strings.Contains(string(out), "{y: 60, label: SLA}") {
		t.Errorf("numbers are written without quotes:\n%s", out)
	}
}

func TestMarksAndRangeErrors(t *testing.T) {
	for chart, want := range map[string]string{
		"bar\nmarks: [{ label: x }]":                               "either x or y",
		"bar\nmarks: [{ x: a, y: 1 }]":                             "either x or y",
		"bar\nmarks: [{ y: high }]":                                "not a number",
		"bar\nmarks: [{ y: [5, 2] }]":                              "5 must come before 2",
		"bar\nmarks: [{ y: [1, 2, 3] }]":                           "one value for a line",
		"line\nmarks: [{ x: ['2026-01-02', '2026-01-01 10:00'] }]": "must come before",
		"timeline\nmarks: [{ y: 5 }]":                              "no marks on y",
		"timeline\nmarks: [{ x: noon }]":                           "not a date or time",
		"pie\nmarks: [{ y: 5 }]":                                   "no marks on y",
		"line\nline: a":                                            "does not use line",
		"pie\nrange: { from: t_from, to: t_to }":                   "no time axis",
		"bar\nrange: { from: t_from, to: nope }":                   "no query has the params",
		"bar\nrange: { from: t_from, to: day }":                    "no query has the params",
		"bar\nrange: { from: t_from }":                             "two params",
		"candlestick\ny: [a, b]":                                   "four y columns",
		"gauge\ny: [a, b]":                                         "one y column",
	} {
		if _, err := parseChart(chart); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: want %q, got %v", chart, want, err)
		}
	}
}

func TestResolveNewCharts(t *testing.T) {
	for _, tt := range []struct {
		q    Query
		cols string
		want Chart
	}{
		{Query{Chart: ChartBar, Line: StringList{"AVG"}}, "D N AVG", Chart{Type: ChartBar, X: "D", Y: []string{"N"}, Line: []string{"AVG"}}},
		{Query{Chart: ChartCandlestick}, "D O H L C N", Chart{Type: ChartCandlestick, X: "D", Y: []string{"O", "H", "L", "C"}}},
		{Query{Chart: ChartCandlestick}, "D O H", Chart{Type: ChartTable}},
		{Query{Chart: ChartGraph}, "A B", Chart{Type: ChartGraph, X: "A", Y: []string{"B"}}},
		{Query{Chart: ChartGauge}, "P", Chart{Type: ChartGauge, Y: []string{"P"}}},
		{Query{Chart: ChartTreemap, Color: "G"}, "G S N", Chart{Type: ChartTreemap, X: "S", Y: []string{"N"}, Color: "G"}},
		{Query{Chart: ChartBar, Line: StringList{"NOPE"}}, "D N", Chart{Type: ChartTable}},
	} {
		c, warning := tt.q.ResolveChart(strings.Fields(tt.cols))
		if !reflect.DeepEqual(c, tt.want) || (warning != "") != (tt.want.Type == ChartTable) {
			t.Errorf("%s on %s: %+v %q", tt.q.Chart, tt.cols, c, warning)
		}
	}
}
