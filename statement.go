package squill

import (
	"errors"
	"fmt"
)

// Statement is anything that renders to one SQL statement plus bind args:
// the typed builders (Select/Insert/Update/Delete/Union) and raw SQL commands.
type Statement interface {
	ToSQL() (string, []any, error)
}

// RawSQLer is the optional interface implemented by squill's built-in builders
// for literal rendering. It is not part of Statement so external Statement
// implementations keep compiling; use the ToRawSQL helper to render any
// Statement and fail closed for implementations without it.
type RawSQLer interface {
	ToRawSQL() (string, error)
}

// ToRawSQL renders stmt with every bound value inlined as a dialect SQL
// literal, for text-only transports, logging, replay and tooling. It is not a
// replacement for ToSQL on bind-capable transports: values are escaped by the
// rendering dialect, SQL text remains code (never pass untrusted SQL), and any
// value that cannot be rendered safely returns an error with no SQL.
func ToRawSQL(stmt Statement) (string, error) {
	if stmt == nil {
		return "", errors.New("squill: ToRawSQL: nil statement")
	}
	r, ok := stmt.(RawSQLer)
	if !ok {
		return "", fmt.Errorf("squill: ToRawSQL: %T does not support literal SQL rendering; use ToSQL", stmt)
	}
	return r.ToRawSQL()
}

var (
	_ Statement = (*SelectBuilder)(nil)
	_ Statement = (*InsertBuilder)(nil)
	_ Statement = (*UpdateBuilder)(nil)
	_ Statement = (*DeleteBuilder)(nil)
	_ Statement = (*UnionBuilder)(nil)
	_ Statement = (*CreateTableBuilder)(nil)
	_ Statement = (*DropTableBuilder)(nil)
	_ Statement = (*TruncateBuilder)(nil)
	_ Statement = (*CreateIndexBuilder)(nil)
	_ Statement = (*AlterTableBuilder)(nil)
	_ Statement = (*ValuesBuilder)(nil)
	_ Statement = (*rawStatement)(nil)
)

type rawStatement struct {
	db    *DB
	query string
	args  []any
}

func (s *rawStatement) ToSQL() (string, []any, error) {
	return renderWith(s.db, s)
}

// ToRawSQL renders the raw SQL with its arguments inlined as dialect literals.
func (s *rawStatement) ToRawSQL() (string, error) {
	return renderLiteralWith(s.db, s)
}

func (s *rawStatement) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(s.db) {
		return
	}
	rawExpr{s: s.query, args: s.args, unchecked: true, label: "RawSQL"}.writeSQL(c)
}

// RawSQL returns a standalone raw SQL statement for commands that are not
// modelled as builders (SET, TRUNCATE, CALL, DDL, ...). Placeholders are
// written as ? (?? for a literal ?) and rewritten for the factory's dialect;
// args are bound.
//
//	pg.RawSQL("SET LOCAL statement_timeout = ?", 5000)
//	pg.RawSQL("TRUNCATE TABLE audit_log")
func (db *DB) RawSQL(query string, args ...any) Statement {
	return &rawStatement{db: db, query: query, args: args}
}
