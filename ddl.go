package squill

import "errors"

// DropTableBuilder builds DROP TABLE [IF EXISTS] t.
type DropTableBuilder struct {
	db       *DB
	table    string
	ifExists bool
}

// DropTable starts a DROP TABLE t statement.
func (db *DB) DropTable(table string) *DropTableBuilder {
	return &DropTableBuilder{db: db, table: table}
}

// IfExists adds IF EXISTS. PostgreSQL/MySQL/SQLite native; Oracle returns
// *UnsupportedError (FeatureDropIfExists).
func (b *DropTableBuilder) IfExists() *DropTableBuilder {
	b.ifExists = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DropTableBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *DropTableBuilder) writeSQL(c *ctx) {
	if b.table == "" {
		c.fail(errors.New("squill: DROP TABLE requires a table name"))
		return
	}
	c.write("DROP TABLE ")
	if b.ifExists {
		if !c.d.Supports(FeatureDropIfExists) {
			c.unsupported(FeatureDropIfExists)
			return
		}
		c.write("IF EXISTS ")
	}
	c.ident(b.table)
}

// TruncateBuilder builds TRUNCATE TABLE t.
type TruncateBuilder struct {
	db    *DB
	table string
}

// Truncate starts a TRUNCATE TABLE t statement. PostgreSQL, MySQL and Oracle
// native; SQLite has no TRUNCATE and returns *UnsupportedError
// (FeatureTruncate) — use a DELETE statement there.
func (db *DB) Truncate(table string) *TruncateBuilder {
	return &TruncateBuilder{db: db, table: table}
}

// ToSQL renders the statement for the factory's dialect.
func (b *TruncateBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *TruncateBuilder) writeSQL(c *ctx) {
	if b.table == "" {
		c.fail(errors.New("squill: TRUNCATE requires a table name"))
		return
	}
	if !c.d.Supports(FeatureTruncate) {
		c.unsupported(FeatureTruncate)
		return
	}
	c.write("TRUNCATE TABLE ")
	c.ident(b.table)
}

// CreateIndexBuilder builds CREATE [UNIQUE] INDEX name ON table (cols...).
type CreateIndexBuilder struct {
	db     *DB
	name   string
	table  string
	cols   []string
	unique bool
}

// CreateIndex starts a CREATE INDEX name statement.
func (db *DB) CreateIndex(name string) *CreateIndexBuilder {
	return &CreateIndexBuilder{db: db, name: name}
}

// On sets the indexed table.
func (b *CreateIndexBuilder) On(table string) *CreateIndexBuilder {
	b.table = table
	return b
}

// Columns sets the indexed columns.
func (b *CreateIndexBuilder) Columns(cols ...string) *CreateIndexBuilder {
	b.cols = append(b.cols, cols...)
	return b
}

// Unique makes the index UNIQUE.
func (b *CreateIndexBuilder) Unique() *CreateIndexBuilder {
	b.unique = true
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *CreateIndexBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *CreateIndexBuilder) writeSQL(c *ctx) {
	if b.name == "" {
		c.fail(errors.New("squill: CREATE INDEX requires an index name"))
		return
	}
	if b.table == "" {
		c.fail(errors.New("squill: CREATE INDEX requires On(table)"))
		return
	}
	if len(b.cols) == 0 {
		c.fail(errors.New("squill: CREATE INDEX requires at least one column"))
		return
	}
	c.write("CREATE ")
	if b.unique {
		c.write("UNIQUE ")
	}
	c.write("INDEX ")
	c.ident(b.name)
	c.write(" ON ")
	c.ident(b.table)
	c.write(" (")
	writeIdentList(c, b.cols)
	c.writeByte(')')
}
