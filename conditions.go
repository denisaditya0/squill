package squill

// Condition lists are shared by every builder that ANDs predicates:
// SELECT WHERE/HAVING, UPDATE/DELETE WHERE, INSERT upsert target/update WHERE.
// Keeping append/render here (like join.go for joins) leaves each statement
// writer responsible only for clause order.

// appendConds appends non-nil conditions converted to Expr nodes.
func appendConds(dst []Expr, conds ...any) []Expr {
	for _, cond := range conds {
		if cond == nil {
			continue
		}
		e := toExpr(cond)
		if e == nil {
			continue
		}
		dst = append(dst, e)
	}
	return dst
}

// writeCondList renders conditions ANDed together.
//
// A nested OR group must be parenthesized, or SQL precedence silently changes
// the meaning: `a AND b OR c` is `(a AND b) OR c`, not `a AND (b OR c)`. A
// nested AND group is associative, so it renders bare.
func writeCondList(c *ctx, conds []Expr) {
	multi := len(conds) > 1
	for i, cond := range conds {
		if i > 0 {
			c.write(" AND ")
		}
		if condNeedsParens(cond, multi) {
			c.writeByte('(')
			cond.writeSQL(c)
			c.writeByte(')')
			continue
		}
		cond.writeSQL(c)
	}
}

// condNeedsParens reports whether cond must be wrapped in parentheses when it
// is one item of an AND chain. An OR group would otherwise bind looser than the
// surrounding AND and change the meaning; a group that is the only item needs
// no wrapper.
func condNeedsParens(cond Expr, multi bool) bool {
	if !multi {
		return false
	}
	cl, ok := cond.(condList)
	return ok && cl.op != andOp
}

// writeCondClause renders "keyword cond AND cond" when conds is non-empty, so
// WHERE/HAVING emitters do not each special-case the empty list.
func writeCondClause(c *ctx, keyword string, conds []Expr) {
	if len(conds) == 0 {
		return
	}
	c.write(keyword)
	writeCondList(c, conds)
}
