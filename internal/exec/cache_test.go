package exec

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type countExec struct {
	n    atomic.Int32
	rows int
	err  error
	gate chan struct{} // when set, runs wait for it
}

func (c *countExec) Run(ctx context.Context, req Request) (*Result, error) {
	c.n.Add(1)
	if c.gate != nil {
		select {
		case <-c.gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if c.err != nil {
		return nil, c.err
	}
	return &Result{Rows: make([][]any, c.rows)}, nil
}

func req(order string, ttl time.Duration) Request {
	return Request{DSN: "dsn", SQL: "SELECT 1", Args: []any{sql.Named("order_id", order)}, MaxRows: 500, CacheTTL: ttl}
}

func TestCacheHitRefreshExpiry(t *testing.T) {
	ex := &countExec{rows: 3}
	c := NewCache(ex, 1000)
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	first, _ := c.Run(ctx, req("42", time.Minute))
	second, _ := c.Run(ctx, req("42", time.Minute))
	if ex.n.Load() != 1 || first.Cached || !second.Cached || !second.FetchedAt.Equal(now) {
		t.Fatalf("hit: runs=%d first=%v second=%v", ex.n.Load(), first.Cached, second.Cached)
	}
	c.Run(ctx, req("43", time.Minute)) // other binds: other entry
	if ex.n.Load() != 2 {
		t.Errorf("different binds shared an entry")
	}
	r := req("42", time.Minute)
	r.Refresh = true
	if res, _ := c.Run(ctx, r); res.Cached || ex.n.Load() != 3 {
		t.Errorf("refresh should fetch again")
	}
	now = now.Add(61 * time.Second)
	if res, _ := c.Run(ctx, req("42", time.Minute)); res.Cached || ex.n.Load() != 4 {
		t.Errorf("expired entry reused")
	}
	c.Run(ctx, req("42", 0))
	c.Run(ctx, req("42", 0))
	if ex.n.Load() != 6 {
		t.Errorf("TTL 0 must not cache")
	}
}

func TestCacheKeyTypes(t *testing.T) {
	a := Request{SQL: "x", Args: []any{sql.Named("n", int64(1))}}
	b := Request{SQL: "x", Args: []any{sql.Named("n", "1")}}
	c := Request{SQL: "x", Args: []any{sql.Named("m", int64(1))}}
	if cacheKey(a) == cacheKey(b) || cacheKey(a) == cacheKey(c) {
		t.Error("keys collide")
	}
	d := a
	d.MaxRows = 10
	if cacheKey(a) == cacheKey(d) {
		t.Error("row cap not in the key")
	}
}

func TestCacheErrorsNotKept(t *testing.T) {
	ex := &countExec{err: errors.New("ORA-00942")}
	c := NewCache(ex, 1000)
	c.Run(context.Background(), req("1", time.Minute))
	ex.err = nil
	if res, err := c.Run(context.Background(), req("1", time.Minute)); err != nil || res.Cached || ex.n.Load() != 2 {
		t.Errorf("error was cached: %v %v", res, err)
	}
}

func TestCacheSharesConcurrentRuns(t *testing.T) {
	ex := &countExec{rows: 1, gate: make(chan struct{})}
	c := NewCache(ex, 1000)
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Run(context.Background(), req("1", time.Minute)); err != nil {
				t.Error(err)
			}
		}()
	}
	for ex.n.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // let the others queue up behind the first
	close(ex.gate)
	wg.Wait()
	if n := ex.n.Load(); n != 1 {
		t.Errorf("%d runs for one query", n)
	}
}

func TestCacheWaiterRunsWhenLeaderCancelled(t *testing.T) {
	ex := &countExec{rows: 1, gate: make(chan struct{})}
	c := NewCache(ex, 1000)
	leaderCtx, cancel := context.WithCancel(context.Background())
	leaderDone := make(chan error)
	go func() { _, err := c.Run(leaderCtx, req("1", time.Minute)); leaderDone <- err }()
	for ex.n.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	waiterDone := make(chan error)
	go func() { _, err := c.Run(context.Background(), req("1", time.Minute)); waiterDone <- err }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	if err := <-leaderDone; err == nil {
		t.Error("leader should fail")
	}
	close(ex.gate) // the waiter's own run may go through
	if err := <-waiterDone; err != nil {
		t.Errorf("waiter inherited the leader's cancel: %v", err)
	}
}

func TestCacheEviction(t *testing.T) {
	ex := &countExec{rows: 10}
	c := NewCache(ex, 40) // entries up to 10 rows, 40 in all
	now := time.Now()
	c.now = func() time.Time { now = now.Add(time.Second); return now }
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		c.Run(context.Background(), req(id, time.Hour))
	}
	if len(c.entries) != 4 || c.rows != 40 {
		t.Fatalf("len %d rows %d", len(c.entries), c.rows)
	}
	if res, _ := c.Run(context.Background(), req("1", time.Hour)); res.Cached {
		t.Error("oldest entry should have gone")
	}
	ex.rows = 11 // over a quarter of the budget: not kept
	c.Run(context.Background(), req("big", time.Hour))
	if res, _ := c.Run(context.Background(), req("big", time.Hour)); res.Cached {
		t.Error("big result cached")
	}
}

func TestLimit(t *testing.T) {
	got := limit("SELECT a FROM t -- note\nORDER BY a", 501)
	if !strings.HasPrefix(got, "SELECT * FROM (\nSELECT a FROM t") || !strings.HasSuffix(got, "ORDER BY a\n) WHERE ROWNUM <= 501") {
		t.Errorf("%q", got)
	}
}
