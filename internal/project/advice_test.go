package project

import (
	"strings"
	"testing"
)

func TestAdvice(t *testing.T) {
	rows := func(rs ...[]any) [][]any { return rs }
	tests := []struct {
		name string
		c    Chart
		cols []string
		rows [][]any
		want string // "" for no advice
	}{
		{"empty", Chart{Type: ChartBar, X: "A", Y: []string{"B"}}, []string{"A", "B"}, nil, "no rows"},
		{"bar fine", Chart{Type: ChartBar, X: "S", Y: []string{"N"}}, []string{"S", "N"}, rows([]any{"a", "1"}, []any{"b", "2"}), ""},
		{"bar repeats", Chart{Type: ChartBar, X: "S", Y: []string{"N"}}, []string{"S", "N"}, rows([]any{"a", "1"}, []any{"a", "2"}), "GROUP BY S"},
		{"bar text y", Chart{Type: ChartBar, X: "S", Y: []string{"N"}}, []string{"S", "N"}, rows([]any{"a", "12 min"}), `"12 min", not a number`},
		{"line order", Chart{Type: ChartLine, X: "T", Y: []string{"N"}}, []string{"T", "N"}, rows([]any{"2026-01-02", "1"}, []any{"2026-01-01", "2"}), "ORDER BY T"},
		{"timeline to_char", Chart{Type: ChartTimeline, X: "T", Y: []string{"L"}}, []string{"T", "L"}, rows([]any{"02.01.2026", "x"}), "not a date"},
		{"stat rows", Chart{Type: ChartStat, Y: []string{"N"}}, []string{"N"}, rows([]any{"1"}, []any{"2"}), "only the first"},
		{"pie slices", Chart{Type: ChartPie, X: "S", Y: []string{"N"}}, []string{"S", "N"},
			rows([]any{"a", "1"}, []any{"b", "1"}, []any{"c", "1"}, []any{"d", "1"}, []any{"e", "1"}, []any{"f", "1"}, []any{"g", "1"}, []any{"h", "1"}, []any{"i", "1"}), "9 slices"},
		{"pie negative", Chart{Type: ChartPie, X: "S", Y: []string{"N"}}, []string{"S", "N"}, rows([]any{"a", "-1"}), "negative"},
		{"sankey cycle", Chart{Type: ChartSankey, X: "F", Y: []string{"T"}, Value: "N"}, []string{"F", "T", "N"},
			rows([]any{"A", "B", "5"}, []any{"B", "C", "4"}, []any{"C", "A", "1"}), "1 transitions lead back"},
		{"sankey self", Chart{Type: ChartSankey, X: "F", Y: []string{"T"}, Value: "N"}, []string{"F", "T", "N"}, rows([]any{"A", "A", "5"}), "to itself"},
		{"sankey fine", Chart{Type: ChartSankey, X: "F", Y: []string{"T"}, Value: "N"}, []string{"F", "T", "N"}, rows([]any{"A", "B", "5"}, []any{"B", "C", "4"}), ""},
		{"boxplot aggregated", Chart{Type: ChartBoxplot, X: "S", Y: []string{"N"}}, []string{"S", "N"}, rows([]any{"a", "1"}, []any{"b", "2"}), "raw values"},
		{"histogram few", Chart{Type: ChartHistogram, X: "N"}, []string{"N"}, rows([]any{"1"}, []any{"2"}), "too few"},
		{"heatmap repeats", Chart{Type: ChartHeatmap, X: "A", Y: []string{"B"}, Value: "N"}, []string{"A", "B", "N"}, rows([]any{"1", "x", "1"}, []any{"1", "x", "2"}), "GROUP BY A, B"},
		{"calendar days", Chart{Type: ChartCalendar, X: "D", Value: "N"}, []string{"D", "N"}, rows([]any{"2026-01-01 10:00:00", "1"}, []any{"2026-01-01 10:00:00", "2"}), "summed per day"},
		{"mark off the axis", Chart{Type: ChartBar, X: "S", Y: []string{"N"}, Marks: []Mark{{X: StringList{"z"}}}}, []string{"S", "N"}, rows([]any{"a", "1"}), `"z" is not drawn`},
		{"mark on times", Chart{Type: ChartBar, X: "S", Y: []string{"N"}, Marks: []Mark{{X: StringList{"2026-01-01 08:30"}}}}, []string{"S", "N"}, rows([]any{"2026-01-01", "1"}), ""},
		{"gauge scale", Chart{Type: ChartGauge, Y: []string{"N"}}, []string{"N"}, rows([]any{"250"}), "outside the scale 0 to 100"},
		{"gauge own scale", Chart{Type: ChartGauge, Y: []string{"N"}, Value: "M"}, []string{"N", "M"}, rows([]any{"250", "400"}), ""},
		{"graph cycle is fine", Chart{Type: ChartGraph, X: "A", Y: []string{"B"}}, []string{"A", "B"}, rows([]any{"x", "y"}, []any{"y", "x"}), ""},
		{"candlestick order", Chart{Type: ChartCandlestick, X: "D", Y: []string{"O", "H", "L", "C"}}, []string{"D", "O", "H", "L", "C"}, rows([]any{"d", "1", "0", "5", "2"}), "open, high, low, close"},
		{"treemap negative", Chart{Type: ChartTreemap, X: "S", Y: []string{"N"}}, []string{"S", "N"}, rows([]any{"a", "-1"}), "negative"},
		{"nulls are fine", Chart{Type: ChartBar, X: "S", Y: []string{"N"}}, []string{"S", "N"}, rows([]any{"a", nil}, []any{"b", "2"}), ""},
	}
	for _, tt := range tests {
		got := strings.Join(Advice(tt.c, tt.cols, tt.rows), " | ")
		if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
