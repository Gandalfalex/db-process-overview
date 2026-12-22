package exec

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	go_ora "github.com/sijms/go-ora/v2"

	"runbook/internal/project"
	"runbook/internal/sqlsafe"
)

// Oracle runs requests with go-ora (pure Go, no Instant Client). It keeps
// one connection pool per DSN.
type Oracle struct {
	mu    sync.Mutex
	pools map[string]*sql.DB
}

func NewOracle() *Oracle { return &Oracle{pools: map[string]*sql.DB{}} }

// Close closes every pool.
func (o *Oracle) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	var errs []error
	for dsn, db := range o.pools {
		errs = append(errs, db.Close())
		delete(o.pools, dsn)
	}
	return errors.Join(errs...)
}

func (o *Oracle) pool(dsn string) (*sql.DB, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if db, ok := o.pools[dsn]; ok {
		return db, nil
	}
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	db.SetConnMaxIdleTime(5 * time.Minute)
	o.pools[dsn] = db
	return db, nil
}

// Run executes req read-only. The statement is classified again here
// although the loader already did: this is the last stop before Oracle.
// The real protection is still the read-only database user.
func (o *Oracle) Run(ctx context.Context, req Request) (*Result, error) {
	if st := sqlsafe.Classify(req.SQL, sqlsafe.Oracle); st.Kind != sqlsafe.Read {
		return nil, fmt.Errorf("refused: %s", st.Reason)
	}
	db, err := o.pool(req.DSN)
	if err != nil {
		return nil, err
	}
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	start := time.Now()
	res, err := o.run(ctx, db, req, true)
	if err != nil && isAmbiguousColumn(err) && ctx.Err() == nil {
		// The top-N wrapper selects *, which Oracle refuses when two
		// columns share a name (SELECT a.id, b.id ...). Run unwrapped; the
		// row cap then only stops the fetch.
		res, err = o.run(ctx, db, req, false)
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("%w after %s", ErrTimeout, req.Timeout)
		}
		return nil, err
	}
	res.Duration = time.Since(start)
	return res, nil
}

// ErrTimeout is returned when a run exceeds its data source's timeout.
var ErrTimeout = errors.New("query timed out")

// limit wraps stmt so Oracle stops after n rows. ROWNUM over an inline
// view is Oracle's documented top-N form (on every version): the order of
// the inner ORDER BY is kept, and the optimizer plans for the first rows
// instead of the whole result, so a capped query on a large table without
// a fitting index stops early instead of reading everything.
func limit(stmt string, n int) string {
	return "SELECT * FROM (\n" + stmt + "\n) WHERE ROWNUM <= " + strconv.Itoa(n)
}

// isAmbiguousColumn is ORA-00918 "column ambiguously defined".
func isAmbiguousColumn(err error) bool { return strings.Contains(err.Error(), "ORA-00918") }

func (o *Oracle) run(ctx context.Context, db *sql.DB, req Request, wrap bool) (*Result, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		// A cancelled call leaves the go-ora connection with a pending
		// ORA-01013 for its next user; throw it away instead of pooling it.
		if ctx.Err() != nil {
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		}
		conn.Close()
	}()
	// Session time zone first: SET TRANSACTION must open the transaction.
	if _, err := conn.ExecContext(ctx, "ALTER SESSION SET TIME_ZONE = '"+project.Zone.String()+"'"); err != nil {
		return nil, fmt.Errorf("set session time zone: %w", err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "SET TRANSACTION READ ONLY"); err != nil {
		return nil, err
	}
	stmt := req.SQL
	if wrap && req.MaxRows > 0 {
		stmt = limit(stmt, req.MaxRows+1) // one more, to know it was cut off
	}
	rows, err := tx.QueryContext(ctx, stmt, req.Args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scan(rows, req.MaxRows)
}

func scan(rows *sql.Rows, maxRows int) (*Result, error) {
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	res := &Result{}
	dest := make([]any, len(types))
	for i, t := range types {
		typ := typeName(t.DatabaseTypeName())
		res.Columns = append(res.Columns, Column{Name: t.Name(), Type: typ})
		if isNumber(typ) {
			// exact decimal text, so long IDs do not go through float64
			dest[i] = new(sql.NullString)
		} else {
			dest[i] = new(any)
		}
	}
	for rows.Next() {
		if maxRows > 0 && len(res.Rows) >= maxRows {
			res.Truncated = true
			break
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := make([]any, len(dest))
		for i, d := range dest {
			switch d := d.(type) {
			case *sql.NullString:
				if d.Valid {
					row[i] = d.String
				}
			case *any:
				row[i] = format(*d, res.Columns[i].Type)
			}
		}
		res.Rows = append(res.Rows, row)
	}
	return res, rows.Err()
}

func isNumber(typ string) bool {
	switch typ {
	case "NUMBER", "FLOAT", "INTEGER", "BINARY_DOUBLE", "BINARY_FLOAT":
		return true
	}
	return false
}

// typeNames maps type names go-ora reports in its own spelling to the ones
// Oracle users know (from dbreader).
var typeNames = map[string]string{
	"TIMESTAMPDTY": "TIMESTAMP", "TIMESTAMPTZ_DTY": "TIMESTAMP WITH TIME ZONE", "TIMESTAMPLTZ_DTY": "TIMESTAMP WITH LOCAL TIME ZONE",
	"TIMESTAMPELTZ": "TIMESTAMP WITH LOCAL TIME ZONE", "TIMESTAMPETZ": "TIMESTAMP WITH TIME ZONE",
	"INTERVALDS_DTY": "INTERVAL DAY TO SECOND", "INTERVALYM_DTY": "INTERVAL YEAR TO MONTH",
	"IBDOUBLE": "BINARY_DOUBLE", "IBFLOAT": "BINARY_FLOAT", "NCHAR": "VARCHAR2", "LONGVARCHAR": "CLOB",
	"OCICLOBLOCATOR": "CLOB", "OCIBLOBLOCATOR": "BLOB", "OCIFILELOCATOR": "BFILE", "LONGRAW": "LONG RAW",
}

func typeName(name string) string {
	up := strings.ToUpper(name)
	if n, ok := typeNames[up]; ok {
		return n
	}
	return up
}

// format turns a scanned value into a string, or nil for NULL.
func format(v any, typ string) any {
	switch v := v.(type) {
	case nil:
		return nil
	case go_ora.Clob:
		return lob(v.String, v.Valid)
	case go_ora.NClob:
		return lob(v.String, v.Valid)
	case go_ora.Blob:
		if !v.Valid && v.Data == nil {
			return nil
		}
		return Cell(v.Data, typ)
	case go_ora.TimeStamp:
		return Cell(time.Time(v), "TIMESTAMP")
	case go_ora.TimeStampTZ:
		return Cell(time.Time(v), "TIMESTAMP WITH TIME ZONE")
	case go_ora.Number:
		s, _ := v.String()
		return s
	}
	return Cell(v, typ)
}

func lob(s string, valid bool) any {
	if !valid && s == "" {
		return nil
	}
	return s
}
