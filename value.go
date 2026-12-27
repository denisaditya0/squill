package squill

import (
	"errors"
	"strings"
)

// Value[T] is a typed SQL value expression: a column (Field[T] is an alias),
// function result, aggregate, CASE, cast, or bound literal. All predicate and
// ordering methods live here, so they work uniformly on any expression of type T:
//
//	CountStar().Gt(int64(5))            // HAVING COUNT(*) > ?
//	Coalesce(UsersName, "anon").Eq("x") // WHERE COALESCE(name, ?) = ?
type Value[T any] struct {
	node Expr
}

// NewValue wraps an AST node as a typed value expression.
func NewValue[T any](e Expr) Value[T] { return Value[T]{node: e} }

func (v Value[T]) writeSQL(c *ctx) {
	if v.node == nil {
		c.fail(errors.New("squill: nil Value expression"))
		return
	}
	v.node.writeSQL(c)
}

// Name returns the column name for field values and "" for other expressions.
func (v Value[T]) Name() string {
	if col, ok := v.node.(columnNode); ok {
		return col.name
	}
	return ""
}

// exprNode exposes the wrapped AST node to internal helpers without knowing T
// (typed values cannot be type-asserted generically). It is not part of the
// public API contract.
func (v Value[T]) exprNode() Expr { return v.node }

// Val binds a Go value as a parameter expression. It is a placeholder value,
// not an inline SQL literal, usable anywhere a Value[T] is accepted:
//
//	Add(ordersTotal, Val(int64(5)))          // ("orders"."total" + $1)
//	Select(Val("label"))                     // SELECT $1
//	ordersID.EqField(Val(int64(0)))          // "orders"."id" = $1
func Val[T any](v T) Value[T] {
	return NewValue[T](bindVal{v: any(v)})
}

// RawValue wraps raw SQL as a typed value so escape-hatch SQL can be compared
// and composed like any other value. Same rules as Raw: ? placeholders are
// rewritten per dialect, ?? is a literal ?, and args are bound.
func RawValue[T any](sql string, args ...any) Value[T] {
	return NewValue[T](rawExpr{s: sql, args: args, unchecked: true, label: "RawValue"})
}

// ---------- comparison predicates ----------

// Eq renders value = v.
func (v Value[T]) Eq(x T) Expr { return binaryExpr{v, " = ", bindVal{any(x)}} }

// Ne renders value <> v.
func (v Value[T]) Ne(x T) Expr { return binaryExpr{v, " <> ", bindVal{any(x)}} }

// Gt renders value > v.
func (v Value[T]) Gt(x T) Expr { return binaryExpr{v, " > ", bindVal{any(x)}} }

// Gte renders value >= v.
func (v Value[T]) Gte(x T) Expr { return binaryExpr{v, " >= ", bindVal{any(x)}} }

// Lt renders value < v.
func (v Value[T]) Lt(x T) Expr { return binaryExpr{v, " < ", bindVal{any(x)}} }

// Lte renders value <= v.
func (v Value[T]) Lte(x T) Expr { return binaryExpr{v, " <= ", bindVal{any(x)}} }

// EqField renders value = other typed expression (columns, functions, values).
func (v Value[T]) EqField(o Value[T]) Expr { return binaryExpr{v, " = ", o} }

// NeField renders value <> other typed expression.
func (v Value[T]) NeField(o Value[T]) Expr { return binaryExpr{v, " <> ", o} }

// EqExpr renders value = arbitrary expression.
func (v Value[T]) EqExpr(o Expr) Expr { return binaryExpr{v, " = ", o} }

// NeExpr renders value <> arbitrary expression.
func (v Value[T]) NeExpr(o Expr) Expr { return binaryExpr{v, " <> ", o} }

// GtExpr renders value > arbitrary expression, e.g. updatedAt.GtExpr(other.CreatedAt).
func (v Value[T]) GtExpr(o Expr) Expr { return binaryExpr{v, " > ", o} }

// GteExpr renders value >= arbitrary expression.
func (v Value[T]) GteExpr(o Expr) Expr { return binaryExpr{v, " >= ", o} }

// LtExpr renders value < arbitrary expression, e.g. updatedAt.LtExpr(pg.Now()).
func (v Value[T]) LtExpr(o Expr) Expr { return binaryExpr{v, " < ", o} }

// LteExpr renders value <= arbitrary expression.
func (v Value[T]) LteExpr(o Expr) Expr { return binaryExpr{v, " <= ", o} }

// IsNull renders value IS NULL.
func (v Value[T]) IsNull() Expr { return postfixExpr{v, " IS NULL"} }

// IsNotNull renders value IS NOT NULL.
func (v Value[T]) IsNotNull() Expr { return postfixExpr{v, " IS NOT NULL"} }

// Between renders value BETWEEN low AND high (low and high are bound).
func (v Value[T]) Between(low, high T) Expr {
	return betweenExpr{x: v, lo: bindVal{any(low)}, hi: bindVal{any(high)}}
}

// NotBetween renders value NOT BETWEEN low AND high (bounds are bound).
func (v Value[T]) NotBetween(low, high T) Expr {
	return betweenExpr{x: v, lo: bindVal{any(low)}, hi: bindVal{any(high)}, not: true}
}

type betweenExpr struct {
	x      Expr
	lo, hi Expr
	not    bool
}

func (b betweenExpr) writeSQL(c *ctx) {
	if bv, ok := b.lo.(bindVal); ok && !validateCheckedValue(c, b.x, bv.v) {
		return
	}
	if bv, ok := b.hi.(bindVal); ok && !validateCheckedValue(c, b.x, bv.v) {
		return
	}
	b.x.writeSQL(c)
	if b.not {
		c.write(" NOT BETWEEN ")
	} else {
		c.write(" BETWEEN ")
	}
	b.lo.writeSQL(c)
	c.write(" AND ")
	b.hi.writeSQL(c)
}

// ---------- pattern predicates ----------

// Like renders value LIKE pattern.
func (v Value[T]) Like(pattern string) Expr { return binaryExpr{v, " LIKE ", bindVal{pattern}} }

// NotLike renders value NOT LIKE pattern.
func (v Value[T]) NotLike(pattern string) Expr {
	return binaryExpr{v, " NOT LIKE ", bindVal{pattern}}
}

// ILike renders value ILIKE pattern, or LOWER(value) LIKE LOWER(pattern) on
// dialects without ILIKE.
func (v Value[T]) ILike(pattern string) Expr {
	return ilikeExpr{lhs: v, rhs: bindVal{pattern}}
}

// NotILike renders value NOT ILIKE pattern, or LOWER(value) NOT LIKE
// LOWER(pattern) on dialects without ILIKE.
func (v Value[T]) NotILike(pattern string) Expr {
	return ilikeExpr{lhs: v, rhs: bindVal{pattern}, not: true}
}

// EscapeLike escapes the LIKE metacharacters %, _ and the escape character
// itself (\) so user input matches literally with LikeEscape / ILikeEscape:
//
//	usersName.LikeEscape("%" + squill.EscapeLike(input) + "%")
func EscapeLike(s string) string {
	if !strings.ContainsAny(s, `\%_`) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '%', '_':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// LikeEscape renders value LIKE pattern ESCAPE '\'. Escape user input with
// EscapeLike before adding wildcards. Pattern is bound; the ESCAPE character
// is a dialect-escaped literal.
func (v Value[T]) LikeEscape(pattern string) Expr {
	return likeExpr{lhs: v, rhs: bindVal{pattern}, op: " LIKE ", escape: true}
}

// NotLikeEscape renders value NOT LIKE pattern ESCAPE '\'.
func (v Value[T]) NotLikeEscape(pattern string) Expr {
	return likeExpr{lhs: v, rhs: bindVal{pattern}, op: " NOT LIKE ", escape: true}
}

// ILikeEscape renders value ILIKE pattern ESCAPE '\', or the LOWER() emulation
// with the same ESCAPE clause on dialects without ILIKE.
func (v Value[T]) ILikeEscape(pattern string) Expr {
	return ilikeExpr{lhs: v, rhs: bindVal{pattern}, escape: true}
}

// NotILikeEscape renders value NOT ILIKE pattern ESCAPE '\'.
func (v Value[T]) NotILikeEscape(pattern string) Expr {
	return ilikeExpr{lhs: v, rhs: bindVal{pattern}, not: true, escape: true}
}

// ---------- membership predicates ----------

// In renders value IN (v1, v2, ...). With no values it renders 1 = 0 (always
// false) instead of invalid SQL.
func (v Value[T]) In(vals ...T) Expr {
	if len(vals) == 0 {
		return rawExpr{s: "1 = 0"}
	}
	vs := make([]any, len(vals))
	for i, x := range vals {
		vs[i] = x
	}
	return inExpr{lhs: v, vals: vs}
}

// InChunked renders value IN (v1, v2, ...) split to the dialect's IN-list
// budget: on Oracle (1,000 expressions per list) 2,500 values render as
// `("id" IN (:1, ...) OR "id" IN (...) OR "id" IN (...))`, on a dialect with no
// list budget it renders exactly like In. Every value is still bound and
// counted once, so the statement's bind budget applies as usual.
//
// Use it for a request-sized set; for a table-sized set, iterate in the caller
// instead. InChunked refuses to emit more than eight lists (a single Oracle
// statement is capped at 64 KB of SQL text) and fails closed instead.
func (v Value[T]) InChunked(vals ...T) Expr {
	if len(vals) == 0 {
		return rawExpr{s: "1 = 0"}
	}
	vs := make([]any, len(vals))
	for i, x := range vals {
		vs[i] = x
	}
	return inChunkedExpr{lhs: v, vals: vs}
}

// NotIn renders value NOT IN (v1, v2, ...). With no values it renders 1 = 1
// (always true, the logical complement of an empty IN).
func (v Value[T]) NotIn(vals ...T) Expr {
	if len(vals) == 0 {
		return rawExpr{s: "1 = 1"}
	}
	vs := make([]any, len(vals))
	for i, x := range vals {
		vs[i] = x
	}
	return inExpr{lhs: v, vals: vs, not: true}
}

// InQuery renders value IN (subquery).
func (v Value[T]) InQuery(q Expr) Expr { return inQueryExpr{lhs: v, q: q} }

// NotInQuery renders value NOT IN (subquery).
func (v Value[T]) NotInQuery(q Expr) Expr { return inQueryExpr{lhs: v, q: q, not: true} }

// ---------- null-safe comparisons and boolean tests ----------

// IsDistinctFrom renders a NULL-safe inequality: value IS DISTINCT FROM x.
// Native on PostgreSQL and SQLite; MySQL renders the null-safe equality
// operator (<=>) when available, and Oracle emulates with explicit NULL checks
// (the explicit emulation renders x several times, so bound arguments repeat).
func (v Value[T]) IsDistinctFrom(x T) Expr {
	return distinctExpr{lhs: v, rhs: bindVal{any(x)}}
}

// IsNotDistinctFrom renders a NULL-safe equality: value IS NOT DISTINCT FROM x.
// Native on PostgreSQL and SQLite; emulated on MySQL and Oracle.
func (v Value[T]) IsNotDistinctFrom(x T) Expr {
	return distinctExpr{lhs: v, rhs: bindVal{any(x)}, not: true}
}

// IsDistinctFromField is IsDistinctFrom against another typed expression
// (column-to-column comparison without bound values).
func (v Value[T]) IsDistinctFromField(o Value[T]) Expr {
	return distinctExpr{lhs: v, rhs: o}
}

// IsNotDistinctFromField is IsNotDistinctFrom against another typed expression.
func (v Value[T]) IsNotDistinctFromField(o Value[T]) Expr {
	return distinctExpr{lhs: v, rhs: o, not: true}
}

type distinctExpr struct {
	lhs, rhs Expr
	not      bool
}

func (d distinctExpr) writeSQL(c *ctx) {
	if c.d.Support(FeatureIsDistinctFrom) == SupportNone {
		c.unsupported(FeatureIsDistinctFrom)
		return
	}
	if bv, ok := d.rhs.(bindVal); ok && !validateCheckedValue(c, d.lhs, bv.v) {
		return
	}
	if c.d.Supports(FeatureIsDistinctFrom) {
		d.lhs.writeSQL(c)
		if d.not {
			c.write(" IS NOT DISTINCT FROM ")
		} else {
			c.write(" IS DISTINCT FROM ")
		}
		d.rhs.writeSQL(c)
		return
	}
	if nse, ok := c.d.(nullSafeEqualer); ok && nse.nullSafeEqual() {
		// MySQL: <=> is null-safe equality; IS DISTINCT FROM is NOT (a <=> b).
		// Avoids duplicating operands/binds and is more index-friendly.
		if d.not {
			d.lhs.writeSQL(c)
			c.write(" <=> ")
			d.rhs.writeSQL(c)
			return
		}
		c.write("NOT (")
		d.lhs.writeSQL(c)
		c.write(" <=> ")
		d.rhs.writeSQL(c)
		c.writeByte(')')
		return
	}
	if d.not {
		// (lhs = rhs OR (lhs IS NULL AND rhs IS NULL))
		c.writeByte('(')
		d.lhs.writeSQL(c)
		c.write(" = ")
		d.rhs.writeSQL(c)
		c.write(" OR (")
		d.lhs.writeSQL(c)
		c.write(" IS NULL AND ")
		d.rhs.writeSQL(c)
		c.write(" IS NULL))")
		return
	}
	// (lhs <> rhs OR (lhs IS NULL AND rhs IS NOT NULL) OR (lhs IS NOT NULL AND rhs IS NULL))
	c.writeByte('(')
	d.lhs.writeSQL(c)
	c.write(" <> ")
	d.rhs.writeSQL(c)
	c.write(" OR (")
	d.lhs.writeSQL(c)
	c.write(" IS NULL AND ")
	d.rhs.writeSQL(c)
	c.write(" IS NOT NULL) OR (")
	d.lhs.writeSQL(c)
	c.write(" IS NOT NULL AND ")
	d.rhs.writeSQL(c)
	c.write(" IS NULL))")
}

type boolTestExpr struct {
	x        Expr
	wantTrue bool
}

// IsTrue renders v IS TRUE. Native on PostgreSQL, MySQL and SQLite; on Oracle
// it is emulated as v = 1 (NULL yields unknown rather than false in projections;
// identical behaviour in WHERE/HAVING).
func IsTrue(v Value[bool]) Expr { return boolTestExpr{x: v, wantTrue: true} }

// IsFalse renders v IS FALSE. Native on PostgreSQL, MySQL and SQLite; on Oracle
// it is emulated as v = 0.
func IsFalse(v Value[bool]) Expr { return boolTestExpr{x: v, wantTrue: false} }

// IsUnknown renders v IS UNKNOWN: true when the boolean expression is NULL
// (SQL three-valued logic). Native on PostgreSQL and MySQL; emulated as
// v IS NULL on SQLite and Oracle (where a boolean value is 1/0/NULL).
func IsUnknown(v Value[bool]) Expr { return unknownTestExpr{x: v} }

// IsNotUnknown renders v IS NOT UNKNOWN; defined on dialects without native
// IS UNKNOWN as v IS NOT NULL.
func IsNotUnknown(v Value[bool]) Expr { return unknownTestExpr{x: v, not: true} }

type unknownTestExpr struct {
	x   Expr
	not bool
}

func (e unknownTestExpr) writeSQL(c *ctx) {
	if c.d.Support(FeatureIsUnknown) == SupportNone {
		c.unsupported(FeatureIsUnknown)
		return
	}
	e.x.writeSQL(c)
	if c.d.Supports(FeatureIsUnknown) {
		if e.not {
			c.write(" IS NOT UNKNOWN")
		} else {
			c.write(" IS UNKNOWN")
		}
		return
	}
	if e.not {
		c.write(" IS NOT NULL")
	} else {
		c.write(" IS NULL")
	}
}

func (e boolTestExpr) writeSQL(c *ctx) {
	if c.d.Support(FeatureIsTrue) == SupportNone {
		c.unsupported(FeatureIsTrue)
		return
	}
	e.x.writeSQL(c)
	if c.d.Supports(FeatureIsTrue) {
		if e.wantTrue {
			c.write(" IS TRUE")
		} else {
			c.write(" IS FALSE")
		}
		return
	}
	if e.wantTrue {
		c.write(" = 1")
	} else {
		c.write(" = 0")
	}
}

// ---------- arithmetic ----------

// Number is the value constraint accepted by arithmetic helpers.
type Number interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~float32 | ~float64
}

type arithExpr struct {
	op       string
	lhs, rhs Expr
}

func (a arithExpr) writeSQL(c *ctx) {
	c.writeByte('(')
	a.lhs.writeSQL(c)
	c.writeByte(' ')
	c.write(a.op)
	c.writeByte(' ')
	a.rhs.writeSQL(c)
	c.writeByte(')')
}

func arith[T Number](op string, a, b Value[T]) Value[T] {
	return NewValue[T](arithExpr{op: op, lhs: a, rhs: b})
}

// Add renders (a + b). Both operands must have the same numeric Go type.
func Add[T Number](a, b Value[T]) Value[T] { return arith("+", a, b) }

// Sub renders (a - b).
func Sub[T Number](a, b Value[T]) Value[T] { return arith("-", a, b) }

// Mul renders (a * b).
func Mul[T Number](a, b Value[T]) Value[T] { return arith("*", a, b) }

// Div renders (a / b).
func Div[T Number](a, b Value[T]) Value[T] { return arith("/", a, b) }

// Mod renders (a % b). MySQL and PostgreSQL also accept MOD(); % is standard
// across the built-in dialects.
func Mod[T Number](a, b Value[T]) Value[T] { return arith("%", a, b) }
