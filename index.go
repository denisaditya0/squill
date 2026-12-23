package squill

import (
	"errors"

	"fmt"
)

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
	return renderWith(b.db, b)
}

// ToRawSQL renders the CREATE INDEX with values inlined as dialect literals.
func (b *CreateIndexBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *CreateIndexBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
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
		if !validSimpleIdent(b.using) {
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
	return renderWith(b.db, b)
}

// ToRawSQL renders the DROP INDEX with values inlined as dialect literals.
func (b *DropIndexBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *DropIndexBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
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

// validSimpleIdent accepts a single SQL identifier word (no dots): index
// access-method tokens such as btree/gin are identifiers, not dotted paths.
func validSimpleIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && c >= '0' && c <= '9':
		default:
			return false
		}
	}
	return true
}
