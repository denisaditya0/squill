package pg

import (
	"github.com/denisaditya0/squill"
)

// AnyOf reports whether v equals any element of vals: `"col" = ANY($1)`.
//
// The slice binds as a single parameter, which is the shape a recap "changed
// only" probe wants (one array argument instead of N expanded values). Two
// consequences:
//
//   - PostgreSQL only: an array value parameter has no MySQL/Oracle/SQLite
//     equivalent, so this lives in the pg package rather than core.
//   - the driver has to encode the slice natively. pgx does; lib/pq needs
//     pq.Array; a JSON transport that flattens params into scalars cannot
//     express it at all - use Field.In(...) there, which binds one parameter
//     per value and means the same thing.
func AnyOf[T any](v squill.Value[T], vals []T) squill.Expr {
	return own("pg.AnyOf", squill.Op(v, "=", squill.Func[any]("ANY", vals)))
}
