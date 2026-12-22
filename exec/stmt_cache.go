package exec

import (
	"context"
	"database/sql"
	"errors"
	"sync"
)

// CachedRunner is satisfied by *sql.DB, *sql.Conn and *sql.Tx: it combines
// Preparer, Runner and RowQuerier. *sql.Conn and *sql.Tx are single-session
// objects; do not share a StmtCache backed by them across goroutines.
type CachedRunner interface {
	Preparer
	Runner
	RowQuerier
}

// ErrStmtCacheClosed is returned by ExecContext/QueryContext on a closed
// StmtCache.
var ErrStmtCacheClosed = errors.New("exec: StmtCache is closed")

// stmtEntry is one cache slot. stmt and err are written once by the goroutine
// that leads the prepare and are published by closing ready; waiters read them
// only after <-ready, so the channel close is the happens-before edge.
type stmtEntry struct {
	ready chan struct{}
	stmt  *sql.Stmt
	err   error
}

func (e *stmtEntry) isReady() bool {
	select {
	case <-e.ready:
		return true
	default:
		return false
	}
}

// StmtCache is an optional Runner and RowQuerier that prepares each distinct
// SQL text on first use and reuses the resulting *sql.Stmt for later calls. It
// can be passed wherever exec.Exec/Query/QueryRow/All/Fetch/StructAll/
// StructOne/ExecBatch accept a Runner/RowQuerier:
//
//	cache := exec.NewStmtCache(db)
//	defer cache.Close()
//	_, err := exec.Exec(ctx, cache, pg.InsertInto(users).Columns("name").Values("bob"))
//
// It is safe for concurrent use when backed by *sql.DB. Calls with the same
// rendered SQL share one prepared statement; calls with different SQL prepare
// independently, so a slow prepare never blocks unrelated queries. Concurrent
// callers waiting on the same statement wait for that one prepare and may
// abandon the wait when their context is cancelled.
//
// The cache is unbounded by default: every distinct SQL text keeps its
// statement until Close. Paginated SQL produces a distinct text per limit and
// offset, so use NewStmtCacheLimit when callers may generate unbounded shapes.
type StmtCache struct {
	src   CachedRunner
	mu    sync.Mutex
	slots map[string]*stmtEntry
	// order is the insertion order used for FIFO eviction. Only maintained
	// when max > 0; stale keys (failed prepares) are skipped when popped.
	order  []string
	max    int
	closed bool
}

// NewStmtCache returns an unbounded statement cache over src.
func NewStmtCache(src CachedRunner) *StmtCache {
	return &StmtCache{src: src, slots: make(map[string]*stmtEntry)}
}

// NewStmtCacheLimit is NewStmtCache with a bound on cached statements. When
// inserting a statement would exceed max, the earliest-inserted statement is
// closed and evicted and a later call re-prepares it; a statement is never
// evicted while it is being prepared. Statements in use are safe to close (see
// sql.Stmt.Close), but a caller that reaches an evicted key simply re-prepares
// instead of observing a closed statement. max <= 0 means unbounded, matching
// NewStmtCache.
func NewStmtCacheLimit(src CachedRunner, max int) *StmtCache {
	return &StmtCache{src: src, slots: make(map[string]*stmtEntry), max: max}
}

// Len returns the number of statements currently cached, including any that
// are being prepared.
func (c *StmtCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.slots)
}

// cached reports whether e is still the slot for query.
func (c *StmtCache) cached(query string, e *stmtEntry) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	cur, ok := c.slots[query]
	return ok && cur == e
}

// prepare returns a prepared statement for query, preparing it once for all
// concurrent callers. The loop terminates because every iteration either
// serves a ready slot or becomes the leader, and fill always returns.
func (c *StmtCache) prepare(ctx context.Context, query string) (*sql.Stmt, error) {
	for {
		c.mu.Lock()
		if c.closed {
			c.mu.Unlock()
			return nil, ErrStmtCacheClosed
		}
		if e, ok := c.slots[query]; ok {
			c.mu.Unlock()
			select {
			case <-e.ready:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			if e.err != nil {
				return nil, e.err
			}
			// A bound may have evicted this slot while we waited; re-prepare
			// rather than hand back a statement the cache has closed.
			if c.cached(query, e) {
				return e.stmt, nil
			}
			continue
		}
		e := &stmtEntry{ready: make(chan struct{})}
		c.slots[query] = e
		if c.max > 0 {
			c.order = append(c.order, query)
		}
		c.mu.Unlock()
		return c.fill(ctx, query, e)
	}
}

// fill prepares query outside the lock and publishes the result, evicting the
// oldest statements when the cache is bounded.
func (c *StmtCache) fill(ctx context.Context, query string, e *stmtEntry) (*sql.Stmt, error) {
	stmt, err := c.src.PrepareContext(ctx, query)
	if err == nil && stmt == nil {
		err = errors.New("exec: StmtCache source returned a nil statement")
	}

	c.mu.Lock()
	if cur, ok := c.slots[query]; ok && cur == e && (err != nil || c.closed) {
		// A failed slot is dropped so a transient error (bad connection,
		// cancelled request) is not cached forever.
		delete(c.slots, query)
	}
	switch {
	case err != nil:
		e.err = err
		close(e.ready)
		c.mu.Unlock()
		return nil, err
	case c.closed:
		e.err = ErrStmtCacheClosed
		close(e.ready)
		c.mu.Unlock()
		_ = stmt.Close()
		return nil, ErrStmtCacheClosed
	}
	e.stmt = stmt
	evicted := c.evictLocked(e)
	close(e.ready)
	c.mu.Unlock()

	for _, st := range evicted {
		_ = st.Close()
	}
	return stmt, nil
}

// evictLocked closes and removes the oldest ready statements while the cache
// exceeds its bound. keep is never evicted, so the caller of fill always gets a
// live statement. Entries still being prepared are skipped.
func (c *StmtCache) evictLocked(keep *stmtEntry) []*sql.Stmt {
	if c.max <= 0 {
		return nil
	}
	var closed []*sql.Stmt
	for len(c.slots) > c.max && len(c.order) > 0 {
		q := c.order[0]
		c.order = c.order[1:]
		e, ok := c.slots[q]
		if !ok || e == keep || !e.isReady() || e.err != nil {
			continue
		}
		delete(c.slots, q)
		closed = append(closed, e.stmt)
	}
	return closed
}

// ExecContext runs the cached prepared statement for query, preparing it on
// first use.
func (c *StmtCache) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	st, err := c.prepare(ctx, query)
	if err != nil {
		return nil, err
	}
	return st.ExecContext(ctx, args...)
}

// QueryContext runs the cached prepared statement for query, preparing it on
// first use. The caller must close the returned rows.
func (c *StmtCache) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	st, err := c.prepare(ctx, query)
	if err != nil {
		return nil, err
	}
	return st.QueryContext(ctx, args...)
}

// QueryRowContext runs the cached prepared statement for query, preparing it on
// first use. If preparation fails (including after Close), it delegates to the
// underlying source's QueryRowContext so the error surfaces on Scan (a
// *sql.Row cannot carry an arbitrary error directly). Prefer Exec/Query when
// you need ErrStmtCacheClosed after Close.
func (c *StmtCache) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	st, err := c.prepare(ctx, query)
	if err != nil {
		return c.src.QueryRowContext(ctx, query, args...)
	}
	return st.QueryRowContext(ctx, args...)
}

// Close closes and clears all cached prepared statements. A statement that is
// still being prepared is closed by the goroutine preparing it, which then
// returns ErrStmtCacheClosed. It is safe to call more than once.
func (c *StmtCache) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	var firstErr error
	for q, e := range c.slots {
		delete(c.slots, q)
		if !e.isReady() || e.err != nil {
			continue
		}
		if err := e.stmt.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	c.order = nil
	return firstErr
}
