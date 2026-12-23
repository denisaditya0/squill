package squill

import (
	"errors"
	"strconv"
)

// indexExpr renders (x)[n]: a SQL array subscript. The operand is always
// parenthesised, because the target is usually an aggregate
// (`(array_agg(col ORDER BY other))[1]`) and `array_agg(...)[1]` does not parse.
type indexExpr struct {
	x Expr
	n int
}

func (e indexExpr) writeSQL(c *ctx) {
	if e.n < 1 {
		c.fail(errors.New("squill: Index requires a 1-based subscript"))
		return
	}
	c.writeByte('(')
	e.x.writeSQL(c)
	c.writeByte(')')
	c.writeByte('[')
	c.buf = strconv.AppendInt(c.buf, int64(e.n), 10)
	c.writeByte(']')
}

// Index returns the n-th element of a SQL array, 1-based: (x)[n]. It is a
// Value[any] so the element can be compared or aliased directly.
//
//	first := squill.Index(squill.ArrayAgg(usersName).OrderBy(usersID), 1)
//
// x is an expression or a bound value: Expr values render as SQL, any other
// Go value (including a plain string) is bound as a parameter. Pass Raw/RawSQL
// for raw SQL text; a plain string is never interpolated.
func Index(x any, n int) Value[any] {
	var e Expr
	if x == nil {
		e = invalidExpr{x}
	} else {
		e = toValueExpr(x)
	}
	return NewValue[any](indexExpr{x: e, n: n})
}
