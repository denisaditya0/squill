package squill

import "errors"

var errNilUnionBranch = errors.New("squill: union branch is nil")

type unionPart struct {
	op string // "UNION" or "UNION ALL"; empty for the first branch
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

func newUnion(db *DB, first any, rest []any, op string) *UnionBuilder {
	u := &UnionBuilder{db: db, parts: []unionPart{{q: exprOrInvalid(first)}}}
	for _, r := range rest {
		u.parts = append(u.parts, unionPart{op: op, q: exprOrInvalid(r)})
	}
	return u
}

// Union combines queries with UNION.
func (db *DB) Union(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, "UNION")
}

// UnionAll combines queries with UNION ALL.
func (db *DB) UnionAll(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, "UNION ALL")
}

// Intersect combines queries with INTERSECT (MySQL 8.0.31+, SQLite 3.39+).
func (db *DB) Intersect(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, "INTERSECT")
}

// Except combines queries with EXCEPT (MySQL 8.0.31+, SQLite 3.39+).
func (db *DB) Except(first any, rest ...any) *UnionBuilder {
	return newUnion(db, first, rest, "EXCEPT")
}

// Union appends another query with UNION.
func (u *UnionBuilder) Union(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: "UNION", q: exprOrInvalid(q)})
	return u
}

// UnionAll appends another query with UNION ALL.
func (u *UnionBuilder) UnionAll(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: "UNION ALL", q: exprOrInvalid(q)})
	return u
}

// Intersect appends another query with INTERSECT.
func (u *UnionBuilder) Intersect(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: "INTERSECT", q: exprOrInvalid(q)})
	return u
}

// Except appends another query with EXCEPT.
func (u *UnionBuilder) Except(q any) *UnionBuilder {
	u.parts = append(u.parts, unionPart{op: "EXCEPT", q: exprOrInvalid(q)})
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

// Offset sets OFFSET for the combined result.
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
	return render(u.db.d, u)
}

func (u *UnionBuilder) writeSQL(c *ctx) {
	if u.limit == nil && u.offset == nil {
		u.writeCore(c)
	} else {
		c.writePaginated(u.limit, u.offset, u.writeCore)
	}
}

func (u *UnionBuilder) writeCore(c *ctx) {
	writeWith(c, u.with)
	for i, p := range u.parts {
		if i > 0 {
			c.writeByte(' ')
			c.write(p.op)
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
	return render(v.db.d, v)
}

func (v *ValuesBuilder) writeSQL(c *ctx) {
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
