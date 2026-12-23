package squill

// Clone methods return independent copies of query builders for template reuse.
// The cloned builder owns its own clause slices and nested builder state, so
// adding Where/OrderBy/Limit/Values/etc. to the clone does not mutate the
// original. Expression nodes stored in the clauses are shared (configure
// expressions before sharing, as documented in docs/security.md).
//
// Typical use: build a base query once, then Clone per request:
//
//	base := pg.Default.Select(usersID, usersName).From(users).Where(usersActive.Eq(true))
//	q := base.Clone().Where(usersID.Gt(int64(min))).OrderBy(squill.Desc(usersID))

// Clone returns an independent copy of the SELECT builder.
func (s *SelectBuilder) Clone() *SelectBuilder {
	c := *s
	c.with = cloneCTEs(s.with)
	c.distinctOn = append([]Expr(nil), s.distinctOn...)
	c.cols = append([]Expr(nil), s.cols...)
	c.from = append([]Expr(nil), s.from...)
	c.joins = cloneJoins(s.joins)
	c.where = append([]Expr(nil), s.where...)
	c.groupBy = append([]Expr(nil), s.groupBy...)
	c.having = append([]Expr(nil), s.having...)
	c.windows = append([]*WindowDef(nil), s.windows...)
	c.orderBy = append([]Expr(nil), s.orderBy...)
	c.lockOf = append([]any(nil), s.lockOf...)
	if s.limit != nil {
		v := *s.limit
		c.limit = &v
	}
	if s.offset != nil {
		v := *s.offset
		c.offset = &v
	}
	return &c
}

// Clone returns an independent copy of the INSERT builder, including its rows,
// RETURNING list and upsert clause.
func (b *InsertBuilder) Clone() *InsertBuilder {
	c := *b
	c.with = cloneCTEs(b.with)
	c.cols = append([]string(nil), b.cols...)
	c.rows = cloneRows(b.rows)
	c.returning = append([]Expr(nil), b.returning...)
	c.updateWhere = append([]Expr(nil), b.updateWhere...)
	if b.upsert != nil {
		u := *b.upsert
		u.target = append([]string(nil), b.upsert.target...)
		u.targetWhere = append([]Expr(nil), b.upsert.targetWhere...)
		u.assignments = append([]Assignment(nil), b.upsert.assignments...)
		c.upsert = &u
	}
	return &c
}

// Clone returns an independent copy of the UPDATE builder, including its SET
// assignments, joins, WHERE conditions and RETURNING list.
func (b *UpdateBuilder) Clone() *UpdateBuilder {
	c := *b
	c.with = cloneCTEs(b.with)
	c.joins = cloneJoins(b.joins)
	c.sets = append([]Assignment(nil), b.sets...)
	c.from = append([]Expr(nil), b.from...)
	c.where = append([]Expr(nil), b.where...)
	c.returning = append([]Expr(nil), b.returning...)
	return &c
}

// Clone returns an independent copy of the DELETE builder.
func (b *DeleteBuilder) Clone() *DeleteBuilder {
	c := *b
	c.with = cloneCTEs(b.with)
	c.using = append([]Expr(nil), b.using...)
	c.where = append([]Expr(nil), b.where...)
	c.returning = append([]Expr(nil), b.returning...)
	return &c
}

// Clone returns an independent copy of the UNION/set-op builder.
func (u *UnionBuilder) Clone() *UnionBuilder {
	c := *u
	c.with = cloneCTEs(u.with)
	c.parts = append([]unionPart(nil), u.parts...)
	c.orderBy = append([]Expr(nil), u.orderBy...)
	if u.limit != nil {
		v := *u.limit
		c.limit = &v
	}
	if u.offset != nil {
		v := *u.offset
		c.offset = &v
	}
	return &c
}

// Clone returns an independent copy of the standalone VALUES builder.
func (v *ValuesBuilder) Clone() *ValuesBuilder {
	c := *v
	c.rows = cloneRows(v.rows)
	return &c
}

// cloneCTEs deep-copies the CTE definitions attached to a query. Expression
// nodes inside the CTEs stay shared (configure them before sharing), but the
// CTE's own clauses (Columns/Materialized/Search/Cycle) become independent so
// mutating a CTE after Clone does not change the original or its clones.
func cloneCTEs(ctes []*CTE) []*CTE {
	if ctes == nil {
		return nil
	}
	out := make([]*CTE, len(ctes))
	for i, c := range ctes {
		if c != nil {
			out[i] = c.Clone()
		}
	}
	return out
}

// Clone returns an independent copy of the CTE definition.
func (cte *CTE) Clone() *CTE {
	c := *cte
	c.cols = append([]string(nil), cte.cols...)
	c.searchBy = append([]string(nil), cte.searchBy...)
	c.cycleBy = append([]string(nil), cte.cycleBy...)
	if cte.materialized != nil {
		v := *cte.materialized
		c.materialized = &v
	}
	return &c
}

func cloneJoins(joins []*joinClause) []*joinClause {
	if joins == nil {
		return nil
	}
	out := make([]*joinClause, len(joins))
	for i, j := range joins {
		if j == nil {
			continue
		}
		jc := *j
		jc.using = append([]string(nil), j.using...)
		out[i] = &jc
	}
	return out
}

func cloneRows(rows [][]Expr) [][]Expr {
	if rows == nil {
		return nil
	}
	out := make([][]Expr, len(rows))
	for i, row := range rows {
		out[i] = append([]Expr(nil), row...)
	}
	return out
}
