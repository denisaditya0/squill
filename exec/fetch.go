package exec

import (
	"context"
	"database/sql"

	"github.com/denisaditya0/squill"
)

// ScanFunc scans the current row of rows into a value of type T.
type ScanFunc[T any] func(rows *sql.Rows) (T, error)

// All renders stmt, executes it and calls scan for every row, returning the
// collected values. Rows are closed before returning. Works with *sql.DB,
// *sql.Conn and *sql.Tx through Runner.
func All[T any](ctx context.Context, r Runner, stmt squill.Statement, scan ScanFunc[T]) ([]T, error) {
	rows, err := Query(ctx, r, stmt)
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

// Fetch renders stmt, executes it and calls fn for every row until fn returns
// an error or the rows are exhausted. Rows are closed before returning.
func Fetch(ctx context.Context, r Runner, stmt squill.Statement, fn func(rows *sql.Rows) error) error {
	rows, err := Query(ctx, r, stmt)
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

// QueryRowScan renders stmt, runs it and scans the single row into dest.
// It returns sql.ErrNoRows when the query returned no rows, and propagates
// rendering errors before executing.
func QueryRowScan(ctx context.Context, r RowQuerier, stmt squill.Statement, dest ...any) error {
	row, err := QueryRow(ctx, r, stmt)
	if err != nil {
		return err
	}
	return row.Scan(dest...)
}
