package exec

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Cache keeps results for a while, so moving between the main page, a
// project page and a query page does not ask Oracle again for the same
// rows. A run is cached when its request says so (CacheTTL > 0); the key
// is the DSN, statement, binds and row cap. Identical runs that overlap
// share one trip to the database. Errors are not cached.
type Cache struct {
	next    Executor
	maxRows int // total rows held; the oldest entries go first
	now     func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	rows    int
	flight  map[string]*call
}

type entry struct {
	res     *Result
	expires time.Time
}

type call struct {
	done      chan struct{}
	res       *Result
	err       error
	cancelled bool // the caller that ran it went away
}

// NewCache wraps next, holding at most maxRows result rows in all.
func NewCache(next Executor, maxRows int) *Cache {
	return &Cache{next: next, maxRows: maxRows, now: time.Now,
		entries: map[string]*entry{}, flight: map[string]*call{}}
}

func (c *Cache) Run(ctx context.Context, req Request) (*Result, error) {
	if req.CacheTTL <= 0 {
		return c.fetch(ctx, req)
	}
	key := cacheKey(req)

	c.mu.Lock()
	if e, ok := c.entries[key]; ok && !req.Refresh && c.now().Before(e.expires) {
		c.mu.Unlock()
		out := *e.res
		out.Cached = true
		return &out, nil
	}
	if cl, ok := c.flight[key]; ok {
		// the same run is under way: wait for it rather than start another
		c.mu.Unlock()
		select {
		case <-cl.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if cl.err == nil {
			out := *cl.res
			return &out, nil
		}
		if cl.cancelled && ctx.Err() == nil {
			// the run we waited for was cancelled by its own caller
			return c.fetch(ctx, req)
		}
		return nil, cl.err
	}
	cl := &call{done: make(chan struct{})}
	c.flight[key] = cl
	c.mu.Unlock()

	res, err := c.fetch(ctx, req)

	c.mu.Lock()
	delete(c.flight, key)
	if err == nil {
		c.store(key, res, req.CacheTTL)
	}
	c.mu.Unlock()
	cl.res, cl.err, cl.cancelled = res, err, errors.Is(ctx.Err(), context.Canceled)
	close(cl.done)
	if err != nil {
		return nil, err
	}
	out := *res
	return &out, nil
}

// fetch runs req and stamps a copy of the result: the executor may hand
// out a shared one.
func (c *Cache) fetch(ctx context.Context, req Request) (*Result, error) {
	res, err := c.next.Run(ctx, req)
	if err != nil {
		return nil, err
	}
	out := *res
	out.FetchedAt = c.now()
	return &out, nil
}

// store keeps res under key; c.mu is held. Expired entries go first, then
// the oldest until the rows fit.
func (c *Cache) store(key string, res *Result, ttl time.Duration) {
	if len(res.Rows) > c.maxRows/4 {
		return // too big to be worth crowding out everything else
	}
	if old, ok := c.entries[key]; ok {
		c.rows -= len(old.res.Rows)
		delete(c.entries, key)
	}
	now := c.now()
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			c.rows -= len(e.res.Rows)
			delete(c.entries, k)
		}
	}
	for c.rows+len(res.Rows) > c.maxRows && len(c.entries) > 0 {
		var oldest string
		for k, e := range c.entries {
			if oldest == "" || e.res.FetchedAt.Before(c.entries[oldest].res.FetchedAt) {
				oldest = k
			}
		}
		c.rows -= len(c.entries[oldest].res.Rows)
		delete(c.entries, oldest)
	}
	c.entries[key] = &entry{res: res, expires: now.Add(ttl)}
	c.rows += len(res.Rows)
}

// Len is the number of cached results (for tests).
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func cacheKey(req Request) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00", req.DSN, req.SQL, req.MaxRows)
	for _, a := range req.Args {
		name := ""
		if n, ok := a.(sql.NamedArg); ok {
			name, a = n.Name, n.Value
		}
		// %T keeps 1 and "1" apart; times print with their zone
		fmt.Fprintf(h, "%s=%T:%v\x00", name, a, a)
	}
	return hex.EncodeToString(h.Sum(nil))
}
