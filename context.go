package squill

import (
	"errors"
	"fmt"
	"slices"
)

// ctx is the single render state: output buffer, accumulated args and the
// dialect being rendered for. One ctx is created per top-level ToSQL call, so
// placeholder numbering flows correctly through every nested node.
type ctx struct {
	d    Dialect
	buf  []byte
	args []any
	err  error
	// argBase is the number of arguments already emitted by an enclosing
	// context; nested renders start numbering after it without allocating a
	// prefix slice.
	argBase int
	// unqualified makes column nodes render without their table qualifier
	// (used inside RETURNING, where several dialects reject "table"."col").
	unqualified bool
	// upsertTarget is the INSERT target expression while rendering an upsert
	// tail, so Existing(...) can qualify target columns out of ON CONFLICT
	// (required by PostgreSQL to disambiguate from EXCLUDED).
	upsertTarget Expr
	// shared records the placeholder of a bind that is reused within one
	// statement (Param, optional filters) for numbered-placeholder dialects.
	// It is allocated only on first use, so ordinary renders pay nothing.
	shared map[any]int
	// reuseKnown caches whether the dialect can reuse numbered placeholders,
	// so the capability probe (which allocates on PostgreSQL/Oracle) runs at
	// most once per render.
	reuseKnown bool
	reuse      bool
	// literal switches c.bind to dialect literal rendering for ToRawSQL.
	// literalPos numbers attempted literal arguments for error messages.
	literal    bool
	literalPos int
	// retargetFrom is the source dialect of the statement when rendering for a
	// different target dialect (RenderTo/RenderLiteralTo/CheckPortability). It
	// lets the statement-origin check accept builders from the source factory
	// while still rejecting statements mixed from another factory.
	retargetFrom Dialect
	// report collects non-fatal portability findings when CheckPortability
	// renders. It is a shared collector so pagination sub-contexts report into
	// the same report.
	report *portabilityCollector
}

func (c *ctx) write(s string)   { c.buf = append(c.buf, s...) }
func (c *ctx) writeByte(b byte) { c.buf = append(c.buf, b) }
func (c *ctx) ident(s string) {
	if a, ok := c.d.(identAppender); ok {
		c.buf = a.appendQuoted(c.buf, s)
		return
	}
	c.buf = append(c.buf, c.d.Quote(s)...)
}

func (c *ctx) bind(v any) {
	if c.literal {
		c.bindLiteral(v)
		return
	}
	c.args = append(c.args, v)
	n := c.argBase + len(c.args)
	if a, ok := c.d.(placeholderAppender); ok {
		c.buf = a.appendPlaceholder(c.buf, n)
		return
	}
	c.buf = append(c.buf, c.d.Placeholder(n)...)
}

// bindLiteral writes v as a dialect literal instead of a placeholder. The
// dialect's writer is optional and unexported, so custom/external dialects
// without one fail closed.
func (c *ctx) bindLiteral(v any) {
	c.literalPos++
	if w, ok := c.d.(literalWriter); ok {
		w.writeLiteral(c, v, c.literalPos)
		return
	}
	c.fail(fmt.Errorf("squill: ToRawSQL: dialect %s does not support literal SQL rendering; use ToSQL with a bind-capable transport", c.d.Name()))
}

// bindIndex appends v and returns its 1-based placeholder number, without
// writing the marker.
func (c *ctx) bindIndex(v any) int {
	c.args = append(c.args, v)
	return c.argBase + len(c.args)
}

// writePlaceholder emits the marker for an already-bound argument.
func (c *ctx) writePlaceholder(n int) {
	if a, ok := c.d.(placeholderAppender); ok {
		c.buf = a.appendPlaceholder(c.buf, n)
		return
	}
	c.buf = append(c.buf, c.d.Placeholder(n)...)
}

// canReusePlaceholders reports whether the dialect numbers placeholders
// (PostgreSQL $n, Oracle :n). A positional style (?) must bind the value again
// at each occurrence, so reuse is refused there.
func (c *ctx) canReusePlaceholders() bool {
	if !c.reuseKnown {
		c.reuse = c.d.Placeholder(1) != c.d.Placeholder(2)
		c.reuseKnown = true
	}
	return c.reuse
}

// bindShared binds v once per key and re-emits the same placeholder for later
// uses within the same statement where the dialect allows it; on positional
// dialects it binds again so the SQL stays correct. The key is the node
// identity, so it never leaks across statements or renders.
func (c *ctx) bindShared(key any, v any) {
	// In literal mode reuse would write one literal once; repeat it at every
	// occurrence instead, matching the value's position in the SQL text.
	if c.literal {
		c.bind(v)
		return
	}
	if !c.canReusePlaceholders() {
		c.bind(v)
		return
	}
	if c.shared == nil {
		c.shared = make(map[any]int, 4)
	}
	if n, ok := c.shared[key]; ok {
		c.writePlaceholder(n)
		return
	}
	n := c.bindIndex(v)
	c.shared[key] = n
	c.writePlaceholder(n)
}

// reserveArgs grows the arg slice once for a known number of upcoming binds.
func (c *ctx) reserveArgs(n int) {
	if n > 0 && !c.literal {
		c.args = slices.Grow(c.args, n)
	}
}

func (c *ctx) fail(err error) {
	if c.err == nil && err != nil {
		c.err = err
	}
}

func (c *ctx) unsupported(f Feature) {
	c.fail(&UnsupportedError{Dialect: c.d.Name(), Feature: f})
}

// maxParams is the dialect's statement-wide bind budget, or 0 when the dialect
// declares none (an external Dialect implementation, or a server with no limit).
func (c *ctx) maxParams() int {
	if b, ok := c.d.(paramBudget); ok {
		return b.maxParams()
	}
	return 0
}

// maxInList is the dialect's limit on expressions in one IN (...) list, or 0.
// A subquery in IN is not an expression list and is never limited by this.
func (c *ctx) maxInList() int {
	if b, ok := c.d.(paramBudget); ok {
		return b.maxInList()
	}
	return 0
}

// writeDDLExpr renders an expression inside DDL (CHECK constraint, partial
// index predicate, DEFAULT expression). DDL statements cannot bind parameters,
// so an expression that adds bound arguments is rejected with a clear error
// instead of emitting a placeholder the server cannot accept.
func writeDDLExpr(c *ctx, e Expr) {
	before := len(c.args)
	e.writeSQL(c)
	if c.err == nil && len(c.args) != before {
		c.fail(errors.New("squill: DDL expression cannot contain bound parameters; use constants or Raw with literal SQL"))
	}
}

// writeDDLConds renders ANDed DDL predicates with the bound-parameter check.
func writeDDLConds(c *ctx, conds []Expr) {
	multi := len(conds) > 1
	for i, cond := range conds {
		if i > 0 {
			c.write(" AND ")
		}
		if condNeedsParens(cond, multi) {
			c.writeByte('(')
			writeDDLExpr(c, cond)
			c.writeByte(')')
			if c.err != nil {
				return
			}
			continue
		}
		writeDDLExpr(c, cond)
		if c.err != nil {
			return
		}
	}
}

// checkStatementOrigin fails closed when a statement node is rendered inside
// another statement built for a different dialect identity (not merely a
// different package family). A top-level renderWith always passes the node's
// own DB, so it passes; only cross-factory nesting can fail.
func (c *ctx) checkStatementOrigin(db *DB) bool {
	if db == nil {
		c.fail(errNoDialect)
		return false
	}
	if sameDialectIdentity(db.d, c.d) {
		return true
	}
	if c.retargetFrom != nil && sameDialectIdentity(db.d, c.retargetFrom) {
		return true
	}
	c.fail(&DialectMismatchError{
		Helper:  "nested statement",
		Owner:   dialectDisplayName(db.d),
		Dialect: dialectDisplayName(c.d),
	})
	return false
}

func dialectDisplayName(d Dialect) string {
	if d == nil {
		return "nil"
	}
	return d.Name()
}

// writeSubquerySQL renders a nested query with table qualifiers enabled, so a
// subquery inside RETURNING (where ctx.unqualified suppresses the outer
// projection's qualifiers) still qualifies its own columns and correlates by
// table name.
func writeSubquerySQL(c *ctx, q Expr) {
	if q == nil {
		c.fail(errors.New("squill: subquery is nil"))
		return
	}
	saved := c.unqualified
	c.unqualified = false
	q.writeSQL(c)
	c.unqualified = saved
}

// errNoDialect is returned when a builder was never attached to a DB, for
// example a zero-value SelectBuilder. Rendering needs the dialect; failing with
// this error is better than a nil-pointer panic at the first callback.
var errNoDialect = errors.New("squill: builder has no dialect; construct builders from a DB (for example pg.Default.Select(...)), not as a zero value")

// renderWith is the ToSQL entry used by the builders: it guards the zero value
// (nil DB) and otherwise renders through the same single-pass path.
// literalTextLimit is the dialect's maximum literal SQL text length in bytes,
// or 0 when the dialect declares none.
func literalTextLimit(d Dialect) int {
	if l, ok := d.(literalTextLimiter); ok {
		return l.maxLiteralBytes()
	}
	return 0
}

func renderWith(db *DB, n Expr) (string, []any, error) {
	if db == nil {
		return "", nil, errNoDialect
	}
	return render(db.d, n)
}

// renderLiteralWith is the ToRawSQL entry used by builders: it renders with
// values inlined as dialect literals instead of placeholders.
func renderLiteralWith(db *DB, n Expr) (string, error) {
	if db == nil {
		return "", errNoDialect
	}
	return renderLiteral(db.d, n)
}

func renderLiteral(d Dialect, n Expr) (string, error) {
	return renderLiteralDialect(d, nil, nil, n)
}

func renderLiteralDialect(d, from Dialect, report *portabilityCollector, n Expr) (string, error) {
	c := newCtx(d, 256)
	c.literal = true
	c.retargetFrom = from
	c.report = report
	n.writeSQL(c)
	if c.err != nil {
		return "", c.err
	}
	if max := literalTextLimit(d); max > 0 && len(c.buf) > max {
		return "", fmt.Errorf("squill: literal SQL for %s is %d bytes, over the %d-byte limit; split the statement with InsertBuilder.Chunked or InChunked or use ToSQL with a bind-capable transport",
			d.Name(), len(c.buf), max)
	}
	if len(c.args) != 0 {
		return "", errors.New("squill: ToRawSQL: internal error: bound arguments were emitted in literal mode")
	}
	return string(c.buf), nil
}

func render(d Dialect, n Expr) (string, []any, error) {
	return renderDialect(d, nil, nil, n)
}

func renderDialect(d, from Dialect, report *portabilityCollector, n Expr) (string, []any, error) {
	c := newCtx(d, 256)
	c.retargetFrom = from
	c.report = report
	n.writeSQL(c)
	if c.err != nil {
		return "", nil, c.err
	}
	// The bind budget is checked after rendering because only then is the
	// statement's argument count known: a nested subquery, an emulated
	// predicate and an upsert tail all contribute binds. It fails closed rather
	// than splitting, because a partial rewrite would change the statement's
	// meaning (an INSERT would become several).
	if max := c.maxParams(); max > 0 && len(c.args) > max {
		return "", nil, fmt.Errorf("squill: %s rejects a statement with more than %d bound parameters (this statement has %d); split it with InsertBuilder.Chunked or InChunked",
			d.Name(), max, len(c.args))
	}
	return string(c.buf), c.args, nil
}

// newCtx builds a render context for d with a pre-sized output buffer.
func newCtx(d Dialect, capHint int) *ctx {
	return &ctx{d: d, buf: make([]byte, 0, capHint)}
}

// writePaginated renders a statement body into a temporary buffer so the
// dialect can wrap or append pagination to the finished SQL. The temporary
// context is pre-seeded with the current arg count so placeholder numbering
// stays continuous when the statement is nested inside another query.
//
// OFFSET without LIMIT is a capability of its own (FeatureOffsetOnly): a
// dialect whose paginate hook cannot express it declares SupportNone and the
// render fails closed before any SQL is emitted, instead of reaching the
// server with an OFFSET the dialect rejects.
func (c *ctx) writePaginated(limit, offset *uint64, writeCore func(*ctx)) {
	if limit == nil && offset != nil && c.d.Support(FeatureOffsetOnly) == SupportNone {
		c.unsupported(FeatureOffsetOnly)
		return
	}
	c.compilePagination(limit, offset, writeCore, c.d.CompilePagination)
}

// writePaginatedTies is writePaginated for FETCH FIRST n ROWS WITH TIES.
// Dialects without a ties-capable paginator report FeatureFetchWithTies so the
// caller never gets LIMIT semantics in place of WITH TIES semantics.
func (c *ctx) writePaginatedTies(limit, offset *uint64, writeCore func(*ctx)) {
	tp, ok := c.d.(tiesPaginator)
	if !ok {
		c.unsupported(FeatureFetchWithTies)
		return
	}
	c.compilePagination(limit, offset, writeCore, tp.CompilePaginationTies)
}

func (c *ctx) compilePagination(limit, offset *uint64, writeCore func(*ctx), compile func(string, *uint64, *uint64) (string, error)) {
	if c.err != nil {
		return
	}
	// The sub-context numbers its placeholders from the enclosing count via
	// argBase, so no prefix argument slice has to be allocated or copied. It
	// inherits the render flags and shared-bind table: RETURNING unqualified
	// mode, upsert target qualification (Existing) and Param reuse must not
	// change just because the statement is paginated. The buffer hint is fixed
	// (not derived from the outer prefix), so deeply nested pagination cannot
	// reserve quadratically.
	const paginationCtxHint = 128
	sub := newCtx(c.d, paginationCtxHint)
	sub.argBase = c.argBase + len(c.args)
	sub.unqualified = c.unqualified
	sub.upsertTarget = c.upsertTarget
	sub.shared = c.shared
	sub.literal = c.literal
	sub.literalPos = c.literalPos
	sub.retargetFrom = c.retargetFrom
	sub.report = c.report
	writeCore(sub)
	if sub.err != nil {
		c.fail(sub.err)
		return
	}
	stmt, err := compile(string(sub.buf), limit, offset)
	if err != nil {
		c.fail(err)
		return
	}
	c.write(stmt)
	c.args = append(c.args, sub.args...)
	c.literalPos = sub.literalPos
	if c.shared == nil {
		c.shared = sub.shared
	}
}
