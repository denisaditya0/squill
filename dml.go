package squill

import (
	"errors"
	"fmt"
)

// ---------- INSERT ----------

// InsertBuilder builds INSERT INTO ... VALUES ..., with optional WITH prefix,
// upsert clause (OnConflict) and RETURNING clause.
type InsertBuilder struct {
	db            *DB
	with          []*CTE
	into          Expr
	cols          []string
	rows          [][]Expr
	returning     []Expr
	upsert        *upsertClause
	updateWhere   []Expr
	fromSelect    Expr
	defaultValues bool
	ignore        bool
	replace       bool
}

// InsertInto starts an INSERT INTO t.
func (db *DB) InsertInto(t any) *InsertBuilder {
	e := toExpr(t)
	if e == nil {
		e = invalidExpr{t}
	}
	return &InsertBuilder{db: db, into: e}
}

// ReplaceInto starts a MySQL REPLACE INTO t / SQLite INSERT OR REPLACE INTO t
// statement (delete-then-insert semantics). PostgreSQL and Oracle return
// *UnsupportedError (FeatureReplaceInto); use OnConflict/DoUpdate there.
func (db *DB) ReplaceInto(t any) *InsertBuilder {
	b := db.InsertInto(t)
	b.replace = true
	return b
}

// Ignore makes the insert ignore conflicting rows: INSERT IGNORE INTO (MySQL)
// or INSERT OR IGNORE INTO (SQLite). PostgreSQL/PostgreSQL have no such
// modifier (use OnConflict/DoNothing) and return *UnsupportedError
// (FeatureInsertIgnore). Cannot be combined with ReplaceInto/OnConflict.
func (b *InsertBuilder) Ignore() *InsertBuilder {
	b.ignore = true
	return b
}

// Columns sets the target column list.
func (b *InsertBuilder) Columns(cols ...string) *InsertBuilder {
	b.cols = append(b.cols, cols...)
	return b
}

// Values adds one row. Non-Expr values are bound as parameters, so strings are
// values here, not SQL; pass Raw(...) for an expression.
func (b *InsertBuilder) Values(vals ...any) *InsertBuilder {
	row := make([]Expr, len(vals))
	for i, v := range vals {
		row[i] = toValueExpr(v)
	}
	b.rows = append(b.rows, row)
	return b
}

// FromSelect renders INSERT INTO t [(cols)] SELECT ... instead of VALUES(...).
// Cannot be combined with Values() or OnConflict().
func (b *InsertBuilder) FromSelect(q any) *InsertBuilder {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	b.fromSelect = e
	return b
}

// DefaultValues renders INSERT INTO t DEFAULT VALUES (all columns get their
// defaults). Native on PostgreSQL/SQLite, emulated on MySQL as
// INSERT INTO t () VALUES (); Oracle returns *UnsupportedError
// (FeatureDefaultValues). Cannot be combined with Columns, Values, FromSelect
// or OnConflict.
func (b *InsertBuilder) DefaultValues() *InsertBuilder {
	b.defaultValues = true
	return b
}

// Where adds a condition to the upsert update: on PostgreSQL/SQLite it
// renders ON CONFLICT ... DO UPDATE SET ... WHERE ..., and on Oracle the MERGE
// WHEN MATCHED THEN UPDATE SET ... WHERE ... clause. Only valid together with
// OnConflict(...).DoUpdate/DoUpdateSet (MySQL returns *UnsupportedError,
// FeatureUpsertUpdateWhere; plain inserts or DoNothing fail at ToSQL time).
func (b *InsertBuilder) Where(conds ...any) *InsertBuilder {
	b.updateWhere = appendConds(b.updateWhere, conds...)
	return b
}

// Returning adds a RETURNING clause. Dialects without RETURNING support (MySQL,
// Oracle) return *UnsupportedError at ToSQL time.
func (b *InsertBuilder) Returning(exprs ...any) *InsertBuilder {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if x := toExpr(e); x != nil {
			b.returning = append(b.returning, x)
		}
	}
	return b
}

// With attaches common table expressions.
func (b *InsertBuilder) With(ctes ...*CTE) *InsertBuilder {
	for _, cte := range ctes {
		if cte != nil {
			b.with = append(b.with, cte)
		}
	}
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *InsertBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *InsertBuilder) writeSQL(c *ctx) {
	if len(b.updateWhere) > 0 && b.upsert == nil {
		c.fail(errors.New("squill: Where on INSERT requires OnConflict(...).DoUpdate/DoUpdateSet"))
		return
	}
	if (b.ignore || b.replace) && b.upsert != nil {
		c.fail(errors.New("squill: Ignore()/ReplaceInto cannot be combined with OnConflict"))
		return
	}
	if b.defaultValues {
		if len(b.rows) > 0 || len(b.cols) > 0 || b.fromSelect != nil || b.upsert != nil {
			c.fail(errors.New("squill: DefaultValues cannot be combined with Columns, Values, FromSelect or OnConflict"))
			return
		}
		if c.d.Support(FeatureDefaultValues) == SupportNone {
			c.unsupported(FeatureDefaultValues)
			return
		}
		writeWith(c, b.with)
		if !b.writeInsertPrefix(c) {
			return
		}
		if c.d.Support(FeatureDefaultValues) == SupportEmulated {
			c.write(" () VALUES ()")
		} else {
			c.write(" DEFAULT VALUES")
		}
		if c.err != nil {
			return
		}
		writeReturning(c, b.returning)
		return
	}

	if b.fromSelect != nil {
		if len(b.rows) > 0 {
			c.fail(errors.New("squill: Insert cannot combine Values() and FromSelect()"))
			return
		}
		if b.upsert != nil {
			c.fail(errors.New("squill: upsert with FromSelect() is not supported"))
			return
		}
		writeWith(c, b.with)
		if !b.writeInsertPrefix(c) {
			return
		}
		if len(b.cols) > 0 {
			c.write(" (")
			writeIdentList(c, b.cols)
			c.writeByte(')')
		}
		c.writeByte(' ')
		b.fromSelect.writeSQL(c)
		if c.err != nil {
			return
		}
		writeReturning(c, b.returning)
		return
	}

	if len(b.rows) == 0 {
		c.fail(errors.New("squill: INSERT requires at least one Values row"))
		return
	}
	if len(b.cols) > 0 {
		for i, row := range b.rows {
			if len(row) != len(b.cols) {
				c.fail(fmt.Errorf("squill: INSERT row %d has %d values but %d columns", i+1, len(row), len(b.cols)))
				return
			}
		}
	}

	if b.upsert != nil {
		u := b.upsert
		if c.d.Support(FeatureUpsert) == SupportNone {
			c.unsupported(FeatureUpsert)
			return
		}
		if len(b.updateWhere) > 0 {
			if u.doNothing {
				c.fail(errors.New("squill: Where cannot be combined with DoNothing; use DoUpdate/DoUpdateSet"))
				return
			}
			if c.d.Support(FeatureUpsertUpdateWhere) == SupportNone {
				c.unsupported(FeatureUpsertUpdateWhere)
				return
			}
		}
		if u.constraintSet {
			if u.constraint == "" {
				c.fail(errors.New("squill: OnConstraint requires a constraint name"))
				return
			}
			if len(u.target) > 0 {
				c.fail(errors.New("squill: OnConstraint cannot be combined with OnConflict target columns"))
				return
			}
			if c.d.Support(FeatureUpsertOnConstraint) == SupportNone {
				c.unsupported(FeatureUpsertOnConstraint)
				return
			}
		}
		if u.doNothing && !c.d.Supports(FeatureUpsertDoNothing) {
			c.unsupported(FeatureUpsertDoNothing)
			return
		}
		if len(u.targetWhere) > 0 {
			if u.constraintSet {
				c.fail(errors.New("squill: TargetWhere cannot be combined with OnConstraint"))
				return
			}
			if c.d.Support(FeatureUpsertTargetWhere) == SupportNone {
				c.unsupported(FeatureUpsertTargetWhere)
				return
			}
		}
		if !u.doNothing && len(u.assignments) == 0 {
			c.fail(errors.New("squill: upsert DoUpdate requires at least one column or assignment"))
			return
		}
		c.upsertTarget = b.into
		switch c.d.UpsertStyle() {
		case UpsertStyleOnConflict:
			writeWith(c, b.with)
			b.writeInsertHead(c)
			if c.err != nil {
				return
			}
			b.writeUpsertTailOnConflict(c)
		case UpsertStyleOnDuplicateKey:
			writeWith(c, b.with)
			b.writeInsertHead(c)
			if c.err != nil {
				return
			}
			b.writeUpsertTailMySQL(c)
		case UpsertStyleMerge:
			b.writeUpsertMerge(c)
		default:
			c.unsupported(FeatureUpsert)
			return
		}
		if c.err != nil {
			return
		}
		writeReturning(c, b.returning)
		return
	}

	if len(b.rows) > 1 {
		switch c.d.Support(FeatureMultiRowInsert) {
		case SupportNone:
			c.unsupported(FeatureMultiRowInsert)
			return
		case SupportEmulated:
			b.writeInsertAll(c)
			if c.err != nil {
				return
			}
			writeReturning(c, b.returning)
			return
		}
	}

	writeWith(c, b.with)
	b.writeInsertHead(c)
	if c.err != nil {
		return
	}
	writeReturning(c, b.returning)
}

// writeInsertHead renders INSERT INTO table [(cols)] VALUES (...), (...).
func (b *InsertBuilder) writeInsertPrefix(c *ctx) bool {
	ignore, replace := "", ""
	if m, ok := c.d.(insertModifier); ok {
		ignore, replace = m.insertModifierPrefixes()
	}
	switch {
	case b.ignore && b.replace:
		c.fail(errors.New("squill: Ignore() cannot be combined with ReplaceInto"))
		return false
	case b.ignore:
		if !c.d.Supports(FeatureInsertIgnore) || ignore == "" {
			c.unsupported(FeatureInsertIgnore)
			return false
		}
		c.write(ignore)
	case b.replace:
		if !c.d.Supports(FeatureReplaceInto) || replace == "" {
			c.unsupported(FeatureReplaceInto)
			return false
		}
		c.write(replace)
	default:
		c.write("INSERT INTO")
	}
	c.writeByte(' ')
	b.into.writeSQL(c)
	return c.err == nil
}

func (b *InsertBuilder) writeInsertHead(c *ctx) {
	if !b.writeInsertPrefix(c) {
		return
	}
	if len(b.cols) > 0 {
		c.write(" (")
		writeIdentList(c, b.cols)
		c.writeByte(')')
	}
	c.write(" VALUES ")
	// Size the arg slice from the row shape instead of walking every value: the
	// common case is rectangular rows where one bind per value dominates, and
	// append grows the remainder when an expression binds more.
	if n := len(b.rows); n > 0 {
		c.reserveArgs(n * len(b.rows[0]))
	}
	for i, row := range b.rows {
		if i > 0 {
			c.write(", ")
		}
		c.writeByte('(')
		for j, v := range row {
			if j > 0 {
				c.write(", ")
			}
			v.writeSQL(c)
		}
		c.writeByte(')')
	}
}

// ---------- UPDATE ----------

type assignment struct {
	col string
	val Expr
}

// UpdateBuilder builds UPDATE ... SET ... WHERE ..., with optional WITH prefix
// and RETURNING clause.
type UpdateBuilder struct {
	db        *DB
	with      []*CTE
	table     Expr
	joins     []*joinClause
	sets      []assignment
	from      []Expr
	where     []Expr
	returning []Expr
}

// Update starts an UPDATE t.
func (db *DB) Update(t any) *UpdateBuilder {
	e := toExpr(t)
	if e == nil {
		e = invalidExpr{t}
	}
	return &UpdateBuilder{db: db, table: e}
}

// Set adds col = value. Non-Expr values are bound as parameters; pass Raw(...)
// for expressions such as credits + 1.
func (b *UpdateBuilder) Set(col string, val any) *UpdateBuilder {
	b.sets = append(b.sets, assignment{col: col, val: toValueExpr(val)})
	return b
}

// Join adds a multi-table UPDATE ... JOIN (MySQL only): UPDATE users JOIN
// orders ON ... SET ... . PostgreSQL/SQLite use Update.From; other dialects
// return *UnsupportedError (FeatureUpdateJoin). Set column names may be
// table-qualified (e.g. Set("users.name", ...)) and are quoted per part.
func (b *UpdateBuilder) Join(target any, on ...any) *UpdateBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	b.joins = append(b.joins, &joinClause{kind: joinInner, target: e, on: And(on...)})
	return b
}

// From adds UPDATE ... FROM tables (PostgreSQL, SQLite). MySQL and Oracle
// return *UnsupportedError (FeatureUpdateFrom).
func (b *UpdateBuilder) From(tables ...any) *UpdateBuilder {
	b.from = appendExprs(b.from, tables...)
	return b
}

// Where adds conditions (ANDed, nil skipped).
func (b *UpdateBuilder) Where(conds ...any) *UpdateBuilder {
	b.where = appendConds(b.where, conds...)
	return b
}

// Returning adds a RETURNING clause.
func (b *UpdateBuilder) Returning(exprs ...any) *UpdateBuilder {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if x := toExpr(e); x != nil {
			b.returning = append(b.returning, x)
		}
	}
	return b
}

// With attaches common table expressions.
func (b *UpdateBuilder) With(ctes ...*CTE) *UpdateBuilder {
	for _, cte := range ctes {
		if cte != nil {
			b.with = append(b.with, cte)
		}
	}
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *UpdateBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *UpdateBuilder) writeSQL(c *ctx) {
	writeWith(c, b.with)
	c.write("UPDATE ")
	b.table.writeSQL(c)
	if len(b.joins) > 0 {
		if !c.d.Supports(FeatureUpdateJoin) {
			c.unsupported(FeatureUpdateJoin)
			return
		}
		for _, j := range b.joins {
			c.write(" JOIN ")
			j.target.writeSQL(c)
			if j.on != nil {
				c.write(" ON ")
				j.on.writeSQL(c)
			}
		}
	}
	if len(b.sets) == 0 {
		c.fail(errors.New("squill: UPDATE requires at least one Set"))
		return
	}
	c.write(" SET ")
	for i, s := range b.sets {
		if i > 0 {
			c.write(", ")
		}
		writeColumnIdent(c, s.col)
		c.write(" = ")
		s.val.writeSQL(c)
	}
	if len(b.from) > 0 {
		if !c.d.Supports(FeatureUpdateFrom) {
			c.unsupported(FeatureUpdateFrom)
			return
		}
		c.write(" FROM ")
		writeExprList(c, b.from)
	}
	if len(b.where) > 0 {
		writeCondClause(c, " WHERE ", b.where)
	}
	writeReturning(c, b.returning)
}

// ---------- DELETE ----------

// DeleteBuilder builds DELETE FROM ... WHERE ..., with optional WITH prefix and
// RETURNING clause.
type DeleteBuilder struct {
	db        *DB
	with      []*CTE
	from      Expr
	using     []Expr
	where     []Expr
	returning []Expr
}

// DeleteFrom starts a DELETE FROM t.
func (db *DB) DeleteFrom(t any) *DeleteBuilder {
	e := toExpr(t)
	if e == nil {
		e = invalidExpr{t}
	}
	return &DeleteBuilder{db: db, from: e}
}

// Using adds DELETE ... USING tables (PostgreSQL only; other dialects return
// *UnsupportedError, FeatureDeleteUsing).
func (b *DeleteBuilder) Using(tables ...any) *DeleteBuilder {
	b.using = appendExprs(b.using, tables...)
	return b
}

// Where adds conditions (ANDed, nil skipped).
func (b *DeleteBuilder) Where(conds ...any) *DeleteBuilder {
	b.where = appendConds(b.where, conds...)
	return b
}

// Returning adds a RETURNING clause.
func (b *DeleteBuilder) Returning(exprs ...any) *DeleteBuilder {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if x := toExpr(e); x != nil {
			b.returning = append(b.returning, x)
		}
	}
	return b
}

// With attaches common table expressions.
func (b *DeleteBuilder) With(ctes ...*CTE) *DeleteBuilder {
	for _, cte := range ctes {
		if cte != nil {
			b.with = append(b.with, cte)
		}
	}
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DeleteBuilder) ToSQL() (string, []any, error) {
	return render(b.db.d, b)
}

func (b *DeleteBuilder) writeSQL(c *ctx) {
	writeWith(c, b.with)
	c.write("DELETE FROM ")
	b.from.writeSQL(c)
	if len(b.using) > 0 {
		if !c.d.Supports(FeatureDeleteUsing) {
			c.unsupported(FeatureDeleteUsing)
			return
		}
		c.write(" USING ")
		writeExprList(c, b.using)
	}
	if len(b.where) > 0 {
		writeCondClause(c, " WHERE ", b.where)
	}
	writeReturning(c, b.returning)
}

func writeReturning(c *ctx, returning []Expr) {
	if len(returning) == 0 {
		return
	}
	if !c.d.Supports(FeatureReturning) {
		c.unsupported(FeatureReturning)
		return
	}
	c.write(" RETURNING ")
	c.unqualified = true
	for i, e := range returning {
		if i > 0 {
			c.write(", ")
		}
		e.writeSQL(c)
	}
	c.unqualified = false
}

// writeColumnIdent quotes a column identifier; a single dotted path
// ("table"."col") is quoted per part so table-qualified columns work in
// UPDATE ... JOIN statements.
func writeColumnIdent(c *ctx, name string) {
	writeQualifiedIdent(c, name)
}
