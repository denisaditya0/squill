package squill

import "errors"

// ---------- INSERT ----------

// InsertBuilder builds INSERT INTO ... VALUES ..., with optional WITH prefix
// and RETURNING clause.
type InsertBuilder struct {
	db        *DB
	with      []*CTE
	into      Expr
	cols      []string
	rows      [][]Expr
	returning []Expr
}

// InsertInto starts an INSERT INTO t.
func (db *DB) InsertInto(t any) *InsertBuilder {
	e := toExpr(t)
	if e == nil {
		e = invalidExpr{t}
	}
	return &InsertBuilder{db: db, into: e}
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
	writeWith(c, b.with)
	c.write("INSERT INTO ")
	b.into.writeSQL(c)
	if len(b.cols) > 0 {
		c.write(" (")
		for i, col := range b.cols {
			if i > 0 {
				c.write(", ")
			}
			c.ident(col)
		}
		c.writeByte(')')
	}
	if len(b.rows) == 0 {
		c.fail(errors.New("squill: INSERT requires at least one Values row"))
		return
	}
	c.write(" VALUES ")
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
	writeReturning(c, b.returning)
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
	sets      []assignment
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
	if len(b.sets) == 0 {
		c.fail(errors.New("squill: UPDATE requires at least one Set"))
		return
	}
	c.write(" SET ")
	for i, s := range b.sets {
		if i > 0 {
			c.write(", ")
		}
		c.ident(s.col)
		c.write(" = ")
		s.val.writeSQL(c)
	}
	if len(b.where) > 0 {
		c.write(" WHERE ")
		writeCondList(c, b.where)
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
	if len(b.where) > 0 {
		c.write(" WHERE ")
		writeCondList(c, b.where)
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
