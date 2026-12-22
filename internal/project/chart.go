package project

import (
	"fmt"
	"slices"
	"strings"
)

// Chart types.
const (
	ChartTable     = "table"
	ChartKV        = "kv"
	ChartBar       = "bar"
	ChartLine      = "line"
	ChartTimeline  = "timeline"
	ChartScatter   = "scatter"
	ChartHeatmap   = "heatmap"
	ChartStat      = "stat"
	ChartPie       = "pie"
	ChartSankey    = "sankey"
	ChartBoxplot   = "boxplot"
	ChartHistogram = "histogram"
	ChartCalendar  = "calendar"
)

var chartTypes = []string{ChartTable, ChartKV, ChartBar, ChartLine, ChartTimeline, ChartScatter, ChartHeatmap, ChartStat,
	ChartPie, ChartSankey, ChartBoxplot, ChartHistogram, ChartCalendar}

// Drawn reports whether a chart type is drawn by the chart script (not a
// table, card or number).
func Drawn(chart string) bool {
	switch chart {
	case ChartTable, ChartKV, ChartStat:
		return false
	}
	return slices.Contains(chartTypes, chart)
}

// Wide reports whether a chart reads along a long axis, so it takes a
// whole row on a project page.
func Wide(chart string) bool {
	switch chart {
	case ChartTimeline, ChartLine, ChartScatter, ChartHeatmap, ChartSankey, ChartCalendar:
		return true
	}
	return false
}

// Chart is how a result is shown, with the columns it uses resolved.
type Chart struct {
	Type  string   `json:"type"`
	X     string   `json:"x,omitempty"`
	XEnd  string   `json:"x_end,omitempty"`
	Y     []string `json:"y,omitempty"`
	Color string   `json:"color,omitempty"`
	Value string   `json:"value,omitempty"`
}

// keys lists which chart keys each chart type reads.
var keys = map[string][]string{
	ChartTable:    {},
	ChartKV:       {},
	ChartStat:     {"y"},
	ChartBar:      {"x", "y", "color"},
	ChartLine:     {"x", "y", "color"},
	ChartTimeline: {"x", "x_end", "y", "color"},
	ChartScatter:  {"x", "y", "color"},
	ChartHeatmap:  {"x", "y", "value"},
	// x label, y size
	ChartPie: {"x", "y"},
	// x from, y to, value weight
	ChartSankey: {"x", "y", "value"},
	// x group, y the numbers whose spread is drawn
	ChartBoxplot: {"x", "y"},
	// x the numbers to count in bins, color stacks them
	ChartHistogram: {"x", "color"},
	// x the day, value its number
	ChartCalendar: {"x", "value"},
}

// ChartTypes lists the chart types.
func ChartTypes() []string { return slices.Clone(chartTypes) }

// ChartKeys lists the chart keys (x, y, …) a chart type reads.
func ChartKeys(chart string) []string { return keys[chart] }

func (q *Query) validateChart() error {
	if q.Chart == "" {
		q.Chart = ChartTable
	}
	if !slices.Contains(chartTypes, q.Chart) {
		return fmt.Errorf("unknown chart %q (%s)", q.Chart, strings.Join(chartTypes, ", "))
	}
	// Oracle returns column names upper case
	q.X, q.XEnd = strings.ToUpper(q.X), strings.ToUpper(q.XEnd)
	q.Color, q.Value = strings.ToUpper(q.Color), strings.ToUpper(q.Value)
	for i := range q.Y {
		q.Y[i] = strings.ToUpper(q.Y[i])
	}

	set := map[string]bool{"x": q.X != "", "x_end": q.XEnd != "", "y": len(q.Y) > 0, "color": q.Color != "", "value": q.Value != ""}
	var unused []string
	for _, k := range []string{"x", "x_end", "y", "color", "value"} {
		if set[k] && !slices.Contains(keys[q.Chart], k) {
			unused = append(unused, k)
		}
	}
	if len(unused) > 0 {
		return fmt.Errorf("chart %s does not use %s", q.Chart, strings.Join(unused, ", "))
	}

	// charts that take a single y column
	single := q.Chart == ChartStat || q.Chart == ChartTimeline || q.Chart == ChartScatter || q.Chart == ChartHeatmap ||
		q.Chart == ChartPie || q.Chart == ChartSankey || q.Chart == ChartBoxplot ||
		(q.Color != "" && (q.Chart == ChartBar || q.Chart == ChartLine))
	if single && len(q.Y) > 1 {
		what := "chart " + q.Chart
		if q.Color != "" && (q.Chart == ChartBar || q.Chart == ChartLine) {
			what += " with color"
		}
		return fmt.Errorf("%s takes one y column, got %d", what, len(q.Y))
	}
	return nil
}

// ResolveChart fits the query's chart to the columns a run returned. Left
// out keys default to the columns in order. If the columns do not fit, the
// result falls back to a table and warning says why.
func (q *Query) ResolveChart(columns []string) (c Chart, warning string) {
	c = Chart{Type: q.Chart, X: q.X, XEnd: q.XEnd, Y: slices.Clone(q.Y), Color: q.Color, Value: q.Value}
	fallback := func(format string, args ...any) (Chart, string) {
		return Chart{Type: ChartTable}, fmt.Sprintf("shown as table: "+format, args...)
	}
	// free lists the columns not yet given a role, in order
	free := func() []string {
		var out []string
		for _, col := range columns {
			if col != c.X && col != c.XEnd && col != c.Color && col != c.Value && !slices.Contains(c.Y, col) {
				out = append(out, col)
			}
		}
		return out
	}
	take := func() string {
		if f := free(); len(f) > 0 {
			return f[0]
		}
		return ""
	}

	switch c.Type {
	case ChartTable, ChartKV:
		return c, ""
	case ChartStat:
		if len(c.Y) == 0 && len(columns) > 0 {
			c.Y = columns[:1]
		}
	case ChartBar, ChartLine:
		if c.X == "" {
			c.X = take()
		}
		if len(c.Y) == 0 {
			if c.Color != "" {
				if y := take(); y != "" {
					c.Y = []string{y}
				}
			} else {
				c.Y = free()
			}
		}
	case ChartTimeline, ChartScatter, ChartPie, ChartBoxplot:
		if c.X == "" {
			c.X = take()
		}
		if len(c.Y) == 0 {
			if y := take(); y != "" {
				c.Y = []string{y}
			}
		}
	case ChartHistogram:
		if c.X == "" {
			c.X = take()
		}
	case ChartCalendar:
		if c.X == "" {
			c.X = take()
		}
		if c.Value == "" {
			c.Value = take()
		}
		if c.Value == "" {
			return fallback("chart calendar needs a value column")
		}
	case ChartHeatmap, ChartSankey:
		if c.X == "" {
			c.X = take()
		}
		if len(c.Y) == 0 {
			if y := take(); y != "" {
				c.Y = []string{y}
			}
		}
		if c.Value == "" {
			c.Value = take()
		}
		if c.Value == "" {
			return fallback("chart %s needs a value column", c.Type)
		}
	}
	if c.Type != ChartStat && c.X == "" {
		return fallback("chart %s needs an x column", c.Type)
	}
	if len(c.Y) == 0 && slices.Contains(keys[c.Type], "y") {
		return fallback("chart %s needs a y column", c.Type)
	}
	for _, col := range append([]string{c.X, c.XEnd, c.Color, c.Value}, c.Y...) {
		if col != "" && !slices.Contains(columns, col) {
			return fallback("column %s is not in the result", col)
		}
	}
	return c, ""
}
