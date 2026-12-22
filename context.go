package squill

import (
	"errors"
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
	c.args = append(c.args, v)
	n := c.argBase + len(c.args)
	if a, ok := c.d.(placeholderAppender); ok {
		c.buf = a.appendPlaceholder(c.buf, n)
		return
	}
	c.buf = append(c.buf, c.d.Placeholder(n)...)
}

// reserveArgs grows the arg slice once for a known number of upcoming binds.
func (c *ctx) reserveArgs(n int) {
	if n > 0 {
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

func render(d Dialect, n Expr) (string, []any, error) {
	c := newCtx(d, 256)
	n.writeSQL(c)
	if c.err != nil {
		return "", nil, c.err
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
func (c *ctx) writePaginated(limit, offset *uint64, writeCore func(*ctx)) {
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
	// argBase, so no prefix argument slice has to be allocated or copied.
	sub := newCtx(c.d, len(c.buf)+32)
	sub.argBase = c.argBase + len(c.args)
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
}
