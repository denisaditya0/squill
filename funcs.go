package squill

import (
	"fmt"
	"regexp"
)

// sqlNameRe matches an optionally dotted SQL identifier (function name or
// niladic keyword): now, lower, pg_catalog.now, CURRENT_TIMESTAMP, ...
var sqlNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

// castTypeRe matches a SQL type name made of identifier words, optional
// numeric precision/scale, and optional trailing qualifiers:
// numeric(10,2), varchar(50), double precision, timestamp(6) with time zone.
var castTypeRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\s+[A-Za-z_][A-Za-z0-9_]*)*(?:\(\s*\d+(?:\s*,\s*\d+)?\s*\))?(?:\s+[A-Za-z_][A-Za-z0-9_]*)*$`)

// ---------- generic function / keyword / cast ----------

type funcExpr struct {
	name string
	args []Expr
}

func (e funcExpr) writeSQL(c *ctx) {
	if !sqlNameRe.MatchString(e.name) {
		c.fail(fmt.Errorf("squill: Func: invalid function name %q", e.name))
		return
	}
	c.write(e.name)
	c.writeByte('(')
	for i, a := range e.args {
		if i > 0 {
			c.write(", ")
		}
		a.writeSQL(c)
	}
	c.writeByte(')')
}

// Func builds a typed function call expression:
//
//	Func[int64]("length", usersName)     // LENGTH("users"."name")
//	Func[time.Time]("pg_catalog.now")    // pg_catalog.now()
//
// The name must be an identifier or dotted path (validated at render time).
// Arguments that are Expr are rendered as expressions; any other value is bound
// as a parameter (strings here are values, not SQL; use Raw for SQL text).
func Func[T any](name string, args ...any) Value[T] {
	xs := make([]Expr, len(args))
	for i, a := range args {
		xs[i] = toValueExpr(a)
	}
	return NewValue[T](funcExpr{name: name, args: xs})
}

type keywordExpr struct{ kw string }

func (e keywordExpr) writeSQL(c *ctx) {
	if !sqlNameRe.MatchString(e.kw) {
		c.fail(fmt.Errorf("squill: Keyword: invalid keyword %q", e.kw))
		return
	}
	c.write(e.kw)
}

// Keyword renders a bare SQL keyword or niladic value without parentheses,
// such as CURRENT_TIMESTAMP or SYSTIMESTAMP.
func Keyword[T any](kw string) Value[T] {
	return NewValue[T](keywordExpr{kw: kw})
}

type castExpr struct {
	x   Expr
	typ string
}

func (e castExpr) writeSQL(c *ctx) {
	if !castTypeRe.MatchString(e.typ) {
		c.fail(fmt.Errorf("squill: Cast: invalid SQL type %q", e.typ))
		return
	}
	c.write("CAST(")
	e.x.writeSQL(c)
	c.write(" AS ")
	c.write(e.typ)
	c.writeByte(')')
}

// Cast wraps an expression in CAST(expr AS type) and gives it a typed Go value.
// The SQL type text must be a code-level constant matching a type name (letters,
// spaces, optional numeric precision/scale) — never user input.
//
//	Cast[float64](ordersTotal, "numeric(10,2)")
func Cast[T any](x any, sqlType string) Value[T] {
	e := toExpr(x)
	if e == nil {
		e = invalidExpr{x}
	}
	return NewValue[T](castExpr{x: e, typ: sqlType})
}

// ---------- curated scalar wrappers (portable names) ----------

// Lower renders LOWER(v).
func Lower[S ~string](v Value[S]) Value[string] { return Func[string]("LOWER", v) }

// Upper renders UPPER(v).
func Upper[S ~string](v Value[S]) Value[string] { return Func[string]("UPPER", v) }

// Length renders LENGTH(v).
func Length[S ~string](v Value[S]) Value[int64] { return Func[int64]("LENGTH", v) }

// Substr renders SUBSTR(v, start, length) with bound numeric arguments.
func Substr[S ~string](v Value[S], start, length int64) Value[string] {
	return Func[string]("SUBSTR", v, start, length)
}

// Coalesce renders COALESCE(first, rest...). rest items may be Values, Exprs or
// plain values (bound as parameters).
func Coalesce[T any](first Value[T], rest ...any) Value[T] {
	args := make([]any, 0, 1+len(rest))
	args = append(args, first)
	args = append(args, rest...)
	return Func[T]("COALESCE", args...)
}

// NullIf renders NULLIF(a, b); b may be an Expr or a bound value.
func NullIf[T any](a Value[T], b any) Value[T] { return Func[T]("NULLIF", a, b) }

// Round renders ROUND(v) or ROUND(v, digits).
func Round[T Number](v Value[T], digits ...int64) Value[T] {
	args := make([]any, 0, 1+len(digits))
	args = append(args, v)
	for _, d := range digits {
		args = append(args, d)
	}
	return Func[T]("ROUND", args...)
}

// Abs renders ABS(v).
func Abs[T Number](v Value[T]) Value[T] { return Func[T]("ABS", v) }

// ---------- aggregates ----------

type aggExpr struct {
	name     string
	arg      Expr
	star     bool
	distinct bool
}

func (e aggExpr) writeSQL(c *ctx) {
	c.write(e.name)
	c.writeByte('(')
	if e.star {
		c.writeByte('*')
	} else {
		if e.arg == nil {
			c.fail(fmt.Errorf("squill: %s: nil argument", e.name))
			return
		}
		if e.distinct {
			c.write("DISTINCT ")
		}
		e.arg.writeSQL(c)
	}
	c.writeByte(')')
}

// Count renders COUNT(expr). Strings are raw SQL expressions, as in Select.
func Count(e any) Value[int64] {
	x := toExpr(e)
	if x == nil {
		x = invalidExpr{e}
	}
	return NewValue[int64](aggExpr{name: "COUNT", arg: x})
}

// CountStar renders COUNT(*).
func CountStar() Value[int64] {
	return NewValue[int64](aggExpr{name: "COUNT", star: true})
}

// CountDistinct renders COUNT(DISTINCT expr).
func CountDistinct(e any) Value[int64] {
	x := toExpr(e)
	if x == nil {
		x = invalidExpr{e}
	}
	return NewValue[int64](aggExpr{name: "COUNT", arg: x, distinct: true})
}

// Sum renders SUM(v).
func Sum[T Number](v Value[T]) Value[T] {
	return NewValue[T](aggExpr{name: "SUM", arg: v})
}

// Avg renders AVG(v). Note SQL AVG usually returns a decimal/floating result;
// pass a Cast[float64](...) value when you need fractional results.
func Avg[T Number](v Value[T]) Value[T] {
	return NewValue[T](aggExpr{name: "AVG", arg: v})
}

// Min renders MIN(v).
func Min[T any](v Value[T]) Value[T] {
	return NewValue[T](aggExpr{name: "MIN", arg: v})
}

// Max renders MAX(v).
func Max[T any](v Value[T]) Value[T] {
	return NewValue[T](aggExpr{name: "MAX", arg: v})
}
