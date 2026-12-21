package squill

import "fmt"

// Expr is any renderable SQL node: condition, column, literal, subquery.
type Expr interface {
	writeSQL(c *ctx)
}

// ---------- tables & columns ----------

// Table is a table reference. Use T("users") or NewTable("users").
type Table struct {
	name  string
	alias string
}

// T creates a table reference.
func T(name string) *Table { return &Table{name: name} }

// NewTable is an alias for T.
func NewTable(name string) *Table { return T(name) }

// As returns a copy of the table reference using the given alias.
func (t *Table) As(alias string) *Table { return &Table{name: t.name, alias: alias} }

func (t *Table) Name() string  { return t.name }
func (t *Table) Alias() string { return t.alias }

func (t *Table) ref() string {
	if t.alias != "" {
		return t.alias
	}
	return t.name
}

func (t *Table) writeSQL(c *ctx) {
	c.ident(t.name)
	if t.alias != "" {
		if c.d.Supports(FeatureTableAliasAS) {
			c.write(" AS ")
		} else {
			c.writeByte(' ')
		}
		c.ident(t.alias)
	}
}

// Col is an untyped, optionally table-qualified column reference.
type Col struct {
	table *Table
	name  string
}

// Col returns an untyped column reference belonging to t.
func (t *Table) Col(name string) Col { return Col{table: t, name: name} }

func (c Col) writeSQL(ctx *ctx) {
	if !ctx.unqualified && c.table != nil && c.table.ref() != "" {
		ctx.ident(c.table.ref())
		ctx.writeByte('.')
	}
	ctx.ident(c.name)
}

// Field is a typed column reference. Predicate methods use T for values, so the
// Go compiler checks bound values against the column's type.
type Field[T any] struct {
	table *Table
	name  string
}

// NewField creates a typed column reference.
//
//	var Users = squill.T("users")
//	var UsersID = squill.NewField[int64](Users, "id")
func NewField[T any](t *Table, name string) Field[T] {
	return Field[T]{table: t, name: name}
}

func (f Field[T]) writeSQL(c *ctx) {
	if !c.unqualified && f.table != nil && f.table.ref() != "" {
		c.ident(f.table.ref())
		c.writeByte('.')
	}
	c.ident(f.name)
}

// Name returns the unqualified column name.
func (f Field[T]) Name() string { return f.name }

// ---------- low-level nodes ----------

// bindVal renders as a placeholder and appends the value to the args.
type bindVal struct{ v any }

func (b bindVal) writeSQL(c *ctx) { c.bind(b.v) }

// rawExpr is raw SQL. A single '?' in the SQL is replaced with the dialect
// placeholder and consumes the next arg; '??' renders a literal '?'.
type rawExpr struct {
	s    string
	args []any
}

// Raw embeds raw SQL. Use ? for placeholders, ?? for a literal question mark.
// It is the explicit escape hatch and can appear anywhere an Expr is accepted.
func Raw(sql string, args ...any) Expr { return rawExpr{s: sql, args: args} }

func (r rawExpr) writeSQL(c *ctx) {
	i := 0
	for j := 0; j < len(r.s); j++ {
		if r.s[j] != '?' {
			c.writeByte(r.s[j])
			continue
		}
		if j+1 < len(r.s) && r.s[j+1] == '?' {
			c.writeByte('?')
			j++
			continue
		}
		if i < len(r.args) {
			c.bind(r.args[i])
			i++
		} else {
			c.fail(fmt.Errorf("squill: Raw: placeholder #%d in %q has no argument (use ?? for a literal ?)", i+1, r.s))
		}
	}
	if len(r.args) > i {
		c.fail(fmt.Errorf("squill: Raw: %d arg(s) provided but only %d placeholder(s) used", len(r.args), i))
	}
}

type invalidExpr struct{ v any }

func (e invalidExpr) writeSQL(c *ctx) {
	c.fail(fmt.Errorf("squill: unsupported expression type %T", e.v))
}

// toExpr converts a user-supplied value into an Expr. Strings are raw SQL,
// nil stays nil (callers decide whether to skip it).
func toExpr(v any) Expr {
	switch x := v.(type) {
	case nil:
		return nil
	case Expr:
		return x
	case string:
		return rawExpr{s: x}
	default:
		return invalidExpr{v}
	}
}

// toValueExpr converts a value position: anything that is not already an Expr
// is bound as a parameter (so a plain string in VALUES is a string, not SQL).
func toValueExpr(v any) Expr {
	if e, ok := v.(Expr); ok {
		return e
	}
	return bindVal{v: v}
}

type aliasExpr struct {
	x     Expr
	alias string
}

func (a aliasExpr) writeSQL(c *ctx) {
	a.x.writeSQL(c)
	c.write(" AS ")
	c.ident(a.alias)
}

// As aliases a select projection: As(f, "total") renders f AS "total".
func As(x any, alias string) Expr {
	e := toExpr(x)
	if e == nil {
		e = invalidExpr{x}
	}
	return aliasExpr{x: e, alias: alias}
}

type subqueryExpr struct {
	q     Expr
	alias string
}

func (s subqueryExpr) writeSQL(c *ctx) {
	c.writeByte('(')
	s.q.writeSQL(c)
	c.writeByte(')')
	if s.alias != "" {
		if c.d.Supports(FeatureTableAliasAS) {
			c.write(" AS ")
		} else {
			c.writeByte(' ')
		}
		c.ident(s.alias)
	}
}

// Subquery wraps a query for use in FROM / JOIN: (q) AS "alias".
func Subquery(q any, alias string) Expr {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	return subqueryExpr{q: e, alias: alias}
}

// ---------- predicates ----------

type binaryExpr struct {
	lhs Expr
	op  string
	rhs Expr
}

func (b binaryExpr) writeSQL(c *ctx) {
	b.lhs.writeSQL(c)
	c.write(b.op)
	b.rhs.writeSQL(c)
}

type postfixExpr struct {
	x      Expr
	suffix string
}

func (p postfixExpr) writeSQL(c *ctx) {
	p.x.writeSQL(c)
	c.write(p.suffix)
}

// Eq renders column = v.
func (f Field[T]) Eq(v T) Expr { return binaryExpr{f, " = ", bindVal{any(v)}} }

// Ne renders column <> v.
func (f Field[T]) Ne(v T) Expr { return binaryExpr{f, " <> ", bindVal{any(v)}} }

// Gt renders column > v.
func (f Field[T]) Gt(v T) Expr { return binaryExpr{f, " > ", bindVal{any(v)}} }

// Gte renders column >= v.
func (f Field[T]) Gte(v T) Expr { return binaryExpr{f, " >= ", bindVal{any(v)}} }

// Lt renders column < v.
func (f Field[T]) Lt(v T) Expr { return binaryExpr{f, " < ", bindVal{any(v)}} }

// Lte renders column <= v.
func (f Field[T]) Lte(v T) Expr { return binaryExpr{f, " <= ", bindVal{any(v)}} }

// EqField renders column = other column (joins, correlated subqueries).
func (f Field[T]) EqField(o Field[T]) Expr { return binaryExpr{f, " = ", o} }

// NeField renders column <> other column.
func (f Field[T]) NeField(o Field[T]) Expr { return binaryExpr{f, " <> ", o} }

// EqExpr renders column = arbitrary expression.
func (f Field[T]) EqExpr(o Expr) Expr { return binaryExpr{f, " = ", o} }

// Like renders column LIKE pattern.
func (f Field[T]) Like(pattern string) Expr { return binaryExpr{f, " LIKE ", bindVal{pattern}} }

// ILike renders column ILIKE pattern, or LOWER(column) LIKE LOWER(pattern) on
// dialects without ILIKE.
func (f Field[T]) ILike(pattern string) Expr { return ilikeExpr{lhs: f, rhs: bindVal{pattern}} }

// IsNull renders column IS NULL.
func (f Field[T]) IsNull() Expr { return postfixExpr{f, " IS NULL"} }

// IsNotNull renders column IS NOT NULL.
func (f Field[T]) IsNotNull() Expr { return postfixExpr{f, " IS NOT NULL"} }

type ilikeExpr struct{ lhs, rhs Expr }

func (e ilikeExpr) writeSQL(c *ctx) {
	if c.d.Supports(FeatureILike) {
		e.lhs.writeSQL(c)
		c.write(" ILIKE ")
		e.rhs.writeSQL(c)
		return
	}
	c.write("LOWER(")
	e.lhs.writeSQL(c)
	c.write(") LIKE LOWER(")
	e.rhs.writeSQL(c)
	c.writeByte(')')
}

type inExpr struct {
	lhs  Expr
	vals []any
	not  bool
}

func (in inExpr) writeSQL(c *ctx) {
	in.lhs.writeSQL(c)
	if in.not {
		c.write(" NOT IN (")
	} else {
		c.write(" IN (")
	}
	for i, v := range in.vals {
		if i > 0 {
			c.write(", ")
		}
		c.bind(v)
	}
	c.writeByte(')')
}

// In renders column IN (v1, v2, ...). With no values it renders 1 = 0 (always
// false) instead of invalid SQL.
func (f Field[T]) In(vals ...T) Expr {
	if len(vals) == 0 {
		return rawExpr{s: "1 = 0"}
	}
	vs := make([]any, len(vals))
	for i, v := range vals {
		vs[i] = v
	}
	return inExpr{lhs: f, vals: vs}
}

// NotIn renders column NOT IN (v1, v2, ...). With no values it renders 1 = 1
// (always true, the logical complement of an empty IN).
func (f Field[T]) NotIn(vals ...T) Expr {
	if len(vals) == 0 {
		return rawExpr{s: "1 = 1"}
	}
	vs := make([]any, len(vals))
	for i, v := range vals {
		vs[i] = v
	}
	return inExpr{lhs: f, vals: vs, not: true}
}

type inQueryExpr struct {
	lhs Expr
	q   Expr
	not bool
}

func (e inQueryExpr) writeSQL(c *ctx) {
	e.lhs.writeSQL(c)
	if e.not {
		c.write(" NOT IN (")
	} else {
		c.write(" IN (")
	}
	e.q.writeSQL(c)
	c.writeByte(')')
}

// InQuery renders column IN (subquery).
func (f Field[T]) InQuery(q Expr) Expr { return inQueryExpr{lhs: f, q: q} }

// NotInQuery renders column NOT IN (subquery).
func (f Field[T]) NotInQuery(q Expr) Expr { return inQueryExpr{lhs: f, q: q, not: true} }

type existsExpr struct {
	q   Expr
	not bool
}

func (e existsExpr) writeSQL(c *ctx) {
	if e.not {
		c.write("NOT ")
	}
	c.write("EXISTS (")
	e.q.writeSQL(c)
	c.writeByte(')')
}

// Exists renders EXISTS (subquery).
func Exists(q Expr) Expr { return existsExpr{q: q} }

// NotExists renders NOT EXISTS (subquery).
func NotExists(q Expr) Expr { return existsExpr{q: q, not: true} }

// ---------- boolean combinators ----------

type condList struct {
	op    string // " AND " or " OR "
	items []Expr
}

func (cl condList) writeSQL(c *ctx) {
	for i, it := range cl.items {
		if i > 0 {
			c.write(cl.op)
		}
		if _, nested := it.(condList); nested {
			c.writeByte('(')
			it.writeSQL(c)
			c.writeByte(')')
			continue
		}
		it.writeSQL(c)
	}
}

// And joins conditions with AND. nil conditions are dropped, so optional
// filters can be passed directly. With no remaining conditions it returns nil.
func And(conds ...any) Expr { return flattenConds(" AND ", conds) }

// Or joins conditions with OR. nil conditions are dropped. With no remaining
// conditions it returns nil.
func Or(conds ...any) Expr { return flattenConds(" OR ", conds) }

func flattenConds(op string, conds []any) Expr {
	var items []Expr
	for _, cond := range conds {
		if cond == nil {
			continue
		}
		e := toExpr(cond)
		if e == nil {
			continue
		}
		items = append(items, e)
	}
	switch len(items) {
	case 0:
		return nil
	case 1:
		return items[0]
	default:
		return condList{op: op, items: items}
	}
}

// appendConds appends non-nil conditions converted to Expr.
func appendConds(dst []Expr, conds ...any) []Expr {
	for _, cond := range conds {
		if cond == nil {
			continue
		}
		e := toExpr(cond)
		if e == nil {
			continue
		}
		dst = append(dst, e)
	}
	return dst
}

type notExpr struct{ x Expr }

func (n notExpr) writeSQL(c *ctx) {
	c.write("NOT (")
	n.x.writeSQL(c)
	c.writeByte(')')
}

// Not negates a condition. nil stays nil.
func Not(cond any) Expr {
	if cond == nil {
		return nil
	}
	e := toExpr(cond)
	if e == nil {
		return nil
	}
	return notExpr{x: e}
}

// ---------- ordering ----------

type nullsPos int

const (
	nullsDefault nullsPos = iota
	nullsFirst
	nullsLast
)

// OrderTerm is an ORDER BY item with direction and optional NULLS placement.
type OrderTerm struct {
	expr  Expr
	desc  bool
	nulls nullsPos
}

// Asc orders by e ascending.
func Asc(e any) *OrderTerm {
	x := toExpr(e)
	if x == nil {
		x = invalidExpr{e}
	}
	return &OrderTerm{expr: x}
}

// Desc orders by e descending.
func Desc(e any) *OrderTerm {
	x := toExpr(e)
	if x == nil {
		x = invalidExpr{e}
	}
	return &OrderTerm{expr: x, desc: true}
}

// NullsFirst places NULLs first.
func (o *OrderTerm) NullsFirst() *OrderTerm { o.nulls = nullsFirst; return o }

// NullsLast places NULLs last.
func (o *OrderTerm) NullsLast() *OrderTerm { o.nulls = nullsLast; return o }

func (o *OrderTerm) writeSQL(c *ctx) {
	if o.nulls != nullsDefault && !c.d.Supports(FeatureNullsOrdering) {
		// Emulate NULLS placement with a leading boolean sort key.
		c.writeByte('(')
		o.expr.writeSQL(c)
		c.writeByte(')')
		if o.nulls == nullsLast {
			c.write(" IS NULL, ")
		} else {
			c.write(" IS NOT NULL, ")
		}
		o.expr.writeSQL(c)
		writeDir(c, o.desc)
		return
	}
	o.expr.writeSQL(c)
	writeDir(c, o.desc)
	switch o.nulls {
	case nullsFirst:
		c.write(" NULLS FIRST")
	case nullsLast:
		c.write(" NULLS LAST")
	}
}

func writeDir(c *ctx, desc bool) {
	if desc {
		c.write(" DESC")
	} else {
		c.write(" ASC")
	}
}
