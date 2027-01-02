// Package sqimport converts parsed SQL ASTs (from squill/schema) into squill
// builder calls - the inverse of ToSQL - and emits the equivalent Go source.
//
// Round-trip property: ToSQL(Build(parse(SQL))) == normalized input SQL for
// the supported subset. Anything outside the subset fails closed with a
// positioned diagnostic; never a silent approximation.
//
// The package is optional and lives outside core rendering; the main squill
// module stays zero-dependency.
package sqimport

import (
	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/schema"
	"github.com/denisaditya0/squill/sqlite"
)

// SQLDialect selects the squill dialect wrapper used for building.
type SQLDialect int

const (
	PostgreSQL SQLDialect = iota
	MySQL
	SQLite
	Oracle12
	Oracle11
)

// Import converts one parsed statement into a squill Statement.
func Import(d SQLDialect, stmt schema.SQLStmt) (squill.Statement, error) {
	b := &builder{d: d}
	return b.stmt(stmt)
}

type builder struct {
	d SQLDialect
}

func (b *builder) db() *squill.DB {
	switch b.d {
	case MySQL:
		return mysql.Default
	case SQLite:
		return sqlite.Default
	case Oracle12:
		return oracle.Default
	case Oracle11:
		return oracle.V11
	default:
		return pg.Default
	}
}
