package oracle

import "github.com/denisaditya0/squill"

// own marks an expression as Oracle-only syntax. Rendering it through another
// dialect's factory fails closed with *squill.DialectMismatchError; see
// docs/dialect-ownership.md. Default is Oracle 12c; Oracle 11g belongs to the
// same family, so both factories accept oracle helpers.
func own(name string, e squill.Expr) squill.Expr {
	return squill.Owned(Default.Dialect(), name, e)
}
