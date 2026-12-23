package pg

import "github.com/denisaditya0/squill"

// own marks an expression as PostgreSQL-only syntax. Rendering it through
// another dialect's factory fails closed with *squill.DialectMismatchError; see
// docs/dialect-ownership.md.
func own(name string, e squill.Expr) squill.Expr {
	return squill.Owned(Default.Dialect(), name, e)
}
