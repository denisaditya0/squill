package squill

import (
	"fmt"
	"strconv"
)

// ordinalExpr renders a 1-based select-list position for GROUP BY / ORDER BY.
// It is not a value and never a bind: the decimal integer is validated before
// it is written, so a caller number cannot become SQL text.
type ordinalExpr struct{ n int }

func (e ordinalExpr) writeSQL(c *ctx) {
	if e.n < 1 {
		c.fail(fmt.Errorf("squill: Ordinal(%d): a select-list position is 1-based", e.n))
		return
	}
	c.buf = strconv.AppendInt(c.buf, int64(e.n), 10)
}

// hasSelectPosition reports whether e is or wraps an Ordinal position, so the
// GROUP BY capability gate cannot be bypassed with As(...)/Asc(...)/Desc(...).
func hasSelectPosition(e Expr) bool {
	switch x := e.(type) {
	case ordinalExpr:
		return true
	case *OrderTerm:
		return x != nil && hasSelectPosition(x.expr)
	case aliasExpr:
		return hasSelectPosition(x.x)
	default:
		return false
	}
}

// Ordinal returns the n-th select-list item as a position reference:
//
//	db.Select(usersName, squill.CountStar()).From(users).GroupBy(squill.Ordinal(1))
//	// GROUP BY 1
//
// It renders the validated decimal integer, never a caller string and never a
// bound parameter. Positions are not portable in GROUP BY: Oracle has no
// ordinal grouping (a numeric literal there is a constant expression), so that
// use is gated by FeatureGroupByOrdinal and fails closed with
// *UnsupportedError on Oracle. ORDER BY positions work on every built-in
// dialect. n < 1 fails at ToSQL.
func Ordinal(n int) Expr { return ordinalExpr{n: n} }
