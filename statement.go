package squill

// Statement is anything that renders to one SQL statement plus bind args:
// the typed builders (Select/Insert/Update/Delete/Union) and raw SQL commands.
type Statement interface {
	ToSQL() (string, []any, error)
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
	return renderWith(s.db, rawExpr{s: s.query, args: s.args})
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
