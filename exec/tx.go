package exec

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"github.com/denisaditya0/squill"
)

// Tx wraps *sql.Tx with helpers that execute squill statements and raw SQL.
// The embedded *sql.Tx still exposes ExecContext / QueryContext / QueryRowContext
// for driver-level raw access.
type Tx struct {
	*sql.Tx
}

// WithTx runs fn inside a transaction using the default options.
func WithTx(ctx context.Context, db *sql.DB, fn func(tx *Tx) error) error {
	return WithTxOptions(ctx, db, nil, fn)
}

// WithTxOptions runs fn inside a transaction with explicit options (nil means
// driver defaults). It commits when fn returns nil. If fn returns an error or
// panics, the transaction is rolled back; a panic is re-raised after rollback.
func WithTxOptions(ctx context.Context, db *sql.DB, opts *sql.TxOptions, fn func(tx *Tx) error) (err error) {
	sqlTx, err := db.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	finished := false
	defer func() {
		if p := recover(); p != nil {
			_ = sqlTx.Rollback()
			panic(p)
		}
		if finished {
			return
		}
		if rbErr := sqlTx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) && err == nil {
			err = rbErr
		}
	}()
	if err = fn(&Tx{Tx: sqlTx}); err != nil {
		return err
	}
	if err = sqlTx.Commit(); err != nil {
		return err
	}
	finished = true
	return nil
}

// Exec renders stmt and executes it on the transaction.
func (tx *Tx) Exec(ctx context.Context, stmt squill.Statement) (sql.Result, error) {
	return Exec(ctx, tx.Tx, stmt)
}

// Query renders stmt and runs it on the transaction. The caller must close rows.
func (tx *Tx) Query(ctx context.Context, stmt squill.Statement) (*sql.Rows, error) {
	return Query(ctx, tx.Tx, stmt)
}

// QueryRow renders stmt and returns a *sql.Row on the transaction.
func (tx *Tx) QueryRow(ctx context.Context, stmt squill.Statement) (*sql.Row, error) {
	return QueryRow(ctx, tx.Tx, stmt)
}

var savepointName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Savepoint creates a named savepoint inside the transaction. Savepoint names
// must be plain identifiers (letters, digits, underscore).
func (tx *Tx) Savepoint(ctx context.Context, name string) error {
	if !savepointName.MatchString(name) {
		return fmt.Errorf("exec: invalid savepoint name %q", name)
	}
	_, err := tx.ExecContext(ctx, "SAVEPOINT "+name)
	return err
}

// RollbackTo rolls back to a savepoint created with Savepoint. The savepoint
// remains on the stack (standard SQL), so a later RollbackTo can reuse it.
func (tx *Tx) RollbackTo(ctx context.Context, name string) error {
	if !savepointName.MatchString(name) {
		return fmt.Errorf("exec: invalid savepoint name %q", name)
	}
	_, err := tx.ExecContext(ctx, "ROLLBACK TO SAVEPOINT "+name)
	return err
}
