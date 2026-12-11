// Package exec runs saved queries against Oracle, read-only, with a row
// cap and a timeout. The read path follows dbreader's Oracle driver:
// SET TRANSACTION READ ONLY (go-ora has no read-only option), statement
// guard before running, LOB/NUMBER/TIMESTAMP decoding.
package exec

import (
	"context"
	"time"
)

// Request is one run of one statement.
type Request struct {
	DSN     string
	SQL     string
	Args    []any // sql.Named bind values
	MaxRows int
	Timeout time.Duration
}

// Column is one result column. Name is as Oracle returns it (upper case
// unless quoted); Type is the Oracle type name.
type Column struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Result is what a run returns. Cells are strings or nil for NULL: numbers
// stay exact decimal text, times are formatted in Europe/Berlin.
type Result struct {
	Columns   []Column
	Rows      [][]any
	Truncated bool // more rows were available than MaxRows
	Duration  time.Duration
}

// ColumnNames lists the column names in order.
func (r *Result) ColumnNames() []string {
	out := make([]string, len(r.Columns))
	for i, c := range r.Columns {
		out[i] = c.Name
	}
	return out
}

// Executor runs a request. The Oracle implementation is the real one; tests
// use a fake.
type Executor interface {
	Run(ctx context.Context, req Request) (*Result, error)
}
