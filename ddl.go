package squill

import (
	"errors"
	"fmt"
)

// DropTableBuilder builds DROP TABLE [IF EXISTS] t [CASCADE|RESTRICT].
type DropTableBuilder struct {
	db       *DB
	table    string
	ifExists bool
	cascade  bool
	restrict bool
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

// Cascade adds CASCADE (Oracle renders CASCADE CONSTRAINTS; FeatureDropTableCascade).
func (b *DropTableBuilder) Cascade() *DropTableBuilder {
	b.cascade = true
	return b
}

// Restrict adds RESTRICT (PostgreSQL only; FeatureDropTableCascade).
func (b *DropTableBuilder) Restrict() *DropTableBuilder {
	b.restrict = true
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
	writeQualifiedIdent(c, b.table)
	if b.cascade || b.restrict {
		if !c.d.Supports(FeatureDropTableCascade) {
			c.unsupported(FeatureDropTableCascade)
			return
		}
		keyword := ""
		if s, ok := c.d.(cascadeStyler); ok {
			if b.cascade {
				keyword = s.cascadeKeyword()
			} else {
				keyword = s.restrictKeyword()
			}
		}
		if keyword == "" {
			c.unsupported(FeatureDropTableCascade)
			return
		}
		c.writeByte(' ')
		c.write(keyword)
	}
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
	writeQualifiedIdent(c, b.table)
}

// indexItem is one key part of a CREATE INDEX: either an identifier (with an
// optional DESC modifier) or an expression.
type indexItem struct {
	name string
	expr Expr
}

// CreateIndexBuilder builds CREATE [UNIQUE] INDEX name ON table (cols...) with
// optional IF NOT EXISTS, expression/DESC key parts, INCLUDE columns and a
// partial-index WHERE predicate.
type CreateIndexBuilder struct {
	db           *DB
	name         string
	table        string
	items        []indexItem
	desc         map[string]bool
	include      []string
	unique       bool
	ifNotExists  bool
	using        string
	concurrently bool
	where        []Expr
}

// CreateIndex starts a CREATE INDEX name statement.
func (db *DB) CreateIndex(name string) *CreateIndexBuilder {
	return &CreateIndexBuilder{db: db, name: name}
}

// On sets the indexed table (schema.table paths are quoted per part).
func (b *CreateIndexBuilder) On(table string) *CreateIndexBuilder {
	b.table = table
	return b
}

// Columns appends identifier key parts.
func (b *CreateIndexBuilder) Columns(cols ...string) *CreateIndexBuilder {
	for _, c := range cols {
		b.items = append(b.items, indexItem{name: c})
	}
	return b
}

// Expressions appends expression key parts: CREATE INDEX ... ON t ((lower(name))).
// Native on all built-in dialects (MySQL 8.0.13+ functional indexes); the
// expression must be constant (index DDL cannot bind).
func (b *CreateIndexBuilder) Expressions(exprs ...any) *CreateIndexBuilder {
	for _, e := range exprs {
		b.items = append(b.items, indexItem{expr: exprOrInvalid(e)})
	}
	return b
}

// Descend marks the named key columns DESC (native on all built-in dialects,
// FeatureIndexDesc). The names must also be listed in Columns.
func (b *CreateIndexBuilder) Descend(cols ...string) *CreateIndexBuilder {
	if b.desc == nil {
		b.desc = make(map[string]bool, len(cols))
	}
	for _, c := range cols {
		b.desc[c] = true
	}
	return b
}

// Include appends non-key INCLUDE columns (PostgreSQL only;
// FeatureIndexInclude). MySQL/Oracle/SQLite return *UnsupportedError.
func (b *CreateIndexBuilder) Include(cols ...string) *CreateIndexBuilder {
	b.include = append(b.include, cols...)
	return b
}

// Unique makes the index UNIQUE.
func (b *CreateIndexBuilder) Unique() *CreateIndexBuilder {
	b.unique = true
	return b
}

// IfNotExists adds IF NOT EXISTS. Native on PostgreSQL and SQLite; MySQL and
// Oracle return *UnsupportedError (FeatureCreateIndexIfNotExists).
func (b *CreateIndexBuilder) IfNotExists() *CreateIndexBuilder {
	b.ifNotExists = true
	return b
}

// Where adds a partial-index predicate: CREATE INDEX ... WHERE cond. Native on
// PostgreSQL and SQLite; MySQL and Oracle return *UnsupportedError
// (FeaturePartialIndex). Use constant conditions (Raw) because DDL cannot bind
// parameters.
func (b *CreateIndexBuilder) Where(conds ...any) *CreateIndexBuilder {
	b.where = appendConds(b.where, conds...)
	return b
}

// Using sets the index access method (PostgreSQL ON t USING gin (...), MySQL
// ON t (...) USING BTREE). The method must be a code constant matching an
// identifier; SQLite/Oracle return *UnsupportedError (FeatureIndexUsing).
func (b *CreateIndexBuilder) Using(method string) *CreateIndexBuilder {
	b.using = method
	return b
}

// Concurrently adds CREATE INDEX CONCURRENTLY (PostgreSQL only;
// FeatureIndexConcurrently). It cannot run inside a transaction.
func (b *CreateIndexBuilder) Concurrently() *CreateIndexBuilder {
	b.concurrently = true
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
	if len(b.items) == 0 {
		c.fail(errors.New("squill: CREATE INDEX requires at least one column or expression"))
		return
	}
	if b.ifNotExists && !c.d.Supports(FeatureCreateIndexIfNotExists) {
		c.unsupported(FeatureCreateIndexIfNotExists)
		return
	}
	if len(b.where) > 0 && !c.d.Supports(FeaturePartialIndex) {
		c.unsupported(FeaturePartialIndex)
		return
	}
	hasExpr := false
	for _, it := range b.items {
		if it.expr != nil {
			hasExpr = true
			break
		}
	}
	if hasExpr && !c.d.Supports(FeatureIndexExpression) {
		c.unsupported(FeatureIndexExpression)
		return
	}
	if len(b.desc) > 0 {
		if !c.d.Supports(FeatureIndexDesc) {
			c.unsupported(FeatureIndexDesc)
			return
		}
		for name := range b.desc {
			found := false
			for _, it := range b.items {
				if it.expr == nil && it.name == name {
					found = true
					break
				}
			}
			if !found {
				c.fail(fmt.Errorf("squill: Descend(%q) requires the column in Columns", name))
				return
			}
		}
	}
	if len(b.include) > 0 && !c.d.Supports(FeatureIndexInclude) {
		c.unsupported(FeatureIndexInclude)
		return
	}
	if b.using != "" {
		if !sqlNameRe.MatchString(b.using) {
			c.fail(fmt.Errorf("squill: Using: invalid index method %q", b.using))
			return
		}
		if !c.d.Supports(FeatureIndexUsing) {
			c.unsupported(FeatureIndexUsing)
			return
		}
	}
	if b.concurrently && !c.d.Supports(FeatureIndexConcurrently) {
		c.unsupported(FeatureIndexConcurrently)
		return
	}
	usingPlace := indexUsingNone
	if b.using != "" {
		if p, ok := c.d.(indexUsingPlacer); ok {
			usingPlace = p.indexUsingPlacement()
		}
		if usingPlace == indexUsingNone {
			c.unsupported(FeatureIndexUsing)
			return
		}
	}
	c.write("CREATE ")
	if b.unique {
		c.write("UNIQUE ")
	}
	c.write("INDEX ")
	if b.concurrently {
		c.write("CONCURRENTLY ")
	}
	if b.ifNotExists {
		c.write("IF NOT EXISTS ")
	}
	c.ident(b.name)
	c.write(" ON ")
	writeQualifiedIdent(c, b.table)
	if usingPlace == indexUsingAfterTable {
		c.write(" USING ")
		c.write(b.using)
	}
	c.write(" (")
	extraParens := false
	if t, ok := c.d.(interface{ indexExpressionParens() bool }); ok {
		extraParens = t.indexExpressionParens()
	}
	for i, it := range b.items {
		if i > 0 {
			c.write(", ")
		}
		if it.expr != nil {
			if extraParens {
				c.writeByte('(')
			}
			writeDDLExpr(c, it.expr)
			if c.err != nil {
				return
			}
			if extraParens {
				c.writeByte(')')
			}
			continue
		}
		c.ident(it.name)
		if b.desc[it.name] {
			c.write(" DESC")
		}
	}
	c.writeByte(')')
	if usingPlace == indexUsingAfterColumns {
		c.write(" USING ")
		c.write(b.using)
	}
	if len(b.include) > 0 {
		c.write(" INCLUDE (")
		writeIdentList(c, b.include)
		c.writeByte(')')
	}
	if len(b.where) > 0 {
		c.write(" WHERE ")
		writeDDLConds(c, b.where)
	}
}

// DropIndexBuilder builds DROP INDEX [IF EXISTS] name. MySQL requires
// On(table): DROP INDEX name ON table.
type DropIndexBuilder struct {
	db       *DB
	name     string
	table    string
	ifExists bool
}

// DropIndex starts a DROP INDEX name statement.
func (db *DB) DropIndex(name string) *DropIndexBuilder {
	return &DropIndexBuilder{db: db, name: name}
}

// IfExists adds IF EXISTS. Native on PostgreSQL and SQLite; MySQL/Oracle return
// *UnsupportedError (FeatureDropIndexIfExists).
func (b *DropIndexBuilder) IfExists() *DropIndexBuilder {
	b.ifExists = true
	return b
}

// On sets the table for dialects that require DROP INDEX name ON table (MySQL).
func (b *DropIndexBuilder) On(table string) *DropIndexBuilder {
	b.table = table
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DropIndexBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *DropIndexBuilder) writeSQL(c *ctx) {
	if b.name == "" {
		c.fail(errors.New("squill: DROP INDEX requires an index name"))
		return
	}
	if b.ifExists && !c.d.Supports(FeatureDropIndexIfExists) {
		c.unsupported(FeatureDropIndexIfExists)
		return
	}
	needsTable := false
	if d, ok := c.d.(dropIndexTabler); ok {
		needsTable = d.dropIndexNeedsTable()
	}
	c.write("DROP INDEX ")
	if b.ifExists {
		c.write("IF EXISTS ")
	}
	if needsTable {
		if b.table == "" {
			c.fail(errors.New("squill: DROP INDEX requires On(table) for this dialect"))
			return
		}
		c.ident(b.name)
		c.write(" ON ")
		writeQualifiedIdent(c, b.table)
		return
	}
	writeQualifiedIdent(c, b.name)
}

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
