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

	// Cache: how long Cache may reuse the result (0: not at all), and
	// whether to skip a cached result and fetch again.
	CacheTTL time.Duration
	Refresh  bool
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

	// Set by Cache: when the rows were fetched, and whether this run
	// reused them instead of asking Oracle.
	FetchedAt time.Time
	Cached    bool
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
