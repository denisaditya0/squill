package squill

import (
	"errors"
	"fmt"
	"strings"
)

// Expr is any renderable SQL node: condition, column, literal, subquery.
type Expr interface {
	writeSQL(c *ctx)
}

// ---------- tables & columns ----------

// Table is a table reference. Use T("users"), TIn("public", "users") or
// NewTable("users").
type Table struct {
	schema string
	name   string
	alias  string
}

// T creates a table reference.
func T(name string) *Table { return &Table{name: name} }

// TIn creates a schema-qualified table reference rendered as
// "schema"."table" (or the dialect's quoting).
func TIn(schema, name string) *Table { return &Table{schema: schema, name: name} }

// InSchema returns a copy of the table reference qualified by schema.
func (t *Table) InSchema(schema string) *Table {
	return &Table{schema: schema, name: t.name, alias: t.alias}
}

// NewTable is an alias for T.
func NewTable(name string) *Table { return T(name) }

// As returns a copy of the table reference using the given alias.
func (t *Table) As(alias string) *Table {
	return &Table{schema: t.schema, name: t.name, alias: alias}
}

func (t *Table) Name() string   { return t.name }
func (t *Table) Schema() string { return t.schema }
func (t *Table) Alias() string  { return t.alias }

func (t *Table) ref() string {
	if t.alias != "" {
		return t.alias
	}
	return t.name
}

// writeTableRef writes the identifier used to qualify this table's columns:
// the alias when set, otherwise schema.table (or table).
func (t *Table) writeTableRef(c *ctx) {
	if t.alias != "" {
		c.ident(t.alias)
		return
	}
	writeTableName(c, t.schema, t.name)
}

// writeTableName renders a possibly schema-qualified table name.
func writeTableName(c *ctx, schema, name string) {
	if schema != "" {
		c.ident(schema)
		c.writeByte('.')
	}
	c.ident(name)
}

// writeQualifiedIdent quotes an identifier, splitting a single dotted path
// ("schema.name" / "table.column") into separately quoted parts. More than one
// dot, or a leading/trailing dot, is quoted as one identifier.
func writeQualifiedIdent(c *ctx, name string) {
	if i := strings.IndexByte(name, '.'); i > 0 && i < len(name)-1 && !strings.Contains(name[i+1:], ".") {
		c.ident(name[:i])
		c.writeByte('.')
		c.ident(name[i+1:])
		return
	}
	c.ident(name)
}

func (t *Table) writeSQL(c *ctx) {
	writeTableName(c, t.schema, t.name)
	if t.alias != "" {
		if c.d.Support(FeatureTableAliasAS) == SupportNone {
			c.unsupported(FeatureTableAliasAS)
			return
		}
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

// C returns an unqualified, quoted column reference. Use it for columns that no
// table owns: the output of a set-returning function in FROM
//
//	srf := squill.As(squill.Func[string]("jsonb_array_elements_text", tags), "scenario_name")
//	db.Select(squill.C("scenario_name")).From(srf)
//
// or a column of a dialect-specific construct the builder has no node for.
// Unlike Table.Col it never emits a qualifier, so the identifier is still
// quoted per dialect (unlike a Raw fragment).
func C(name string) Col { return Col{name: name} }

func (c Col) writeSQL(ctx *ctx) {
	if !ctx.unqualified && c.table != nil && c.table.ref() != "" {
		c.table.writeTableRef(ctx)
		ctx.writeByte('.')
	}
	ctx.ident(c.name)
}

// columnNode is the AST node behind Field[T]. ctx.unqualified omits the table
// qualifier (used inside RETURNING).
type columnNode struct {
	table   *Table
	name    string
	sqlType *SQLType // optional checked-column metadata (NewFieldChecked)
}

func (n columnNode) writeSQL(c *ctx) {
	if !c.unqualified && n.table != nil && n.table.ref() != "" {
		n.table.writeTableRef(c)
		c.writeByte('.')
	}
	c.ident(n.name)
}

// Field is a typed column reference. It is an alias for Value[T]: every
// typed expression (field, function, aggregate, CASE, cast, literal) shares
// the same predicate and ordering methods.
type Field[T any] = Value[T]

// NewField creates a typed column reference.
//
//	var Users = squill.T("users")
//	var UsersID = squill.NewField[int64](Users, "id")
func NewField[T any](t *Table, name string) Field[T] {
	return NewValue[T](columnNode{table: t, name: name})
}

// NewUnqualifiedField returns a typed column reference that renders without a
// table qualifier: `"updated_at"`, not `"t"."updated_at"`.
//
// Use it where a statement has exactly one table (single-table UPDATE/DELETE,
// an INSERT upsert tail) and the qualified form is noise or breaks a consumer
// that inspects the SQL text. The identifier is still quoted per dialect, and
// comparisons stay typed:
//
//	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")
//	db.Update(users).Set("status", "x").Where(updatedAt.Lt(cutoff))
//
// It does not remove ambiguity: in a statement with more than one table
// (UPDATE ... FROM, UPDATE ... JOIN, a correlated subquery, a self-join) an
// unqualified column is ambiguous, and PostgreSQL rejects it at execution time
// rather than picking one. Prefer NewField there. Raw is the only escape when
// the column does not exist in the builder's model at all; C covers the
// untyped case.
func NewUnqualifiedField[T any](name string) Field[T] {
	return NewValue[T](columnNode{name: name})
}

// ---------- low-level nodes ----------

// bindVal renders as a placeholder and appends the value to the args.
type bindVal struct{ v any }

func (b bindVal) writeSQL(c *ctx) { c.bind(b.v) }

// rawExpr is raw SQL. A single '?' in the SQL is replaced with the dialect
// placeholder and consumes the next arg; '??' renders a literal '?'.
//
// unchecked marks user-authored raw SQL (Raw, RawValue, RawSQL, raw string
// positions) so CheckPortability can report unknown portability. Core-generated
// raw fragments (for example the empty IN predicate 1 = 0) leave it false.
type rawExpr struct {
	s         string
	args      []any
	unchecked bool
	label     string
}

// Raw embeds raw SQL. Use ? for placeholders, ?? for a literal question mark.
// It is the explicit escape hatch and can appear anywhere an Expr is accepted.
// Raw SQL has unknown cross-dialect portability.
func Raw(sql string, args ...any) Expr {
	return rawExpr{s: sql, args: args, unchecked: true, label: "Raw"}
}

// errExpr fails rendering with a fixed error. Dialect helper packages use it to
// fail closed on invalid code-constant input (an unknown interval unit, a format
// model with a quote in it) instead of emitting SQL.
type errExpr struct{ err error }

func (e errExpr) writeSQL(c *ctx) { c.fail(e.err) }

// Err returns an expression whose render fails with err. It never emits SQL, so
// a helper can validate its arguments when it builds the expression rather than
// at render time and still surface the problem from ToSQL.
func Err(err error) Expr { return errExpr{err: err} }

func (r rawExpr) writeSQL(c *ctx) {
	if r.unchecked {
		label := r.label
		if label == "" {
			label = "Raw"
		}
		c.noteRaw(label)
	}
	if strings.IndexByte(r.s, '?') < 0 {
		if len(r.args) > 0 {
			c.fail(fmt.Errorf("squill: Raw: %d arg(s) provided but only 0 placeholder(s) used", len(r.args)))
			return
		}
		c.write(r.s)
		return
	}
	s := r.s
	argI := 0
	for len(s) > 0 {
		i := strings.IndexByte(s, '?')
		if i < 0 {
			c.write(s)
			break
		}
		c.write(s[:i])
		s = s[i:]
		if len(s) > 1 && s[1] == '?' {
			c.writeByte('?')
			s = s[2:]
			continue
		}
		if argI < len(r.args) {
			c.bind(r.args[argI])
			argI++
		} else {
			c.fail(fmt.Errorf("squill: Raw: placeholder #%d in %q has no argument (use ?? for a literal ?)", argI+1, r.s))
		}
		s = s[1:]
	}
	if len(r.args) > argI {
		c.fail(fmt.Errorf("squill: Raw: %d arg(s) provided but only %d placeholder(s) used", len(r.args), argI))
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
		return rawExpr{s: x, unchecked: true, label: "raw SQL"}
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
	writeSubquerySQL(c, s.q)
	if c.err != nil {
		return
	}
	c.writeByte(')')
	if s.alias != "" {
		if c.d.Support(FeatureTableAliasAS) == SupportNone {
			c.unsupported(FeatureTableAliasAS)
			return
		}
		if c.d.Supports(FeatureTableAliasAS) {
			c.write(" AS ")
		} else {
			c.writeByte(' ')
		}
		c.ident(s.alias)
	}
}

// Subquery wraps a query for use in FROM / JOIN: (q) AS "alias". Pass a
// *SelectBuilder, *UnionBuilder or *ValuesBuilder (any Expr). For a scalar
// subquery value (SELECT ...) usable in comparisons/projections use Scalar[T].
func Subquery(q any, alias string) Expr {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	return subqueryExpr{q: e, alias: alias}
}

// Scalar wraps a subquery as a typed scalar expression: (SELECT ...). The
// result is a Value[T], so it composes with predicates, arithmetic, ordering
// and projections, including correlated subqueries that reference outer
// columns:
//
//	// WHERE id = (SELECT max(id) FROM orders WHERE orders.user_id = users.id)
//	Where(usersID.EqExpr(Scalar[int64](
//	    db.Select(Max(ordersID)).From(orders).Where(ordersUserID.EqField(usersID)),
//	)))
//
//	// SELECT id, (SELECT count(*) FROM orders WHERE user_id = users.id) AS n
//	Select(usersID, As(Scalar[int64](
//	    db.Select(CountStar()).From(orders).Where(ordersUserID.EqField(usersID)),
//	), "n"))
//
// The subquery must return a single column; pass *SelectBuilder, *UnionBuilder
// or *ValuesBuilder (any Expr). Placeholders inside the nested query continue
// the outer statement's numbering.
func Scalar[T any](q any) Value[T] {
	if q == nil {
		return NewValue[T](invalidExpr{q})
	}
	return NewValue[T](subqueryExpr{q: toExpr(q)})
}

// ---------- predicates ----------

type binaryExpr struct {
	lhs Expr
	op  string
	rhs Expr
}

func (b binaryExpr) writeSQL(c *ctx) {
	// A comparison against a checked column validates its bound value first
	// (LIKE patterns and field-to-field comparisons are not value-domain
	// checks, so only the comparison operators with a bound rhs apply).
	if isComparisonOp(b.op) {
		if bv, ok := b.rhs.(bindVal); ok && !validateCheckedValue(c, b.lhs, bv.v) {
			return
		}
	}
	b.lhs.writeSQL(c)
	c.write(b.op)
	b.rhs.writeSQL(c)
}

func isComparisonOp(op string) bool {
	switch op {
	case " = ", " <> ", " > ", " >= ", " < ", " <= ":
		return true
	default:
		return false
	}
}

type postfixExpr struct {
	x      Expr
	suffix string
}

func (p postfixExpr) writeSQL(c *ctx) {
	p.x.writeSQL(c)
	c.write(p.suffix)
}

// ilikeExpr renders (NOT) ILIKE natively where supported, otherwise
// LOWER(lhs) (NOT) LIKE LOWER(rhs).
// likeExpr renders LIKE / NOT LIKE with an optional ESCAPE clause.
type likeExpr struct {
	lhs, rhs Expr
	op       string
	escape   bool
}

func (e likeExpr) writeSQL(c *ctx) {
	e.lhs.writeSQL(c)
	c.write(e.op)
	e.rhs.writeSQL(c)
	if e.escape {
		writeLikeEscape(c)
	}
}

// writeLikeEscape writes ESCAPE followed by a dialect-safe literal backslash
// (MySQL needs '\\' under backslash escaping; PostgreSQL uses an explicit
// E'\\' escape-string literal so it does not depend on
// standard_conforming_strings; other dialects use '\').
func writeLikeEscape(c *ctx) {
	c.write(" ESCAPE ")
	if d, ok := c.d.(likeEscapeWriter); ok {
		if s := d.likeEscapeLiteral(); s != "" {
			c.write(s)
			return
		}
	}
	writeSQLStringLiteral(c, `\`)
}

type ilikeExpr struct {
	lhs, rhs Expr
	not      bool
	escape   bool
}

func (e ilikeExpr) writeSQL(c *ctx) {
	if c.d.Support(FeatureILike) == SupportNone {
		c.unsupported(FeatureILike)
		return
	}
	if c.d.Supports(FeatureILike) {
		e.lhs.writeSQL(c)
		if e.not {
			c.write(" NOT ILIKE ")
		} else {
			c.write(" ILIKE ")
		}
		e.rhs.writeSQL(c)
		if e.escape {
			writeLikeEscape(c)
		}
		return
	}
	c.write("LOWER(")
	e.lhs.writeSQL(c)
	if e.not {
		c.write(") NOT LIKE LOWER(")
	} else {
		c.write(") LIKE LOWER(")
	}
	e.rhs.writeSQL(c)
	c.writeByte(')')
	if e.escape {
		writeLikeEscape(c)
	}
}

type inExpr struct {
	lhs  Expr
	vals []any
	not  bool
}

func (in inExpr) writeSQL(c *ctx) {
	// An IN list is an expression list, so the per-list budget applies (Oracle:
	// 1,000). It fails closed with a pointer to the chunked form; rewriting to
	// OR here would change the statement without the caller asking.
	if max := c.maxInList(); max > 0 && len(in.vals) > max {
		c.fail(fmt.Errorf("squill: %s allows at most %d expressions in one IN list (this one has %d); use InChunked",
			c.d.Name(), max, len(in.vals)))
		return
	}
	meta, name := checkedColumn(in.lhs)
	if meta != nil {
		for _, v := range in.vals {
			if !validateCheckedMeta(c, meta, name, v) {
				return
			}
		}
	}
	in.lhs.writeSQL(c)
	if in.not {
		c.write(" NOT IN (")
	} else {
		c.write(" IN (")
	}
	c.reserveArgs(len(in.vals))
	for i, v := range in.vals {
		if i > 0 {
			c.write(", ")
		}
		c.bind(v)
	}
	c.writeByte(')')
}

// chunkedInMaxChunks bounds how many ORed lists InChunked may emit. Oracle caps
// SQL text at 64 KB and a 1,000-expression list costs roughly 7 KB with colon
// placeholders, so a larger split belongs in the caller's batch loop rather than
// in one statement.
const chunkedInMaxChunks = 8

// inChunkedExpr renders the IN-list budget as ORed lists of at most maxInList
// values. The chunk size comes from the dialect at render time, so the same
// expression is one list on PostgreSQL and three on Oracle.
type inChunkedExpr struct {
	lhs  Expr
	vals []any
}

func (e inChunkedExpr) writeSQL(c *ctx) {
	max := c.maxInList()
	if len(e.vals) == 0 {
		inExpr{lhs: e.lhs}.writeSQL(c)
		return
	}
	chunks := 1
	if max > 0 {
		// Written as (n-1)/max+1, not (n+max-1)/max, so a huge list cannot
		// overflow int before the ceiling check below.
		chunks = (len(e.vals)-1)/max + 1
	}
	if chunks > chunkedInMaxChunks {
		c.fail(fmt.Errorf("squill: InChunked would split %d values into %d lists, over the %d-list ceiling; split the work into several statements instead",
			len(e.vals), chunks, chunkedInMaxChunks))
		return
	}
	if chunks <= 1 {
		inExpr{lhs: e.lhs, vals: e.vals}.writeSQL(c)
		return
	}
	c.writeByte('(')
	for i := 0; i < chunks; i++ {
		if i > 0 {
			c.write(" OR ")
		}
		lo := i * max
		hi := min(lo+max, len(e.vals))
		inExpr{lhs: e.lhs, vals: e.vals[lo:hi]}.writeSQL(c)
		if c.err != nil {
			return
		}
	}
	c.writeByte(')')
}

type inQueryExpr struct {
	lhs Expr
	q   Expr
	not bool
}

func (e inQueryExpr) writeSQL(c *ctx) {
	e.lhs.writeSQL(c)
	if e.q == nil {
		c.fail(errors.New("squill: IN subquery requires a non-nil subquery"))
		return
	}
	if e.not {
		c.write(" NOT IN (")
	} else {
		c.write(" IN (")
	}
	writeSubquerySQL(c, e.q)
	c.writeByte(')')
}

type existsExpr struct {
	q   Expr
	not bool
}

func (e existsExpr) writeSQL(c *ctx) {
	if e.q == nil {
		c.fail(errors.New("squill: EXISTS requires a non-nil subquery"))
		return
	}
	if e.not {
		c.write("NOT ")
	}
	c.write("EXISTS (")
	writeSubquerySQL(c, e.q)
	c.writeByte(')')
}

// Exists renders EXISTS (subquery).
func Exists(q Expr) Expr { return existsExpr{q: q} }

// NotExists renders NOT EXISTS (subquery).
func NotExists(q Expr) Expr { return existsExpr{q: q, not: true} }

// ---------- boolean combinators ----------

const (
	andOp = " AND "
	orOp  = " OR "
)

type condList struct {
	op    string // andOp or orOp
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
func And(conds ...any) Expr { return flattenConds(andOp, conds) }

// Or joins conditions with OR. nil conditions are dropped. With no remaining
// conditions it returns nil.
func Or(conds ...any) Expr { return flattenConds(orOp, conds) }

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
	if o.nulls != nullsDefault {
		if c.d.Support(FeatureNullsOrdering) == SupportNone {
			c.unsupported(FeatureNullsOrdering)
			return
		}
		if !c.d.Supports(FeatureNullsOrdering) {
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
