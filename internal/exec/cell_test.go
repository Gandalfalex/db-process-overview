package exec

import (
	"testing"
	"time"
)

func TestCell(t *testing.T) {
	utc := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		v    any
		typ  string
		want any
	}{
		{nil, "VARCHAR2", nil},
		{"x", "VARCHAR2", "x"},
		{[]byte{0xff, 0x00}, "RAW", `\xff00`},
		{float64(12345678901234), "NUMBER", "12345678901234"},
		{utc, "DATE", "2026-07-01 10:00:00"},
		{utc, "TIMESTAMP", "2026-07-01 10:00:00"},
		{utc, "TIMESTAMP WITH TIME ZONE", "2026-07-01 12:00:00 +02:00"},
	}
	for _, tt := range tests {
		if got := Cell(tt.v, tt.typ); got != tt.want {
			t.Errorf("Cell(%v, %s) = %v, want %v", tt.v, tt.typ, got, tt.want)
		}
	}
}

func TestTypeName(t *testing.T) {
	if got := typeName("TimeStampTZ_DTY"); got != "TIMESTAMP WITH TIME ZONE" {
		t.Error(got)
	}
	if got := typeName("number"); got != "NUMBER" {
		t.Error(got)
	}
}
