package project

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Chart types.
const (
	ChartTable       = "table"
	ChartKV          = "kv"
	ChartStat        = "stat"
	ChartBar         = "bar"
	ChartLine        = "line"
	ChartTimeline    = "timeline"
	ChartScatter     = "scatter"
	ChartHeatmap     = "heatmap"
	ChartPie         = "pie"
	ChartSankey      = "sankey"
	ChartBoxplot     = "boxplot"
	ChartHistogram   = "histogram"
	ChartCalendar    = "calendar"
	ChartTreemap     = "treemap"
	ChartGauge       = "gauge"
	ChartGraph       = "graph"
	ChartCandlestick = "candlestick"
)

// ChartType is what there is to know about a chart type. The frontend gets
// this list too, so the builder and the pages follow the same rules.
type ChartType struct {
	Name  string   `json:"type"`
	Keys  []string `json:"keys"`  // the chart keys it reads
	Drawn bool     `json:"drawn"` // by the chart library; else a table, card or number
	Wide  bool     `json:"wide"`  // reads along a long axis: takes a whole row on a project page
	Marks []string `json:"marks"` // the axes that can have marks
	Range bool     `json:"range"` // a time range can be picked on it

	ys int       // how many y columns it takes; 0 for any number
	x  valueKind // what x must hold; the zero kind takes anything
}

type valueKind struct {
	name string
	ok   func(string) bool
}

var (
	none    = []string{}
	xy      = []string{"x", "y"}
	times   = valueKind{"dates or times", isTime}
	numbers = valueKind{"numbers", isNumber}
)

// ChartTypes lists the chart types, in the order the builder offers them.
var ChartTypes = []ChartType{
	{Name: ChartTable, Keys: none, Marks: none},
	{Name: ChartKV, Keys: none, Marks: none},
	{Name: ChartBar, Keys: []string{"x", "y", "color", "line"}, Drawn: true, Marks: xy, Range: true},
	{Name: ChartLine, Keys: []string{"x", "y", "color"}, Drawn: true, Wide: true, Marks: xy, Range: true},
	{Name: ChartTimeline, Keys: []string{"x", "x_end", "y", "color"}, Drawn: true, Wide: true, Marks: []string{"x"}, Range: true, ys: 1, x: times},
	{Name: ChartScatter, Keys: []string{"x", "y", "color"}, Drawn: true, Wide: true, Marks: xy, Range: true, ys: 1},
	{Name: ChartHeatmap, Keys: []string{"x", "y", "value"}, Drawn: true, Wide: true, Marks: none, ys: 1},
	{Name: ChartStat, Keys: []string{"y"}, Marks: none, ys: 1},
	// x label, y size
	{Name: ChartPie, Keys: xy, Drawn: true, Marks: none, ys: 1},
	// x from, y to, value weight
	{Name: ChartSankey, Keys: []string{"x", "y", "value"}, Drawn: true, Wide: true, Marks: none, ys: 1},
	// x group, y the numbers whose spread is drawn
	{Name: ChartBoxplot, Keys: xy, Drawn: true, Marks: []string{"y"}, ys: 1},
	// x the numbers to count in bins, color stacks them
	{Name: ChartHistogram, Keys: []string{"x", "color"}, Drawn: true, Marks: none, x: numbers},
	// x the day, value its number
	{Name: ChartCalendar, Keys: []string{"x", "value"}, Drawn: true, Wide: true, Marks: none, x: times},
	// x label, y size, color the group a box sits in
	{Name: ChartTreemap, Keys: []string{"x", "y", "color"}, Drawn: true, Wide: true, Marks: none, ys: 1},
	// y the number, value the end of the scale (else 100)
	{Name: ChartGauge, Keys: []string{"y", "value"}, Drawn: true, Marks: []string{"y"}, ys: 1},
	// x from, y to, value weight (else each row counts once)
	{Name: ChartGraph, Keys: []string{"x", "y", "value"}, Drawn: true, Wide: true, Marks: none, ys: 1},
	// x time or category, y the open, high, low and close columns
	{Name: ChartCandlestick, Keys: xy, Drawn: true, Wide: true, Marks: xy, Range: true, ys: 4},
}

// ChartTypeOf finds a chart type by name; the zero ChartType reads no keys.
func ChartTypeOf(name string) ChartType {
	i := slices.IndexFunc(ChartTypes, func(t ChartType) bool { return t.Name == name })
	if i < 0 {
		return ChartType{}
	}
	return ChartTypes[i]
}

func (t ChartType) reads(key string) bool { return slices.Contains(t.Keys, key) }

// Chart is how a result is shown, with the columns it uses resolved.
type Chart struct {
	Type  string   `json:"type"`
	X     string   `json:"x,omitempty"`
	XEnd  string   `json:"x_end,omitempty"`
	Y     []string `json:"y,omitempty"`
	Color string   `json:"color,omitempty"`
	Value string   `json:"value,omitempty"`
	Line  []string `json:"line,omitempty"`
	Marks []Mark   `json:"marks,omitempty"`
}

func (q *Query) validateChart() error {
	if q.Chart == "" {
		q.Chart = ChartTable
	}
	t := ChartTypeOf(q.Chart)
	if t.Name == "" {
		var names []string
		for _, t := range ChartTypes {
			names = append(names, t.Name)
		}
		return fmt.Errorf("unknown chart %q (%s)", q.Chart, strings.Join(names, ", "))
	}
	// Oracle returns column names upper case
	q.X, q.XEnd = strings.ToUpper(q.X), strings.ToUpper(q.XEnd)
	q.Color, q.Value = strings.ToUpper(q.Color), strings.ToUpper(q.Value)
	for i := range q.Y {
		q.Y[i] = strings.ToUpper(q.Y[i])
	}
	for i := range q.Line {
		q.Line[i] = strings.ToUpper(q.Line[i])
	}

	set := map[string]bool{"x": q.X != "", "x_end": q.XEnd != "", "y": len(q.Y) > 0, "color": q.Color != "", "value": q.Value != "", "line": len(q.Line) > 0}
	var unused []string
	for _, k := range []string{"x", "x_end", "y", "color", "value", "line"} {
		if set[k] && !t.reads(k) {
			unused = append(unused, k)
		}
	}
	if len(unused) > 0 {
		return fmt.Errorf("chart %s does not use %s", q.Chart, strings.Join(unused, ", "))
	}

	switch n := len(q.Y); {
	case t.ys == 4 && n != 0 && n != 4:
		return fmt.Errorf("chart %s takes four y columns (open, high, low, close), got %d", q.Chart, n)
	case t.ys == 1 && n > 1:
		return fmt.Errorf("chart %s takes one y column, got %d", q.Chart, n)
	case q.Color != "" && n > 1:
		return fmt.Errorf("chart %s with color takes one y column, got %d", q.Chart, n)
	}
	for i, m := range q.Marks {
		if err := m.validate(t); err != nil {
			return fmt.Errorf("mark %d: %w", i+1, err)
		}
	}
	if q.Range != nil && !t.Range {
		return fmt.Errorf("chart %s has no time axis to pick a range on", q.Chart)
	}
	return nil
}

func (m Mark) validate(t ChartType) error {
	axis, at := "y", m.Y
	if len(m.X) > 0 {
		axis, at = "x", m.X
	}
	if (len(m.X) > 0) == (len(m.Y) > 0) {
		return errors.New("needs either x or y")
	}
	if !slices.Contains(t.Marks, axis) {
		return fmt.Errorf("chart %s takes no marks on %s", t.Name, axis)
	}
	if len(at) > 2 {
		return fmt.Errorf("%s takes one value for a line or two for a band, got %d", axis, len(at))
	}
	for _, v := range at {
		switch {
		case v == "":
			return fmt.Errorf("%s is empty", axis)
		case axis == "y" && !isNumber(v):
			return fmt.Errorf("y %q is not a number", v)
		case t.Name == ChartTimeline && !isTime(v):
			return fmt.Errorf("x %q is not a date or time (YYYY-MM-DD HH:MM)", v)
		}
	}
	if len(at) == 2 && !inOrder(at[0], at[1]) {
		return fmt.Errorf("%s: %s must come before %s", axis, at[0], at[1])
	}
	return nil
}

// inOrder reports whether a < b, for numbers and times; other values have
// no order to check.
func inOrder(a, b string) bool {
	x, okX := parseNumber(a)
	y, okY := parseNumber(b)
	if okX && okY {
		return x < y
	}
	if isTime(a) && isTime(b) {
		return strings.Replace(a, "T", " ", 1) < strings.Replace(b, "T", " ", 1)
	}
	return true
}

// ResolveChart fits the query's chart to the result of a run. Left out keys
// default to the columns in order. If the result does not fit, it falls back
// to a table and warning says why.
func (q *Query) ResolveChart(columns []string, rows [][]any) (c Chart, warning string) {
	t := ChartTypeOf(q.Chart)
	c = Chart{Type: q.Chart, X: q.X, XEnd: q.XEnd, Y: slices.Clone(q.Y), Color: q.Color, Value: q.Value,
		Line: slices.Clone(q.Line), Marks: q.Marks}
	fallback := func(format string, args ...any) (Chart, string) {
		return Chart{Type: ChartTable}, fmt.Sprintf("shown as table: "+format, args...)
	}
	// free lists the columns not yet given a role, in order
	free := func() []string {
		var out []string
		for _, col := range columns {
			if col != c.X && col != c.XEnd && col != c.Color && col != c.Value && !slices.Contains(c.Y, col) && !slices.Contains(c.Line, col) {
				out = append(out, col)
			}
		}
		return out
	}

	if f := free(); t.reads("x") && c.X == "" {
		if len(f) == 0 {
			return fallback("chart %s needs an x column", c.Type)
		}
		c.X = f[0]
	}
	if f := free(); t.reads("y") && len(c.Y) == 0 {
		n := t.ys
		if c.Color != "" { // splits one column into series
			n = 1
		}
		switch {
		case n == 4 && len(f) < 4:
			return fallback("chart %s needs four y columns: open, high, low, close", c.Type)
		case len(f) == 0:
			return fallback("chart %s needs a y column", c.Type)
		case n > 0:
			f = f[:n]
		}
		c.Y = f
	}
	// the end of a gauge's scale must be named; a graph does without weights
	if f := free(); t.reads("value") && c.Value == "" && c.Type != ChartGauge {
		if len(f) > 0 {
			c.Value = f[0]
		} else if c.Type != ChartGraph {
			return fallback("chart %s needs a value column", c.Type)
		}
	}
	for _, col := range slices.Concat([]string{c.X, c.XEnd, c.Color, c.Value}, c.Y, c.Line) {
		if col != "" && !slices.Contains(columns, col) {
			return fallback("column %s is not in the result", col)
		}
	}
	if t.x.ok != nil && len(rows) > 0 && !slices.ContainsFunc(columnValues(columns, rows, c.X), t.x.ok) {
		return fallback("chart %s needs %s, %s holds none", c.Type, t.x.name, c.X)
	}
	return c, ""
}
