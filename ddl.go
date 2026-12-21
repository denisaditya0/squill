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

// ---------- ALTER TABLE ----------

type alterKind int

const (
	alterAddColumn alterKind = iota
	alterDropColumn
	alterRenameColumn
)

type alterAction struct {
	kind    alterKind
	name    string
	newName string
	typ     Type
}

// AlterTableBuilder builds a basic ALTER TABLE statement with add/drop/rename
// column actions.
type AlterTableBuilder struct {
	db      *DB
	table   string
	actions []alterAction
}

// AlterTable starts an ALTER TABLE table statement.
func (db *DB) AlterTable(table string) *AlterTableBuilder {
	return &AlterTableBuilder{db: db, table: table}
}

// AddColumn adds ADD COLUMN name TYPE (Oracle renders ADD (name TYPE), since it
// does not take the COLUMN keyword; FeatureAlterAddColumnKeyword).
func (b *AlterTableBuilder) AddColumn(name string, t Type) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterAddColumn, name: name, typ: t})
	return b
}

// DropColumn adds DROP COLUMN name.
func (b *AlterTableBuilder) DropColumn(name string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterDropColumn, name: name})
	return b
}

// RenameColumn adds RENAME COLUMN oldName TO newName.
func (b *AlterTableBuilder) RenameColumn(oldName, newName string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterRenameColumn, name: oldName, newName: newName})
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *AlterTableBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *AlterTableBuilder) writeSQL(c *ctx) {
	if b.table == "" {
		c.fail(errors.New("squill: ALTER TABLE requires a table name"))
		return
	}
	if len(b.actions) == 0 {
		c.fail(errors.New("squill: ALTER TABLE requires at least one action"))
		return
	}
	if len(b.actions) > 1 {
		hasRename := false
		for _, a := range b.actions {
			if a.kind == alterRenameColumn {
				hasRename = true
				break
			}
		}
		// PostgreSQL cannot combine RENAME COLUMN with other actions in one
		// ALTER TABLE (and SQLite/Oracle do not support multiple actions).
		if hasRename && !c.d.Supports(FeatureAlterRenameCombined) {
			c.unsupported(FeatureAlterRenameCombined)
			return
		}
		if !c.d.Supports(FeatureAlterMultipleActions) {
			c.unsupported(FeatureAlterMultipleActions)
			return
		}
	}
	c.write("ALTER TABLE ")
	c.ident(b.table)
	c.writeByte(' ')
	for i, a := range b.actions {
		if i > 0 {
			c.write(", ")
		}
		switch a.kind {
		case alterAddColumn:
			if a.name == "" {
				c.fail(errors.New("squill: AddColumn requires a column name"))
				return
			}
			typeName, err := c.d.RenderType(a.typ)
			if err != nil {
				c.fail(err)
				return
			}
			if c.d.Supports(FeatureAlterAddColumnKeyword) {
				c.write("ADD COLUMN ")
				c.ident(a.name)
				c.writeByte(' ')
				c.write(typeName)
			} else {
				c.write("ADD (")
				c.ident(a.name)
				c.writeByte(' ')
				c.write(typeName)
				c.writeByte(')')
			}
		case alterDropColumn:
			if a.name == "" {
				c.fail(errors.New("squill: DropColumn requires a column name"))
				return
			}
			c.write("DROP COLUMN ")
			c.ident(a.name)
		case alterRenameColumn:
			if a.name == "" || a.newName == "" {
				c.fail(errors.New("squill: RenameColumn requires old and new column names"))
				return
			}
			c.write("RENAME COLUMN ")
			c.ident(a.name)
			c.write(" TO ")
			c.ident(a.newName)
		}
	}
}
