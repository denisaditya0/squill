package squill

// ctx is the single render state: output buffer, accumulated args and the
// dialect being rendered for. One ctx is created per top-level ToSQL call, so
// placeholder numbering flows correctly through every nested node.
type ctx struct {
	d    Dialect
	buf  []byte
	args []any
	err  error
	// unqualified makes column nodes render without their table qualifier
	// (used inside RETURNING, where several dialects reject "table"."col").
	unqualified bool
}

func (c *ctx) write(s string)   { c.buf = append(c.buf, s...) }
func (c *ctx) writeByte(b byte) { c.buf = append(c.buf, b) }
func (c *ctx) ident(s string)   { c.buf = append(c.buf, c.d.Quote(s)...) }

func (c *ctx) bind(v any) {
	c.args = append(c.args, v)
	c.buf = append(c.buf, c.d.Placeholder(len(c.args))...)
}

func (c *ctx) fail(err error) {
	if c.err == nil && err != nil {
		c.err = err
	}
}

func (c *ctx) unsupported(f Feature) {
	c.fail(&UnsupportedError{Dialect: c.d.Name(), Feature: f})
}

func render(d Dialect, n Expr) (string, []any, error) {
	c := &ctx{d: d}
	n.writeSQL(c)
	if c.err != nil {
		return "", nil, c.err
	}
	return string(c.buf), c.args, nil
}

// writePaginated renders a statement body into a temporary buffer so the
// dialect can wrap or append pagination to the finished SQL. The temporary
// context is pre-seeded with the current arg count so placeholder numbering
// stays continuous when the statement is nested inside another query.
func (c *ctx) writePaginated(limit, offset *uint64, writeCore func(*ctx)) {
	if c.err != nil {
		return
	}
	base := len(c.args)
	sub := &ctx{d: c.d, args: make([]any, base)}
	writeCore(sub)
	if sub.err != nil {
		c.fail(sub.err)
		return
	}
	stmt, err := c.d.CompilePagination(string(sub.buf), limit, offset)
	if err != nil {
		c.fail(err)
		return
	}
	c.write(stmt)
	c.args = append(c.args, sub.args[base:]...)
}
