package squill

import "errors"

// CreateTableAsBuilder builds CREATE [TEMPORARY] TABLE t [(cols)] AS <query>.
type CreateTableAsBuilder struct {
	db        *DB
	table     string
	q         Expr
	cols      []string
	temporary bool
}

// CreateTableAs starts CREATE TABLE t AS <query> (FeatureCreateTableAsSelect;
// native on all built-in dialects).
//
//	db.CreateTableAs("active_users", pg.Default.Select(UsersID).From(Users).Where(UsersActive.Eq(true)))
func (db *DB) CreateTableAs(table string, q any) *CreateTableAsBuilder {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	return &CreateTableAsBuilder{db: db, table: table, q: e}
}

// Temporary creates a temporary table (FeatureCreateTemporaryTable).
func (b *CreateTableAsBuilder) Temporary() *CreateTableAsBuilder {
	b.temporary = true
	return b
}

// Columns names the created table's columns explicitly.
func (b *CreateTableAsBuilder) Columns(cols ...string) *CreateTableAsBuilder {
	b.cols = append(b.cols, cols...)
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *CreateTableAsBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the CREATE TABLE AS with values inlined as literals.
func (b *CreateTableAsBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *CreateTableAsBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.table == "" {
		c.fail(errors.New("squill: CREATE TABLE AS requires a table name"))
		return
	}
	if !c.d.Supports(FeatureCreateTableAsSelect) {
		c.unsupported(FeatureCreateTableAsSelect)
		return
	}
	c.write("CREATE ")
	if b.temporary {
		if !c.d.Supports(FeatureCreateTemporaryTable) {
			c.unsupported(FeatureCreateTemporaryTable)
			return
		}
		keyword := "TEMPORARY"
		if t, ok := c.d.(tempTabler); ok {
			keyword = t.tempTableKeyword()
		}
		if keyword == "" {
			c.unsupported(FeatureCreateTemporaryTable)
			return
		}
		c.write(keyword)
		c.writeByte(' ')
	}
	c.write("TABLE ")
	writeQualifiedIdent(c, b.table)
	if len(b.cols) > 0 {
		c.write(" (")
		writeIdentList(c, b.cols)
		c.writeByte(')')
	}
	c.write(" AS ")
	b.q.writeSQL(c)
}
