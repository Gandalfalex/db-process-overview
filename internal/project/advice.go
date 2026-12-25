package project

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxColors is the size of the palette in web/src/lib/palette.ts; further colour values
// share one grey.
const maxColors = 32

// Advice looks at a result drawn as chart c and says what would make the
// chart misleading or hard to read: values of the wrong kind, rows that
// should have been grouped, too many categories. ResolveChart already
// refused what cannot be drawn at all; these are drawn, but likely wrong.
// The checks follow what web/src/lib/charts.ts does with the rows.
func Advice(c Chart, columns []string, rows [][]any) []string {
	if len(rows) == 0 {
		return []string{"no rows: nothing to judge; try parameters that return data"}
	}
	var out []string
	say := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	vals := func(name string) []string {
		i := slices.Index(columns, name)
		if i < 0 {
			return nil
		}
		v := make([]string, len(rows))
		for r, row := range rows {
			if row[i] != nil {
				v[r] = fmt.Sprint(row[i])
			}
		}
		return v
	}
	numbers := func(name string) {
		if bad := firstNot(vals(name), isNumber); bad != "" {
			say("%s holds %q, not a number: the chart drops it; select a number (TO_NUMBER, COUNT, ROUND(...))", name, bad)
		}
	}
	times := func(name, what string) bool {
		if bad := firstNot(vals(name), isTime); bad != "" {
			say("%s holds %q, not a date or time: %s needs DATE or TIMESTAMP (not TO_CHAR)", name, bad, what)
			return false
		}
		return true
	}
	distinct := func(names ...string) int {
		seen := map[string]bool{}
		cols := make([][]string, len(names))
		for i, n := range names {
			cols[i] = vals(n)
		}
		for r := range rows {
			var k []string
			for _, c := range cols {
				k = append(k, c[r])
			}
			seen[strings.Join(k, "\x00")] = true
		}
		return len(seen)
	}

	for _, m := range c.Marks {
		if len(m.X) > 0 && c.X != "" {
			// a time axis takes any time; categories only what is there
			x := vals(c.X)
			for _, v := range m.X {
				if times := allOf(x, isTime); times && !isTime(v) || !times && !allOf(x, isNumber) && !slices.Contains(x, v) {
					say("mark at %s %q is not drawn: no such value on the axis", c.X, v)
				}
			}
		}
	}
	for _, y := range c.Line {
		numbers(y)
	}

	switch c.Type {
	case ChartTreemap:
		numbers(c.Y[0])
		if n := distinct(c.X); n > 100 {
			say("%d boxes: small ones become unreadable; keep the largest in SQL and sum the rest as 'other'", n)
		}
		if bad := firstNot(vals(c.Y[0]), notNegative); bad != "" {
			say("negative size %s: a treemap cannot show it; use a bar", bad)
		}
		if c.Color != "" && distinct(c.Color) > maxColors {
			say("color %s has %d values; past 32 they share one grey", c.Color, distinct(c.Color))
		}
	case ChartGauge:
		if len(rows) > 1 {
			say("%d rows, but only the first is shown: aggregate to one row", len(rows))
		}
		numbers(c.Y[0])
		end := 100.0
		if c.Value != "" {
			numbers(c.Value)
			end, _ = strconv.ParseFloat(vals(c.Value)[0], 64)
		}
		if v, err := strconv.ParseFloat(vals(c.Y[0])[0], 64); err == nil && (v < 0 || v > end) {
			say("%s %v is outside the scale 0 to %v: name a column with the end of the scale as value", c.Y[0], v, end)
		}
	case ChartGraph:
		if c.Value != "" {
			numbers(c.Value)
		}
		nodes := map[string]bool{}
		for _, v := range slices.Concat(vals(c.X), vals(c.Y[0])) {
			nodes[v] = true
		}
		if len(nodes) > 60 {
			say("%d nodes: a tangle; filter to the strongest connections", len(nodes))
		}
	case ChartCandlestick:
		for _, y := range c.Y {
			numbers(y)
		}
		if n := distinct(c.X); n < len(rows) {
			say("x %s repeats (%d rows, %d distinct): GROUP BY %s", c.X, len(rows), n, c.X)
		}
		if x := vals(c.X); allOf(x, isTime) && !slices.IsSortedFunc(x, strings.Compare) {
			say("x %s is not in order: ORDER BY %s", c.X, c.X)
		}
		o, h, l, cl := vals(c.Y[0]), vals(c.Y[1]), vals(c.Y[2]), vals(c.Y[3])
		for i := range o {
			var v [4]float64
			ok := true
			for k, s := range []string{o[i], h[i], l[i], cl[i]} {
				f, err := strconv.ParseFloat(s, 64)
				v[k], ok = f, ok && err == nil
			}
			if ok && (v[1] < max(v[0], v[3]) || v[2] > min(v[0], v[3])) {
				say("at %s the high is not the highest or the low not the lowest: y takes the columns in the order open, high, low, close", vals(c.X)[i])
				break
			}
		}
	case ChartStat, ChartKV:
		if len(rows) > 1 {
			say("%d rows, but only the first is shown: aggregate to one row", len(rows))
		}
	case ChartBar, ChartLine:
		for _, y := range c.Y {
			numbers(y)
		}
		key := []string{c.X}
		if c.Color != "" {
			key = append(key, c.Color)
		}
		if n := distinct(key...); n < len(rows) && c.Color == "" {
			say("x %s repeats (%d rows, %d distinct): GROUP BY %s, or split the series with color", c.X, len(rows), n, c.X)
		}
		if c.Color != "" {
			if n := distinct(c.Color); n > maxColors {
				say("color %s has %d values; past 32 they share one grey: group the small ones in SQL", c.Color, n)
			}
		}
		if c.Type == ChartBar && distinct(c.X) > 60 {
			say("%d bars: hard to read; a line, or fewer categories, fits better", distinct(c.X))
		}
		if c.Type == ChartLine {
			if x := vals(c.X); allOf(x, isTime) && !slices.IsSortedFunc(x, strings.Compare) {
				say("x %s is not in order: ORDER BY %s", c.X, c.X)
			}
		}
	case ChartTimeline:
		times(c.X, "a timeline")
		if c.XEnd != "" {
			times(c.XEnd, "the end")
		}
		if n := distinct(c.Y[0]); n > 40 {
			say("%d lanes: the chart gets very tall; filter to fewer %s values", n, c.Y[0])
		}
	case ChartScatter:
		if x := vals(c.X); !allOf(x, isTime) && !allOf(x, isNumber) {
			say("x %s must be all numbers or all times", c.X)
		}
		numbers(c.Y[0])
	case ChartHeatmap:
		numbers(c.Value)
		if n := distinct(c.X, c.Y[0]); n < len(rows) {
			say("x and y pairs repeat (%d rows, %d cells): a cell shows one value; GROUP BY %s, %s", len(rows), n, c.X, c.Y[0])
		}
		if n := distinct(c.X); n > 60 {
			say("%d columns of cells: too fine; bucket %s (TRUNC, TO_CHAR(.., 'HH24'))", n, c.X)
		}
	case ChartPie:
		numbers(c.Y[0])
		if n := distinct(c.X); n > 8 {
			say("%d slices; past 8 small ones vanish: keep the top 7 and sum the rest as 'other' in SQL, or use a bar", n)
		}
		if bad := firstNot(vals(c.Y[0]), notNegative); bad != "" {
			say("negative size %s: a pie cannot show it; use a bar", bad)
		}
	case ChartSankey:
		numbers(c.Value)
		from, to := vals(c.X), vals(c.Y[0])
		loops := 0
		for i := range from {
			if from[i] == to[i] {
				loops++
			}
		}
		if loops > 0 {
			say("%d rows go from a state to itself: they are not drawn; filter them out (WHERE from <> to)", loops)
		}
		if n := backEdges(from, to); n > 0 {
			say("%d transitions lead back to an earlier state: a sankey cannot draw cycles, so they are left out; number repeated states (SENT_2) if they matter", n)
		}
	case ChartBoxplot:
		numbers(c.Y[0])
		groups := distinct(c.X)
		if groups == len(rows) {
			say("one row per group: a boxplot needs the raw values (one row per measurement), not aggregates")
		} else if len(rows)/groups < 5 {
			say("about %d values per group: too few for quartiles; widen the range or use a bar of the average", len(rows)/groups)
		}
	case ChartHistogram:
		numbers(c.X)
		if len(rows) < 20 {
			say("%d rows: too few for a distribution; widen the range or show them as a table", len(rows))
		}
		if c.Color != "" && distinct(c.Color) > maxColors {
			say("color %s has %d values; past 32 they share one grey", c.Color, distinct(c.Color))
		}
	case ChartCalendar:
		if times(c.X, "a calendar") {
			numbers(c.Value)
			if n := distinct(c.X); n < len(rows) {
				say("days repeat (%d rows, %d distinct): they are summed per day; GROUP BY TRUNC(%s) to make that explicit", len(rows), n, c.X)
			}
		}
	}
	return out
}

var timeRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[ T]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?)?(?: ?(?:[+-]\d{2}:\d{2}|Z))?$`)

func isTime(s string) bool { return timeRE.MatchString(s) }

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// notNegative leaves text to the check for numbers.
func notNegative(s string) bool {
	f, err := strconv.ParseFloat(s, 64)
	return err != nil || f >= 0
}

// firstNot is the first non-empty value that fails ok, or "".
func firstNot(vals []string, ok func(string) bool) string {
	for _, v := range vals {
		if v != "" && !ok(v) {
			return v
		}
	}
	return ""
}

func allOf(vals []string, ok func(string) bool) bool {
	return firstNot(vals, ok) == "" && slices.ContainsFunc(vals, func(v string) bool { return v != "" })
}

// backEdges counts the transitions a sankey leaves out: in rows order
// (the strongest first, as the chart does after summing), each edge that
// would close a cycle.
func backEdges(from, to []string) int {
	out := map[string][]string{}
	var reaches func(a, b string, seen map[string]bool) bool
	reaches = func(a, b string, seen map[string]bool) bool {
		if a == b {
			return true
		}
		if seen[a] {
			return false
		}
		seen[a] = true
		for _, n := range out[a] {
			if reaches(n, b, seen) {
				return true
			}
		}
		return false
	}
	n := 0
	for i := range from {
		if from[i] == to[i] {
			continue
		}
		if reaches(to[i], from[i], map[string]bool{}) {
			n++
			continue
		}
		out[from[i]] = append(out[from[i]], to[i])
	}
	return n
}
