package exec

import (
	"context"
	"database/sql"

	"github.com/denisaditya0/squill"
)

// Preparer is the subset of *sql.DB and *sql.Conn needed by Prepare. It uses
// PrepareContext, which *sql.Tx does not support (it only has Prepare).
type Preparer interface {
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

// TxPreparer is satisfied by *sql.Tx and allows prepared statements inside
// a transaction. *sql.Tx only has Prepare (not PrepareContext), so preparing
// inside a transaction uses the context-free path.
type TxPreparer interface {
	Prepare(query string) (*sql.Stmt, error)
}

// PrepareTx renders stmt for its dialect once and prepares it on a *sql.Tx.
// A rendering error is returned before touching the database.
func PrepareTx(tx *sql.Tx, stmt squill.Statement) (*Stmt, error) {
	query, args, err := stmt.ToSQL()
	if err != nil {
		return nil, err
	}
	ps, err := tx.Prepare(query)
	if err != nil {
		return nil, err
	}
	return &Stmt{stmt: ps, sql: query, args: append([]any(nil), args...)}, nil
}

// Stmt is a prepared statement rendered and prepared once from a
// squill.Statement. The rendered SQL and bound arguments are fixed at Prepare
// time, so repeated Exec/Query calls reuse both the SQL text and the driver's
// prepared statement. It is safe for concurrent use by multiple goroutines
// (following database/sql's *sql.Stmt contract).
type Stmt struct {
	stmt *sql.Stmt
	sql  string
	args []any
}

// Prepare renders stmt for its dialect once and prepares it on p. A rendering
// error is returned before touching the database.
func Prepare(ctx context.Context, p Preparer, stmt squill.Statement) (*Stmt, error) {
	query, args, err := stmt.ToSQL()
	if err != nil {
		return nil, err
	}
	ps, err := p.PrepareContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return &Stmt{stmt: ps, sql: query, args: append([]any(nil), args...)}, nil
}

// SQL returns the rendered SQL and a copy of its bound arguments.
func (s *Stmt) SQL() (string, []any) {
	return s.sql, append([]any(nil), s.args...)
}

// Exec runs the prepared statement with its rendered arguments.
func (s *Stmt) Exec(ctx context.Context) (sql.Result, error) {
	return s.stmt.ExecContext(ctx, s.args...)
}

// Query runs the prepared statement and returns rows. The caller must close
// the rows.
func (s *Stmt) Query(ctx context.Context) (*sql.Rows, error) {
	return s.stmt.QueryContext(ctx, s.args...)
}

// QueryRow runs the prepared statement and returns a single row. Query errors
// surface on Scan (including sql.ErrNoRows).
func (s *Stmt) QueryRow(ctx context.Context) *sql.Row {
	return s.stmt.QueryRowContext(ctx, s.args...)
}

// Close releases the driver-side prepared statement.
func (s *Stmt) Close() error { return s.stmt.Close() }

// StmtAll runs a prepared query and calls scan for every row, returning the
// collected values. Rows are closed before returning.
func StmtAll[T any](ctx context.Context, s *Stmt, scan ScanFunc[T]) ([]T, error) {
	rows, err := s.Query(ctx)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// StmtFetch runs a prepared query and calls fn for every row until fn returns
// an error or the rows are exhausted. Rows are closed before returning.
func StmtFetch(ctx context.Context, s *Stmt, fn func(rows *sql.Rows) error) error {
	rows, err := s.Query(ctx)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// StmtQueryRowScan runs a prepared query and scans the single row into dest.
func StmtQueryRowScan(ctx context.Context, s *Stmt, dest ...any) error {
	return s.QueryRow(ctx).Scan(dest...)
}
