package squill

import "errors"

var errNilUnionBranch = errors.New("squill: union branch is nil")

type setOp int

const (
	setOpNone setOp = iota
	setOpUnion
	setOpUnionAll
	setOpIntersect
	setOpIntersectAll
	setOpExcept
	setOpExceptAll
)

type unionPart struct {
	op setOp // setOpNone for the first branch
	q  Expr
}

// UnionBuilder builds a UNION / UNION ALL of complete queries, with optional
// WITH prefix, ORDER BY and LIMIT/OFFSET applied to the combined result.
type UnionBuilder struct {
	db            *DB
	with          []*CTE
	parts         []unionPart
	orderBy       []Expr
	limit         *uint64
	offset        *uint64
	parenthesized bool
}

func newUnion(db *DB, first any, rest []any, op setOp) *UnionBuilder {
	u := &UnionBuilder{db: db, parts: []unionPart{{q: exprOrInvalid(first)}}}
	for _, r := range rest {
		u.parts = append(u.parts, unionPart{op: op, q: exprOrInvalid(r)})
	}
	return u
}

// Union combines queries with UNION.
func (db *DB) Union(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, setOpUnion)
}

// UnionAll combines queries with UNION ALL.
func (db *DB) UnionAll(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, setOpUnionAll)
}

// Intersect combines queries with INTERSECT (MySQL 8.0.31+, SQLite 3.39+).
func (db *DB) Intersect(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, setOpIntersect)
}

// Except combines queries with EXCEPT (MySQL 8.0.31+, SQLite 3.39+).
func (db *DB) Except(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, setOpExcept)
}

// IntersectAll combines queries with INTERSECT ALL (PostgreSQL, MySQL
// 8.0.31+; SQLite/Oracle return *UnsupportedError, FeatureSetOpAll).
func (db *DB) IntersectAll(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, setOpIntersectAll)
}

// ExceptAll combines queries with EXCEPT ALL (PostgreSQL, MySQL 8.0.31+;
// SQLite/Oracle return *UnsupportedError, FeatureSetOpAll).
func (db *DB) ExceptAll(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, setOpExceptAll)
}

// IntersectAll appends another query with INTERSECT ALL.
func (u *UnionBuilder) IntersectAll(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: setOpIntersectAll, q: exprOrInvalid(q)})
	return u
}

// ExceptAll appends another query with EXCEPT ALL.
func (u *UnionBuilder) ExceptAll(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: setOpExceptAll, q: exprOrInvalid(q)})
	return u
}

// Union appends another query with UNION.
func (u *UnionBuilder) Union(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: setOpUnion, q: exprOrInvalid(q)})
	return u
}

// UnionAll appends another query with UNION ALL.
func (u *UnionBuilder) UnionAll(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: setOpUnionAll, q: exprOrInvalid(q)})
	return u
}

// Intersect appends another query with INTERSECT.
func (u *UnionBuilder) Intersect(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: setOpIntersect, q: exprOrInvalid(q)})
	return u
}

// Except appends another query with EXCEPT.
func (u *UnionBuilder) Except(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: setOpExcept, q: exprOrInvalid(q)})
	return u
}

// With attaches common table expressions.
func (u *UnionBuilder) With(ctes ...*CTE) *UnionBuilder {
	for _, cte := range ctes {
		if cte != nil {
			u.with = append(u.with, cte)
		}
	}
	return u
}

// OrderBy adds ORDER BY terms for the combined result.
func (u *UnionBuilder) OrderBy(terms ...any) *UnionBuilder {
	for _, t := range terms {
		if t == nil {
			continue
		}
		if x := toExpr(t); x != nil {
			u.orderBy = append(u.orderBy, x)
		}
	}
	return u
}

// Limit sets LIMIT for the combined result.
func (u *UnionBuilder) Limit(n uint64) *UnionBuilder {
	u.limit = &n
	return u
}

// Offset sets OFFSET for the combined result. Without Limit() the render
// depends on FeatureOffsetOnly: native, emulated (MySQL/SQLite pin a LIMIT
// sentinel, Oracle 11g wraps in ROWNUM) or *UnsupportedError on SupportNone.
func (u *UnionBuilder) Offset(n uint64) *UnionBuilder {
	u.offset = &n
	return u
}

// Parenthesized wraps every branch in parentheses: (q1) UNION (q2).
// Native on PostgreSQL, MySQL and Oracle; SQLite returns *UnsupportedError
// (FeatureParenthesizedSetOps).
func (u *UnionBuilder) Parenthesized() *UnionBuilder {
	u.parenthesized = true
	return u
}

// ToSQL renders the query for the factory's dialect.
func (u *UnionBuilder) ToSQL() (string, []any, error) {
	return renderWith(u.db, u)
}

// ToRawSQL renders the set operation with bound values inlined as literals.
func (u *UnionBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(u.db, u)
}

func (u *UnionBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(u.db) {
		return
	}
	if u.limit == nil && u.offset == nil {
		u.writeCore(c)
	} else {
		c.writePaginated(u.limit, u.offset, u.writeCore)
	}
}

// writeSetOp renders a set operator with dialect handling: EXCEPT is rendered
// as MINUS on Oracle (FeatureExcept emulated); * ALL variants require
// FeatureSetOpAll.
func writeSetOp(c *ctx, op setOp) {
	switch op {
	case setOpUnion:
		c.write("UNION")
	case setOpUnionAll:
		c.write("UNION ALL")
	case setOpIntersect:
		c.write("INTERSECT")
	case setOpIntersectAll:
		if !c.d.Supports(FeatureSetOpAll) {
			c.unsupported(FeatureSetOpAll)
			return
		}
		c.write("INTERSECT ALL")
	case setOpExcept, setOpExceptAll:
		if op == setOpExceptAll && !c.d.Supports(FeatureSetOpAll) {
			c.unsupported(FeatureSetOpAll)
			return
		}
		switch c.d.Support(FeatureExcept) {
		case SupportNative:
			c.write("EXCEPT")
		case SupportEmulated:
			c.write("MINUS")
		default:
			c.unsupported(FeatureExcept)
			return
		}
		if op == setOpExceptAll {
			c.write(" ALL")
		}
	}
}

func (u *UnionBuilder) writeCore(c *ctx) {
	writeWith(c, u.with)
	for i, p := range u.parts {
		if i > 0 {
			c.writeByte(' ')
			writeSetOp(c, p.op)
			if c.err != nil {
				return
			}
			c.writeByte(' ')
		}
		if p.q == nil {
			c.fail(errNilUnionBranch)
			return
		}
		if u.parenthesized {
			if !c.d.Supports(FeatureParenthesizedSetOps) {
				c.unsupported(FeatureParenthesizedSetOps)
				return
			}
			c.writeByte('(')
			p.q.writeSQL(c)
			c.writeByte(')')
		} else {
			p.q.writeSQL(c)
		}
	}
	if len(u.orderBy) > 0 {
		c.write(" ORDER BY ")
		for i, o := range u.orderBy {
			if i > 0 {
				c.write(", ")
			}
			o.writeSQL(c)
		}
	}
}

// ValuesBuilder builds a standalone VALUES row constructor query.
type ValuesBuilder struct {
	db   *DB
	rows [][]Expr
}

// Values creates a VALUES statement from rows of values. Non-Expr values are
// bound as parameters; Expr values render as expressions. PostgreSQL and SQLite
// render VALUES (...), (...); MySQL is emulated as VALUES ROW(...), ROW(...);
// Oracle returns *UnsupportedError (FeatureValuesStatement).
func (db *DB) Values(rows ...[]any) *ValuesBuilder {
	v := &ValuesBuilder{db: db, rows: make([][]Expr, len(rows))}
	for i, row := range rows {
		v.rows[i] = make([]Expr, len(row))
		for j, x := range row {
			v.rows[i][j] = toValueExpr(x)
		}
	}
	return v
}

// ToSQL renders the statement for the factory's dialect.
func (v *ValuesBuilder) ToSQL() (string, []any, error) {
	return renderWith(v.db, v)
}

// ToRawSQL renders the VALUES statement with values inlined as literals.
func (v *ValuesBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(v.db, v)
}

func (v *ValuesBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(v.db) {
		return
	}
	if len(v.rows) == 0 {
		c.fail(errors.New("squill: VALUES requires at least one row"))
		return
	}
	support := c.d.Support(FeatureValuesStatement)
	if support == SupportNone {
		c.unsupported(FeatureValuesStatement)
		return
	}
	c.write("VALUES ")
	n := 0
	for _, row := range v.rows {
		n += len(row)
	}
	c.reserveArgs(n)
	for i, row := range v.rows {
		if i > 0 {
			c.write(", ")
		}
		if support == SupportEmulated {
			c.write("ROW(")
		} else {
			c.writeByte('(')
		}
		for j, e := range row {
			if j > 0 {
				c.write(", ")
			}
			e.writeSQL(c)
		}
		c.writeByte(')')
	}
}
