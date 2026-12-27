package squill

import (
	"errors"
	"fmt"
	"regexp"
)

// sqlNameRe matches an optionally dotted SQL identifier (function name or
// niladic keyword): now, lower, pg_catalog.now, CURRENT_TIMESTAMP, ...
var sqlNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

// castTypeRe matches a SQL type name made of identifier words, an optional
// schema/domain qualifier, optional numeric precision/scale, optional trailing
// qualifiers, and optional array suffixes: jsonb, varchar(50),
// double precision, timestamp(6) with time zone, public.mood, text[],
// numeric(10,2)[]. It is an allowlist of safe characters for type positions.
var castTypeRe = regexp.MustCompile(`^(?:[A-Za-z_][A-Za-z0-9_]*\.)?[A-Za-z_][A-Za-z0-9_]*(?:\s+[A-Za-z_][A-Za-z0-9_]*)*(?:\(\s*\d+(?:\s*,\s*\d+)?\s*\))?(?:\s+[A-Za-z_][A-Za-z0-9_]*)*(?:\[\s*\d*\s*\])*$`)

// ---------- generic function / keyword / cast ----------

type funcExpr struct {
	name  string
	args  []Expr
	valid bool
}

func (e funcExpr) writeSQL(c *ctx) {
	if !e.valid {
		c.fail(fmt.Errorf("squill: Func: invalid function name %q", e.name))
		return
	}
	c.noteUnknownFunction(e.name)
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

// Func builds a typed global function-call expression:
//
//	Func[int64]("length", usersName)     // LENGTH("users"."name")
//	Func[time.Time]("pg_catalog.now")    // pg_catalog.now()
//
// Func is a plain call escape hatch: it emits name(args...) and does NOT check
// dialect function-matrix/support cells (the target DB must support the name).
// For dialect-aware/core helpers use typed helpers (Coalesce, Lower, aggregates,
// ...). For matrix-resolved per-dialect functions use SemanticFunc.
//
// The name must be an identifier or dotted path (validated at render time).
// Arguments that are Expr are rendered as expressions; any other value is bound
// as a parameter (strings here are values, not SQL; use Raw for SQL text).
func Func[T any](name string, args ...any) Value[T] {
	xs := make([]Expr, len(args))
	for i, a := range args {
		xs[i] = toValueExpr(a)
	}
	return NewValue[T](funcExpr{name: name, args: xs, valid: sqlNameRe.MatchString(name)})
}

type keywordExpr struct {
	kw    string
	valid bool
}

func (e keywordExpr) writeSQL(c *ctx) {
	if !e.valid {
		c.fail(fmt.Errorf("squill: Keyword: invalid keyword %q", e.kw))
		return
	}
	c.write(e.kw)
}

// Keyword renders a bare SQL keyword or niladic value without parentheses,
// such as CURRENT_TIMESTAMP or SYSTIMESTAMP.
func Keyword[T any](kw string) Value[T] {
	return NewValue[T](keywordExpr{kw: kw, valid: sqlNameRe.MatchString(kw)})
}

type castExpr struct {
	x     Expr
	typ   string
	valid bool
}

func (e castExpr) writeSQL(c *ctx) {
	if !e.valid {
		c.fail(fmt.Errorf("squill: Cast: invalid SQL type %q", e.typ))
		return
	}
	c.write("CAST(")
	e.x.writeSQL(c)
	c.write(" AS ")
	c.write(e.typ)
	c.writeByte(')')
}

// Cast wraps a value or expression in CAST(x AS type) and gives it a typed Go
// value. An Expr operand renders as SQL (a field, Val, Raw, Func, ...); any
// other Go value, including a plain string, is **bound** as a parameter:
//
//	Cast[float64](ordersTotal, "numeric(10,2)")        // CAST("orders"."total" AS numeric(10,2))
//	Cast[time.Time](bucket, "timestamp")               // CAST($1 AS timestamp), bucket bound
//	Cast[time.Time](squill.Raw("now()"), "timestamp")  // SQL only when explicit
//
// The SQL type text must be a code-level constant matching a type name (letters,
// spaces, optional numeric precision/scale) — never user input.
func Cast[T any](x any, sqlType string) Value[T] {
	return NewValue[T](castExpr{x: toValueExpr(x), typ: sqlType, valid: castTypeRe.MatchString(sqlType)})
}

// ---------- curated scalar wrappers (function matrix) ----------

// Lower renders LOWER(v).
func Lower[S ~string](v Value[S]) Value[string] {
	return semanticCall[string](FunctionLower, v)
}

// Upper renders UPPER(v).
func Upper[S ~string](v Value[S]) Value[string] {
	return semanticCall[string](FunctionUpper, v)
}

// Length renders LENGTH(v).
func Length[S ~string](v Value[S]) Value[int64] {
	return semanticCall[int64](FunctionLength, v)
}

// Substr renders SUBSTR(v, start, length) with bound numeric arguments.
func Substr[S ~string](v Value[S], start, length int64) Value[string] {
	return semanticCall[string](FunctionSubstr, v, start, length)
}

// Coalesce renders COALESCE(first, rest...). rest items may be Values, Exprs or
// plain values (bound as parameters).
func Coalesce[T any](first Value[T], rest ...any) Value[T] {
	args := make([]any, 0, 1+len(rest))
	args = append(args, first)
	args = append(args, rest...)
	return semanticCall[T](FunctionCoalesce, args...)
}

// NullIf renders NULLIF(a, b); b may be an Expr or a bound value.
func NullIf[T any](a Value[T], b any) Value[T] {
	return semanticCall[T](FunctionNullIf, a, b)
}

// Round renders ROUND(v) or ROUND(v, digits).
func Round[T Number](v Value[T], digits ...int64) Value[T] {
	args := make([]any, 0, 1+len(digits))
	args = append(args, v)
	for _, d := range digits {
		args = append(args, d)
	}
	return semanticCall[T](FunctionRound, args...)
}

// Abs renders ABS(v).
func Abs[T Number](v Value[T]) Value[T] {
	return semanticCall[T](FunctionAbs, v)
}

// ---------- aggregate helpers ----------

// appendExprs converts user-supplied expressions/strings to nodes, skipping nil.
func appendExprs(dst []Expr, items ...any) []Expr {
	for _, it := range items {
		if it == nil {
			continue
		}
		e := toExpr(it)
		if e == nil {
			continue
		}
		dst = append(dst, e)
	}
	return dst
}

// exprOrInvalid converts v to an Expr, wrapping nil/unsupported values as an
// error node that fails loudly at render time.
func exprOrInvalid(v any) Expr {
	if e := toExpr(v); e != nil {
		return e
	}
	return invalidExpr{v}
}

func writeExprList(c *ctx, items []Expr) {
	for i, it := range items {
		if i > 0 {
			c.write(", ")
		}
		it.writeSQL(c)
	}
}

// ---------- aggregates ----------

// Agg is an aggregate call. It embeds Value[T], so predicates work on the
// result, and it carries chainable SQL modifiers:
//
//	CountStar().Filter(UsersActive.Eq(true)).Gt(int64(10))
//	Sum(OrdersTotal).OrderBy(OrdersID).Over(PartitionBy(UsersID))
//	Sum(OrdersTotal).Filter(UsersActive.Eq(true)) // native PG/SQLite, CASE emulated elsewhere
type Agg[T any] struct {
	Value[T]
	name     string
	arg      Expr
	star     bool
	distinct bool
	orderBy  []Expr
	within   []Expr
	filter   Expr
	over     *windowSpec
	feature  Feature // capability gate for curated aggregates (ARRAY_AGG, ...)
}

func newAgg[T any](name string, arg Expr, star bool) *Agg[T] {
	a := &Agg[T]{name: name, arg: arg, star: star}
	a.Value = NewValue[T](a)
	return a
}

// Distinct makes the aggregate DISTINCT: COUNT(DISTINCT expr).
func (a *Agg[T]) Distinct() *Agg[T] {
	a.distinct = true
	return a
}

// OrderBy adds ORDER BY inside the aggregate call, e.g. array_agg(x ORDER BY y).
// Native on PostgreSQL and SQLite (3.44+); other dialects return
// *UnsupportedError at ToSQL time.
func (a *Agg[T]) OrderBy(terms ...any) *Agg[T] {
	a.orderBy = appendExprs(a.orderBy, terms...)
	return a
}

// WithinGroup adds WITHIN GROUP (ORDER BY terms), e.g.
// PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY x). Native on PostgreSQL and
// Oracle; other dialects return *UnsupportedError at ToSQL time.
func (a *Agg[T]) WithinGroup(terms ...any) *Agg[T] {
	a.within = appendExprs(a.within, terms...)
	return a
}

// Filter attaches FILTER (WHERE cond). Native on PostgreSQL and SQLite; on
// MySQL and Oracle it is emulated by wrapping the argument in
// CASE WHEN cond THEN arg END (COUNT(*) becomes COUNT(CASE WHEN cond THEN 1 END)).
// A nil condition leaves the aggregate unchanged.
func (a *Agg[T]) Filter(cond any) *Agg[T] {
	if cond == nil {
		return a
	}
	a.filter = exprOrInvalid(cond)
	return a
}

// Over turns the aggregate into a window function: agg(...) OVER (...).
func (a *Agg[T]) Over(opts ...WindowOption) *Agg[T] {
	a.over = applyWindowOptions(a.over, opts)
	return a
}

// OverNamed turns the aggregate into a window function over a named window:
// agg(...) OVER w (see SelectBuilder.Window).
func (a *Agg[T]) OverNamed(name string) *Agg[T] {
	a.over = &windowSpec{ref: name}
	return a
}

func (a *Agg[T]) writeSQL(c *ctx) {
	if a.feature != "" && !c.d.Supports(a.feature) {
		c.unsupported(a.feature)
		return
	}
	name := a.name
	if a.feature == FeatureJSONAgg {
		namer, ok := c.d.(jsonAggNamer)
		if !ok || namer.jsonAggFunc() == "" {
			c.unsupported(FeatureJSONAgg)
			return
		}
		name = namer.jsonAggFunc()
	}
	if a.star && a.distinct {
		c.fail(errors.New("squill: aggregate DISTINCT is not allowed with *"))
		return
	}
	if len(a.orderBy) > 0 && !c.d.Supports(FeatureAggOrderBy) {
		c.unsupported(FeatureAggOrderBy)
		return
	}
	if len(a.within) > 0 && !c.d.Supports(FeatureWithinGroup) {
		c.unsupported(FeatureWithinGroup)
		return
	}
	if a.filter != nil && c.d.Support(FeatureFilterClause) == SupportNone {
		c.unsupported(FeatureFilterClause)
		return
	}
	emulateFilter := a.filter != nil && !c.d.Supports(FeatureFilterClause)

	c.write(name)
	c.writeByte('(')
	switch {
	case emulateFilter:
		if a.distinct {
			c.write("DISTINCT ")
		}
		c.write("CASE WHEN ")
		a.filter.writeSQL(c)
		c.write(" THEN ")
		if a.star {
			c.writeByte('1')
		} else if a.arg == nil {
			c.fail(fmt.Errorf("squill: %s: nil argument", name))
			return
		} else {
			a.arg.writeSQL(c)
		}
		c.write(" END")
	case a.star:
		c.writeByte('*')
	default:
		if a.arg == nil {
			c.fail(fmt.Errorf("squill: %s: nil argument", name))
			return
		}
		if a.distinct {
			c.write("DISTINCT ")
		}
		a.arg.writeSQL(c)
		if len(a.orderBy) > 0 {
			c.write(" ORDER BY ")
			writeExprList(c, a.orderBy)
		}
	}
	c.writeByte(')')

	if len(a.within) > 0 {
		c.write(" WITHIN GROUP (ORDER BY ")
		writeExprList(c, a.within)
		c.writeByte(')')
	}
	if a.filter != nil && !emulateFilter {
		c.write(" FILTER (WHERE ")
		a.filter.writeSQL(c)
		c.writeByte(')')
	}
	if a.over != nil {
		a.over.writeSQL(c)
	}
}

// Count renders COUNT(expr). Strings are raw SQL expressions, as in Select.
func Count(e any) *Agg[int64] {
	return newAgg[int64]("COUNT", exprOrInvalid(e), false)
}

// CountStar renders COUNT(*).
func CountStar() *Agg[int64] { return newAgg[int64]("COUNT", nil, true) }

// CountDistinct renders COUNT(DISTINCT expr).
func CountDistinct(e any) *Agg[int64] {
	a := Count(e)
	a.distinct = true
	return a
}

// Sum renders SUM(v).
func Sum[T Number](v Value[T]) *Agg[T] { return newAgg[T]("SUM", v, false) }

// Avg renders AVG(v). Note SQL AVG usually returns a decimal/floating result;
// pass a Cast[float64](...) value when you need fractional results.
func Avg[T Number](v Value[T]) *Agg[T] { return newAgg[T]("AVG", v, false) }

// Min renders MIN(v).
func Min[T any](v Value[T]) *Agg[T] { return newAgg[T]("MIN", v, false) }

// Max renders MAX(v).
func Max[T any](v Value[T]) *Agg[T] { return newAgg[T]("MAX", v, false) }

// PercentileCont renders PERCENTILE_CONT(fraction) WITHIN GROUP (ORDER BY expr)
// with the fraction bound as a parameter. Result is float64. Native on
// PostgreSQL and Oracle; other dialects return *UnsupportedError.
func PercentileCont(fraction float64, orderBy any) *Agg[float64] {
	a := newAgg[float64]("PERCENTILE_CONT", bindVal{fraction}, false)
	a.within = append(a.within, exprOrInvalid(orderBy))
	return a
}

// PercentileDisc renders PERCENTILE_DISC(fraction) WITHIN GROUP (ORDER BY expr)
// with the fraction bound as a parameter. The result has the order value's type.
// Native on PostgreSQL and Oracle; other dialects return *UnsupportedError.
func PercentileDisc[T any](fraction float64, orderBy Value[T]) *Agg[T] {
	a := newAgg[T]("PERCENTILE_DISC", bindVal{fraction}, false)
	a.within = append(a.within, orderBy)
	return a
}

// ArrayAgg renders ARRAY_AGG(v). The result is a SQL array ([]T); PostgreSQL
// only, other dialects return *UnsupportedError (FeatureArrayAgg).
func ArrayAgg[T any](v Value[T]) *Agg[[]T] {
	a := newAgg[[]T]("ARRAY_AGG", v, false)
	a.feature = FeatureArrayAgg
	return a
}

// JSONAgg renders a JSON array aggregate: JSON_AGG (PostgreSQL), JSON_ARRAYAGG
// (MySQL, Oracle 12.2+), json_group_array (SQLite). The result is JSON text;
// Oracle 11g and other dialects without a JSON aggregate return
// *UnsupportedError (FeatureJSONAgg).
func JSONAgg(v any) *Agg[string] {
	a := newAgg[string]("", exprOrInvalid(v), false)
	a.feature = FeatureJSONAgg
	return a
}

// BoolAnd renders BOOL_AND(v) (PostgreSQL only; FeatureBoolAgg).
func BoolAnd(v Value[bool]) *Agg[bool] {
	a := newAgg[bool]("BOOL_AND", v, false)
	a.feature = FeatureBoolAgg
	return a
}

// BoolOr renders BOOL_OR(v) (PostgreSQL only; FeatureBoolAgg).
func BoolOr(v Value[bool]) *Agg[bool] {
	a := newAgg[bool]("BOOL_OR", v, false)
	a.feature = FeatureBoolAgg
	return a
}

type groupingFn struct{ args []Expr }

// Grouping renders GROUPING(exprs...), the rollup/cube/grouping-sets indicator
// (0 or 1 per expression). Native on PostgreSQL, MySQL and Oracle; SQLite
// returns *UnsupportedError (FeatureGrouping).
func Grouping(exprs ...any) Value[int64] {
	xs := make([]Expr, len(exprs))
	for i, e := range exprs {
		xs[i] = exprOrInvalid(e)
	}
	return NewValue[int64](groupingFn{args: xs})
}

func (g groupingFn) writeSQL(c *ctx) {
	if !c.d.Supports(FeatureGrouping) {
		c.unsupported(FeatureGrouping)
		return
	}
	c.write("GROUPING(")
	writeExprList(c, g.args)
	c.writeByte(')')
}

// ---------- portable string aggregation ----------

// StringAggStyle describes which string-aggregation syntax a dialect uses.
type StringAggStyle int

const (
	StringAggNone StringAggStyle = iota
	// StringAggPostgres: STRING_AGG(expr, sep [ORDER BY ...]).
	StringAggPostgres
	// StringAggMySQL: GROUP_CONCAT(expr [ORDER BY ...] SEPARATOR 'sep').
	StringAggMySQL
	// StringAggSQLite: GROUP_CONCAT(expr, sep [ORDER BY ...]).
	StringAggSQLite
	// StringAggOracle: LISTAGG(expr, 'sep') WITHIN GROUP (ORDER BY ...).
	StringAggOracle
)

// StringAggBuilder is a portable string-aggregation aggregate. It embeds
// Value[string], so predicates work on the result.
type StringAggBuilder struct {
	Value[string]
	expr    Expr
	sep     string
	orderBy []Expr
}

// StringAgg builds a portable string aggregate:
//
//	StringAgg(UsersName, ",").OrderBy(UsersID)
//
// Rendered as STRING_AGG (PostgreSQL), GROUP_CONCAT(... SEPARATOR ',') (MySQL),
// GROUP_CONCAT (SQLite), or LISTAGG(...) WITHIN GROUP (ORDER BY NULL) (Oracle,
// ORDER BY NULL when no OrderBy is given). The separator is bound on PostgreSQL
// and SQLite, and rendered as a SQL string literal on MySQL and Oracle (MySQL
// requires a literal SEPARATOR). The separator must be a code-level constant.
func StringAgg[S ~string](v Value[S], separator string) *StringAggBuilder {
	s := &StringAggBuilder{expr: v, sep: separator}
	s.Value = NewValue[string](s)
	return s
}

// OrderBy adds ORDER BY terms inside the string aggregate.
func (s *StringAggBuilder) OrderBy(terms ...any) *StringAggBuilder {
	s.orderBy = appendExprs(s.orderBy, terms...)
	return s
}

func (s *StringAggBuilder) writeSQL(c *ctx) {
	switch c.d.StringAggStyle() {
	case StringAggPostgres:
		c.write("STRING_AGG(")
		s.expr.writeSQL(c)
		c.write(", ")
		c.bind(s.sep)
		if len(s.orderBy) > 0 {
			c.write(" ORDER BY ")
			writeExprList(c, s.orderBy)
		}
		c.writeByte(')')
	case StringAggSQLite:
		c.write("GROUP_CONCAT(")
		s.expr.writeSQL(c)
		c.write(", ")
		c.bind(s.sep)
		if len(s.orderBy) > 0 {
			c.write(" ORDER BY ")
			writeExprList(c, s.orderBy)
		}
		c.writeByte(')')
	case StringAggMySQL:
		c.write("GROUP_CONCAT(")
		s.expr.writeSQL(c)
		if len(s.orderBy) > 0 {
			c.write(" ORDER BY ")
			writeExprList(c, s.orderBy)
		}
		c.write(" SEPARATOR ")
		writeSQLStringLiteral(c, s.sep)
		c.writeByte(')')
	case StringAggOracle:
		c.write("LISTAGG(")
		s.expr.writeSQL(c)
		c.write(", ")
		writeSQLStringLiteral(c, s.sep)
		c.write(") WITHIN GROUP (ORDER BY ")
		if len(s.orderBy) > 0 {
			writeExprList(c, s.orderBy)
		} else {
			c.write("NULL")
		}
		c.writeByte(')')
	default:
		c.fail(errors.New("squill: StringAgg is not supported by this dialect"))
	}
}
