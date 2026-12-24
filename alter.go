package squill

import (
	"errors"
)

// ---------- ALTER TABLE ----------

type alterKind int

const (
	alterAddColumn alterKind = iota
	alterDropColumn
	alterDropColumnIfExists
	alterRenameColumn
	alterAlterColumnType
	alterAlterColumnDefault
	alterDropColumnDefault
	alterSetNotNull
	alterDropNotNull
	alterAddConstraint
	alterDropConstraint
	alterRenameTable
)

// ConstraintKind identifies a constraint for DropConstraint on dialects whose
// DROP syntax depends on the kind (MySQL: DROP INDEX / DROP CHECK /
// DROP FOREIGN KEY / DROP PRIMARY KEY).
type ConstraintKind int

const (
	ConstraintPrimaryKey ConstraintKind = iota
	ConstraintUnique
	ConstraintCheck
	ConstraintForeignKey
)

// ColumnOption configures an AddColumn action.
type ColumnOption func(*columnDef)

// WithNotNull adds NOT NULL to an added column.
func WithNotNull() ColumnOption {
	return func(col *columnDef) { col.notNull = true }
}

// WithDefault adds a literal DEFAULT to an added column.
func WithDefault(v any) ColumnOption {
	return func(col *columnDef) {
		col.hasDefault = true
		col.defaultVal = v
		col.defaultIsExpr = false
		col.defaultExpr = nil
	}
}

// WithDefaultExpr adds a DEFAULT expression to an added column (constant SQL;
// DDL cannot bind).
func WithDefaultExpr(e any) ColumnOption {
	return func(col *columnDef) {
		col.hasDefault = true
		col.defaultIsExpr = true
		col.defaultExpr = exprOrInvalid(e)
	}
}

// WithIfNotExists adds IF NOT EXISTS to ADD COLUMN (PostgreSQL only;
// FeatureAlterAddColumnIfNotExists).
func WithIfNotExists() ColumnOption {
	return func(col *columnDef) { col.ifNotExists = true }
}

type alterAction struct {
	kind        alterKind
	name        string
	newName     string
	typ         Type
	col         *columnDef
	val         any
	defaultExpr Expr
	con         *tableConstraint
	conKind     ConstraintKind
	hasConKind  bool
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

// AddColumn adds ADD COLUMN name TYPE, configured with ColumnOptions:
//
//	AlterTable("users").AddColumn("age", squill.Int32, squill.WithDefault(0), squill.WithNotNull())
//	AlterTable("users").AddColumn("age", squill.Int32, squill.WithIfNotExists())
//
// Oracle renders ADD (name TYPE ...) since it does not take the COLUMN keyword
// (FeatureAlterAddColumnKeyword); IF NOT EXISTS is PostgreSQL only
// (FeatureAlterAddColumnIfNotExists).
func (b *AlterTableBuilder) AddColumn(name string, t Type, opts ...ColumnOption) *AlterTableBuilder {
	col := &columnDef{name: name, typ: t}
	for _, o := range opts {
		if o != nil {
			o(col)
		}
	}
	b.actions = append(b.actions, alterAction{kind: alterAddColumn, col: col})
	return b
}

// DropColumn adds DROP COLUMN name.
func (b *AlterTableBuilder) DropColumn(name string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterDropColumn, name: name})
	return b
}

// DropColumnIfExists adds DROP COLUMN IF EXISTS name (PostgreSQL only;
// FeatureDropColumnIfExists).
func (b *AlterTableBuilder) DropColumnIfExists(name string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterDropColumnIfExists, name: name})
	return b
}

// RenameColumn adds RENAME COLUMN oldName TO newName.
func (b *AlterTableBuilder) RenameColumn(oldName, newName string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterRenameColumn, name: oldName, newName: newName})
	return b
}

// AlterColumn changes a column type. Native on PostgreSQL
// (ALTER COLUMN c TYPE t), MySQL (MODIFY COLUMN c t) and Oracle
// (MODIFY (c t)); SQLite returns *UnsupportedError (FeatureAlterColumnType).
func (b *AlterTableBuilder) AlterColumn(name string, t Type) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterAlterColumnType, name: name, typ: t})
	return b
}

// ColumnDefault sets a column default from a typed Go value (rendered as an
// inline DDL literal, like CreateTable's Default). Native on PostgreSQL/MySQL
// (ALTER COLUMN c SET DEFAULT) and Oracle (MODIFY (c DEFAULT v)); SQLite
// returns *UnsupportedError (FeatureAlterColumnDefault).
func (b *AlterTableBuilder) ColumnDefault(name string, v any) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterAlterColumnDefault, name: name, val: v})
	return b
}

// ColumnDefaultExpr sets a column default expression (CURRENT_TIMESTAMP,
// functions, ...). The expression must be constant: DDL cannot bind parameters
// (writeDDLExpr rejects them).
func (b *AlterTableBuilder) ColumnDefaultExpr(name string, e any) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterAlterColumnDefault, name: name, defaultExpr: exprOrInvalid(e)})
	return b
}

// DropColumnDefault removes a column default (Oracle renders
// MODIFY (c DEFAULT NULL)).
func (b *AlterTableBuilder) DropColumnDefault(name string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterDropColumnDefault, name: name})
	return b
}

// SetNotNull adds a NOT NULL constraint to a column. Native on PostgreSQL
// (ALTER COLUMN c SET NOT NULL) and Oracle (MODIFY (c NOT NULL)); MySQL (needs
// the full column type) and SQLite return *UnsupportedError
// (FeatureAlterColumnNotNull).
func (b *AlterTableBuilder) SetNotNull(name string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterSetNotNull, name: name})
	return b
}

// DropNotNull drops a column NOT NULL constraint (PostgreSQL
// DROP NOT NULL, Oracle MODIFY (c NULL)).
func (b *AlterTableBuilder) DropNotNull(name string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterDropNotNull, name: name})
	return b
}

// AddUnique adds ADD CONSTRAINT name UNIQUE (cols...). Native on PostgreSQL,
// MySQL and Oracle; SQLite returns *UnsupportedError
// (FeatureAlterAddConstraint).
func (b *AlterTableBuilder) AddUnique(name string, cols ...string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterAddConstraint, name: name,
		con: &tableConstraint{kind: constraintUnique, cols: append([]string(nil), cols...)}})
	return b
}

// AddCheck adds ADD CONSTRAINT name CHECK (cond). The condition must be
// constant (DDL cannot bind).
func (b *AlterTableBuilder) AddCheck(name string, cond any) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterAddConstraint, name: name,
		con: &tableConstraint{kind: constraintCheck, check: exprOrInvalid(cond)}})
	return b
}

// AddForeignKey adds ADD CONSTRAINT name FOREIGN KEY (cols) REFERENCES ...;
// refCols may be omitted only where the dialect supports an implicit target.
func (b *AlterTableBuilder) AddForeignKey(name string, cols []string, refTable any, refCols ...string) *AlterTableBuilder {
	con := &tableConstraint{kind: constraintForeignKey, cols: append([]string(nil), cols...),
		refCols: append([]string(nil), refCols...)}
	if e := toExpr(refTable); e != nil {
		con.refTable = e
	} else {
		con.refTable = invalidExpr{refTable}
	}
	b.actions = append(b.actions, alterAction{kind: alterAddConstraint, name: name, con: con})
	return b
}

// DropConstraint adds DROP CONSTRAINT name. Native on PostgreSQL and Oracle;
// MySQL needs the constraint kind and renders DROP INDEX (unique), DROP CHECK,
// DROP FOREIGN KEY or DROP PRIMARY KEY, so pass a ConstraintKind there:
//
//	AlterTable("users").DropConstraint("users_email_key", squill.ConstraintUnique)
func (b *AlterTableBuilder) DropConstraint(name string, kind ...ConstraintKind) *AlterTableBuilder {
	a := alterAction{kind: alterDropConstraint, name: name}
	if len(kind) > 0 {
		a.conKind = kind[0]
		a.hasConKind = true
	}
	b.actions = append(b.actions, a)
	return b
}

// RenameTable adds RENAME TO newName (native on all built-in dialects,
// FeatureAlterRenameTable). Cannot be combined with other actions except where
// FeatureAlterRenameCombined is native.
func (b *AlterTableBuilder) RenameTable(newName string) *AlterTableBuilder {
	b.actions = append(b.actions, alterAction{kind: alterRenameTable, newName: newName})
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *AlterTableBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the ALTER TABLE with values inlined as dialect literals.
func (b *AlterTableBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *AlterTableBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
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
			if a.kind == alterRenameColumn || a.kind == alterRenameTable {
				hasRename = true
				break
			}
		}
		// PostgreSQL cannot combine RENAME with other actions in one ALTER
		// TABLE (and SQLite/Oracle do not support multiple actions).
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
	writeQualifiedIdent(c, b.table)
	c.writeByte(' ')
	for i, a := range b.actions {
		if i > 0 {
			c.write(", ")
		}
		b.writeAlterAction(c, a)
		if c.err != nil {
			return
		}
	}
}

func alterStyleOf(c *ctx) alterStyle {
	if s, ok := c.d.(alterStyler); ok {
		return s.alterColumnStyle()
	}
	return alterStyleNone
}

func (b *AlterTableBuilder) writeAlterAction(c *ctx, a alterAction) {
	style := alterStyleOf(c)
	switch a.kind {
	case alterAddColumn:
		if c.d.Support(FeatureAlterAddColumnKeyword) == SupportNone {
			c.unsupported(FeatureAlterAddColumnKeyword)
			return
		}
		col := a.col
		if col == nil {
			col = &columnDef{name: a.name, typ: a.typ}
		}
		if col.name == "" {
			c.fail(errors.New("squill: AddColumn requires a column name"))
			return
		}
		if col.ifNotExists && !c.d.Supports(FeatureAlterAddColumnIfNotExists) {
			c.unsupported(FeatureAlterAddColumnIfNotExists)
			return
		}
		typeName, err := c.d.RenderType(col.typ)
		if err != nil {
			c.fail(err)
			return
		}
		if c.d.Supports(FeatureAlterAddColumnKeyword) {
			c.write("ADD COLUMN ")
			if col.ifNotExists {
				c.write("IF NOT EXISTS ")
			}
			writeAddedColumnBody(c, col, typeName, false)
		} else {
			c.write("ADD ")
			writeAddedColumnBody(c, col, typeName, true)
		}
	case alterDropColumn:
		if a.name == "" {
			c.fail(errors.New("squill: DropColumn requires a column name"))
			return
		}
		c.write("DROP COLUMN ")
		c.ident(a.name)
	case alterDropColumnIfExists:
		if a.name == "" {
			c.fail(errors.New("squill: DropColumnIfExists requires a column name"))
			return
		}
		if !c.d.Supports(FeatureDropColumnIfExists) {
			c.unsupported(FeatureDropColumnIfExists)
			return
		}
		c.write("DROP COLUMN IF EXISTS ")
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
	case alterAlterColumnType:
		if a.name == "" {
			c.fail(errors.New("squill: AlterColumn requires a column name"))
			return
		}
		if !c.d.Supports(FeatureAlterColumnType) || style == alterStyleNone {
			c.unsupported(FeatureAlterColumnType)
			return
		}
		typeName, err := c.d.RenderType(a.typ)
		if err != nil {
			c.fail(err)
			return
		}
		switch style {
		case alterStylePostgres:
			c.write("ALTER COLUMN ")
			c.ident(a.name)
			c.write(" TYPE ")
			c.write(typeName)
		case alterStyleMySQL:
			c.write("MODIFY COLUMN ")
			c.ident(a.name)
			c.writeByte(' ')
			c.write(typeName)
		case alterStyleOracle:
			c.write("MODIFY (")
			c.ident(a.name)
			c.writeByte(' ')
			c.write(typeName)
			c.writeByte(')')
		}
	case alterAlterColumnDefault:
		if a.name == "" {
			c.fail(errors.New("squill: ColumnDefault requires a column name"))
			return
		}
		if !c.d.Supports(FeatureAlterColumnDefault) {
			c.unsupported(FeatureAlterColumnDefault)
			return
		}
		switch style {
		case alterStylePostgres, alterStyleMySQL:
			c.write("ALTER COLUMN ")
			c.ident(a.name)
			c.write(" SET DEFAULT ")
		case alterStyleOracle:
			c.write("MODIFY (")
			c.ident(a.name)
			c.write(" DEFAULT ")
		default:
			c.unsupported(FeatureAlterColumnDefault)
			return
		}
		if a.defaultExpr != nil {
			writeDDLExpr(c, a.defaultExpr)
		} else {
			writeDefaultValue(c, a.val)
		}
		if style == alterStyleOracle {
			c.writeByte(')')
		}
	case alterDropColumnDefault:
		if a.name == "" {
			c.fail(errors.New("squill: DropColumnDefault requires a column name"))
			return
		}
		if !c.d.Supports(FeatureAlterColumnDefault) {
			c.unsupported(FeatureAlterColumnDefault)
			return
		}
		switch style {
		case alterStylePostgres, alterStyleMySQL:
			c.write("ALTER COLUMN ")
			c.ident(a.name)
			c.write(" DROP DEFAULT")
		case alterStyleOracle:
			c.write("MODIFY (")
			c.ident(a.name)
			c.write(" DEFAULT NULL)")
		default:
			c.unsupported(FeatureAlterColumnDefault)
		}
	case alterSetNotNull, alterDropNotNull:
		if a.name == "" {
			c.fail(errors.New("squill: SetNotNull/DropNotNull requires a column name"))
			return
		}
		if !c.d.Supports(FeatureAlterColumnNotNull) {
			c.unsupported(FeatureAlterColumnNotNull)
			return
		}
		notNull := a.kind == alterSetNotNull
		switch style {
		case alterStylePostgres:
			c.write("ALTER COLUMN ")
			c.ident(a.name)
			if notNull {
				c.write(" SET NOT NULL")
			} else {
				c.write(" DROP NOT NULL")
			}
		case alterStyleOracle:
			c.write("MODIFY (")
			c.ident(a.name)
			if notNull {
				c.write(" NOT NULL)")
			} else {
				c.write(" NULL)")
			}
		default:
			c.unsupported(FeatureAlterColumnNotNull)
		}
	case alterAddConstraint:
		if a.name == "" {
			c.fail(errors.New("squill: AddConstraint requires a constraint name"))
			return
		}
		if a.con == nil {
			c.fail(errors.New("squill: AddConstraint requires a constraint definition"))
			return
		}
		if !c.d.Supports(FeatureAlterAddConstraint) {
			c.unsupported(FeatureAlterAddConstraint)
			return
		}
		c.write("ADD CONSTRAINT ")
		c.ident(a.name)
		c.writeByte(' ')
		writeTableConstraint(c, a.con)
	case alterDropConstraint:
		if a.name == "" {
			c.fail(errors.New("squill: DropConstraint requires a constraint name"))
			return
		}
		if !c.d.Supports(FeatureAlterDropConstraint) {
			c.unsupported(FeatureAlterDropConstraint)
			return
		}
		if style == alterStyleMySQL {
			if !a.hasConKind {
				c.fail(errors.New("squill: DropConstraint requires a ConstraintKind on MySQL (Unique, Check, ForeignKey or PrimaryKey)"))
				return
			}
			switch a.conKind {
			case ConstraintPrimaryKey:
				c.write("DROP PRIMARY KEY")
			case ConstraintUnique:
				c.write("DROP INDEX ")
				c.ident(a.name)
			case ConstraintCheck:
				c.write("DROP CHECK ")
				c.ident(a.name)
			case ConstraintForeignKey:
				c.write("DROP FOREIGN KEY ")
				c.ident(a.name)
			}
			return
		}
		c.write("DROP CONSTRAINT ")
		c.ident(a.name)
	case alterRenameTable:
		if a.newName == "" {
			c.fail(errors.New("squill: RenameTable requires a new table name"))
			return
		}
		if !c.d.Supports(FeatureAlterRenameTable) {
			c.unsupported(FeatureAlterRenameTable)
			return
		}
		c.write("RENAME TO ")
		c.ident(a.newName)
	}
}

// writeAddedColumnBody renders the column definition shared by ADD COLUMN and
// Oracle's ADD (...).
func writeAddedColumnBody(c *ctx, col *columnDef, typeName string, paren bool) {
	if paren {
		c.writeByte('(')
	}
	c.ident(col.name)
	c.writeByte(' ')
	c.write(typeName)
	if col.hasDefault {
		c.write(" DEFAULT ")
		if col.defaultIsExpr {
			writeDDLExpr(c, col.defaultExpr)
		} else {
			writeDefaultValue(c, col.defaultVal)
		}
	}
	if col.notNull {
		c.write(" NOT NULL")
	}
	if paren {
		c.writeByte(')')
	}
}
