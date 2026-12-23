package squill

// paramExpr is one value used at several positions in a statement. Its identity
// is the reuse key, so two Param handles never share by accident.
type paramExpr struct{ v any }

func (p *paramExpr) writeSQL(c *ctx) { c.bindShared(p, p.v) }

// Param returns a handle for a value used in several expressions:
//
//	limit := squill.Param(int64(100))
//	db.Select(...).From(t).Where(squill.Or(a.LtExpr(limit), b.GtExpr(limit)))
//
// On a numbered-placeholder dialect (PostgreSQL, Oracle) the first use binds it
// and later uses re-emit the same placeholder, so the value appears in the args
// once. On positional (?) dialects each use binds again, because SQL cannot
// reuse a marker. The state is per render: a Param is safe to share between
// statements and goroutines, and there is no cross-statement reuse.
func Param[T any](v T) Value[T] { return NewValue[T](&paramExpr{v: any(v)}) }
