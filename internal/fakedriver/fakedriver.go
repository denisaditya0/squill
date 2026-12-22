// Package fakedriver is a stdlib-only database/sql driver for tests. It lets
// squill/gen's live path (Introspect/Run) be exercised without a database,
// network or third-party driver.
package fakedriver

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"sync"
)

// DriverName is the registered database/sql driver name.
const DriverName = "squill-fake"

// Responder returns the columns and rows for one query. Returning err makes
// the statement fail.
type Responder func(query string) (cols []string, rows [][]driver.Value, err error)

// Recorder captures every prepared query in call order.
type Recorder struct {
	mu      sync.Mutex
	queries []string
}

func (r *Recorder) add(q string) {
	r.mu.Lock()
	r.queries = append(r.queries, q)
	r.mu.Unlock()
}

// Queries returns a copy of the recorded queries.
func (r *Recorder) Queries() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.queries...)
}

type entry struct {
	respond Responder
	rec     *Recorder
}

var (
	regMu    sync.Mutex
	registry = map[string]*entry{}
	regOnce  sync.Once
)

// Set registers a responder for a DSN and returns its recorder. Tests choose
// unique DSNs so they do not interfere with each other. The database/sql
// driver itself is registered lazily here, not in init, so importing this
// package from test code never registers a driver as a side effect.
func Set(dsn string, fn Responder) *Recorder {
	regOnce.Do(func() { sql.Register(DriverName, fakeDriver{}) })
	regMu.Lock()
	defer regMu.Unlock()
	rec := &Recorder{}
	registry[dsn] = &entry{respond: fn, rec: rec}
	return rec
}

// Clear removes all registrations.
func Clear() {
	regMu.Lock()
	registry = map[string]*entry{}
	regMu.Unlock()
}

func lookup(dsn string) (*entry, error) {
	regMu.Lock()
	defer regMu.Unlock()
	e, ok := registry[dsn]
	if !ok {
		return nil, fmt.Errorf("fakedriver: unknown dsn %q (call fakedriver.Set first)", dsn)
	}
	return e, nil
}

type fakeDriver struct{}

func (fakeDriver) Open(dsn string) (driver.Conn, error) {
	e, err := lookup(dsn)
	if err != nil {
		return nil, err
	}
	return &conn{e: e}, nil
}

type conn struct{ e *entry }

func (c *conn) Prepare(query string) (driver.Stmt, error) {
	return &stmt{e: c.e, query: query}, nil
}

func (c *conn) Close() error { return nil }

func (c *conn) Begin() (driver.Tx, error) { return fakeTx{}, nil }

type fakeTx struct{}

func (fakeTx) Commit() error   { return nil }
func (fakeTx) Rollback() error { return nil }

type stmt struct {
	e     *entry
	query string
}

func (s *stmt) Close() error  { return nil }
func (s *stmt) NumInput() int { return -1 }

func (s *stmt) Exec([]driver.Value) (driver.Result, error) {
	s.e.rec.add(s.query)
	if s.e.respond == nil {
		return driver.RowsAffected(0), nil
	}
	if _, _, err := s.e.respond(s.query); err != nil {
		return nil, err
	}
	return driver.RowsAffected(0), nil
}

func (s *stmt) Query([]driver.Value) (driver.Rows, error) {
	s.e.rec.add(s.query)
	if s.e.respond == nil {
		return &rows{}, nil
	}
	cols, data, err := s.e.respond(s.query)
	if err != nil {
		return nil, err
	}
	return &rows{cols: cols, data: data}, nil
}

type rows struct {
	cols []string
	data [][]driver.Value
	pos  int
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }

func (r *rows) Next(dest []driver.Value) error {
	if r.pos >= len(r.data) {
		return io.EOF
	}
	row := r.data[r.pos]
	r.pos++
	for i := range dest {
		if i < len(row) {
			dest[i] = row[i]
		} else {
			dest[i] = nil
		}
	}
	return nil
}
