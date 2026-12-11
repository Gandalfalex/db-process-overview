package project

import (
	"fmt"
	"slices"
	"strings"
)

// Chart types.
const (
	ChartTable    = "table"
	ChartKV       = "kv"
	ChartBar      = "bar"
	ChartLine     = "line"
	ChartTimeline = "timeline"
	ChartStat     = "stat"
)

var chartTypes = []string{ChartTable, ChartKV, ChartBar, ChartLine, ChartTimeline, ChartStat}

// Chart is how a result is shown, with the columns it uses resolved.
type Chart struct {
	Type  string   `json:"type"`
	X     string   `json:"x,omitempty"`
	Y     []string `json:"y,omitempty"`
	Color string   `json:"color,omitempty"`
}

func (q *Query) validateChart() error {
	if q.Chart == "" {
		q.Chart = ChartTable
	}
	if !slices.Contains(chartTypes, q.Chart) {
		return fmt.Errorf("unknown chart %q (%s)", q.Chart, strings.Join(chartTypes, ", "))
	}
	// Oracle returns column names upper case
	q.X, q.Color = strings.ToUpper(q.X), strings.ToUpper(q.Color)
	for i := range q.Y {
		q.Y[i] = strings.ToUpper(q.Y[i])
	}
	var unused []string
	switch q.Chart {
	case ChartTable, ChartKV:
		if q.X != "" {
			unused = append(unused, "x")
		}
		if len(q.Y) > 0 {
			unused = append(unused, "y")
		}
		if q.Color != "" {
			unused = append(unused, "color")
		}
	case ChartStat:
		if q.X != "" {
			unused = append(unused, "x")
		}
		if q.Color != "" {
			unused = append(unused, "color")
		}
		if len(q.Y) > 1 {
			return fmt.Errorf("chart stat shows one column, y has %d", len(q.Y))
		}
	case ChartTimeline:
		if len(q.Y) > 1 {
			return fmt.Errorf("chart timeline takes one label column as y, got %d", len(q.Y))
		}
	case ChartBar, ChartLine:
		if q.Color != "" {
			unused = append(unused, "color")
		}
	}
	if len(unused) > 0 {
		return fmt.Errorf("chart %s does not use %s", q.Chart, strings.Join(unused, ", "))
	}
	return nil
}

// ResolveChart fits the query's chart to the columns a run returned. Left
// out x/y default to the first column and the rest. If the columns do not
// fit, the result falls back to a table and warning says why.
func (q *Query) ResolveChart(columns []string) (c Chart, warning string) {
	c = Chart{Type: q.Chart, X: q.X, Y: slices.Clone(q.Y), Color: q.Color}
	fallback := func(format string, args ...any) (Chart, string) {
		return Chart{Type: ChartTable}, fmt.Sprintf("shown as table: "+format, args...)
	}
	switch c.Type {
	case ChartTable, ChartKV:
		return c, ""
	case ChartStat:
		if len(c.Y) == 0 && len(columns) > 0 {
			c.Y = columns[:1]
		}
	case ChartTimeline:
		if c.X == "" && len(columns) > 0 {
			c.X = columns[0]
		}
		if len(c.Y) == 0 && len(columns) > 1 {
			c.Y = columns[1:2]
		}
	case ChartBar, ChartLine:
		if c.X == "" && len(columns) > 0 {
			c.X = columns[0]
		}
		if len(c.Y) == 0 {
			for _, col := range columns {
				if col != c.X {
					c.Y = append(c.Y, col)
				}
			}
		}
	}
	if c.Type != ChartStat && c.X == "" {
		return fallback("chart %s needs an x column", c.Type)
	}
	if len(c.Y) == 0 {
		return fallback("chart %s needs a y column", c.Type)
	}
	for _, col := range append([]string{c.X, c.Color}, c.Y...) {
		if col != "" && !slices.Contains(columns, col) {
			return fallback("column %s is not in the result", col)
		}
	}
	return c, ""
}
