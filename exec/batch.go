package exec

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/denisaditya0/squill"
)

// ExecBatch renders and executes statements sequentially in order on r,
// returning one result per statement. It is not a driver-level pipeline: each
// statement runs individually. Wrap it in WithTx (or use Tx.ExecBatch) when
// the batch must be atomic. Execution stops at the first render or execution
// error; the returned error names the failing statement index.
func ExecBatch(ctx context.Context, r Runner, stmts ...squill.Statement) ([]sql.Result, error) {
	results := make([]sql.Result, 0, len(stmts))
	for i, stmt := range stmts {
		query, args, err := stmt.ToSQL()
		if err != nil {
			return nil, fmt.Errorf("exec: batch statement %d: %w", i, err)
		}
		res, err := r.ExecContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("exec: batch statement %d: %w", i, err)
		}
		results = append(results, res)
	}
	return results, nil
}

// ExecBatch runs ExecBatch on the transaction.
func (tx *Tx) ExecBatch(ctx context.Context, stmts ...squill.Statement) ([]sql.Result, error) {
	return ExecBatch(ctx, tx.Tx, stmts...)
}
