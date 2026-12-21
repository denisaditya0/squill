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
func writeCondList(c *ctx, conds []Expr) {
	for i, cond := range conds {
		if i > 0 {
			c.write(" AND ")
		}
		cond.writeSQL(c)
	}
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
