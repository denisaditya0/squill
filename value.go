package squill

import "errors"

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
	return NewValue[T](rawExpr{s: sql, args: args})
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
