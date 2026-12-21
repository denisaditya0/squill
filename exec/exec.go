// Package exec is a tiny optional execution layer for squill statements.
//
// squill core only renders SQL: every builder exposes ToSQL() (sql, args). This
// package wraps database/sql so you can run those statements and group them in
// transactions, including plain raw SQL commands for the odd non-CRUD operation.
//
//	db, _ := sql.Open("pgx", dsn) // any database/sql driver
//
//	// One statement, any builder or raw SQL:
//	_, err := exec.Exec(ctx, db, pg.InsertInto(users).Columns("name").Values("bob"))
//
//	// Several statements atomically, mixing builders and raw SQL:
//	err = exec.WithTx(ctx, db, func(tx *exec.Tx) error {
//		if _, err := tx.Exec(ctx, pg.InsertInto(users).Columns("name").Values("bob")); err != nil {
//			return err
//		}
//		_, err := tx.Exec(ctx, pg.RawSQL("SET LOCAL statement_timeout = ?", 5000))
//		return err
//	})
package exec

import (
	"context"
	"database/sql"

	"github.com/denisaditya0/squill"
)

// Runner is the subset of *sql.DB, *sql.Conn and *sql.Tx needed by Exec and Query.
type Runner interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// RowQuerier is satisfied by *sql.DB, *sql.Conn and *sql.Tx.
type RowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Exec renders stmt for its dialect and executes it, returning the driver result.
func Exec(ctx context.Context, r Runner, stmt squill.Statement) (sql.Result, error) {
	query, args, err := stmt.ToSQL()
	if err != nil {
		return nil, err
	}
	return r.ExecContext(ctx, query, args...)
}

// Query renders stmt and runs it, returning rows. The caller must close rows.
func Query(ctx context.Context, r Runner, stmt squill.Statement) (*sql.Rows, error) {
	query, args, err := stmt.ToSQL()
	if err != nil {
		return nil, err
	}
	return r.QueryContext(ctx, query, args...)
}

// QueryRow renders stmt and returns a *sql.Row. Errors from rendering are
// returned immediately; query errors surface on Scan (including sql.ErrNoRows).
func QueryRow(ctx context.Context, r RowQuerier, stmt squill.Statement) (*sql.Row, error) {
	query, args, err := stmt.ToSQL()
	if err != nil {
		return nil, err
	}
	return r.QueryRowContext(ctx, query, args...), nil
}
