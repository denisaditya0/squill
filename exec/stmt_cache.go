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
// rendered SQL share one prepared statement; StmtCache holds a lock while
// preparing a new statement. Call Close when done to release all prepared
// statements.
type StmtCache struct {
	src    CachedRunner
	mu     sync.Mutex
	stmts  map[string]*sql.Stmt
	closed bool
}

// NewStmtCache returns a statement cache over src.
func NewStmtCache(src CachedRunner) *StmtCache {
	return &StmtCache{src: src, stmts: make(map[string]*sql.Stmt)}
}

func (c *StmtCache) prepare(ctx context.Context, query string) (*sql.Stmt, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, ErrStmtCacheClosed
	}
	if st, ok := c.stmts[query]; ok {
		return st, nil
	}
	st, err := c.src.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	c.stmts[query] = st
	return st, nil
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

// QueryRowContext runs the cached prepared statement for query, preparing it
// on first use. If preparation fails (including after Close), it delegates to
// the underlying source's QueryRowContext so the error surfaces on Scan (a
// *sql.Row cannot carry an arbitrary error directly). Prefer Exec/Query when
// you need ErrStmtCacheClosed after Close.
func (c *StmtCache) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	st, err := c.prepare(ctx, query)
	if err != nil {
		return c.src.QueryRowContext(ctx, query, args...)
	}
	return st.QueryRowContext(ctx, args...)
}

// Close closes and clears all cached prepared statements. It is safe to call
// more than once.
func (c *StmtCache) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	var firstErr error
	for q, st := range c.stmts {
		if err := st.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(c.stmts, q)
	}
	return firstErr
}
