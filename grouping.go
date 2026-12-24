package squill

import "errors"

// Rollup adds ROLLUP (exprs...) to GROUP BY. PostgreSQL, MySQL and Oracle
// native; SQLite returns *UnsupportedError (FeatureRollup).
func (s *SelectBuilder) Rollup(exprs ...any) *SelectBuilder {
	s.groupBy = append(s.groupBy, rollupExpr{exprs: appendExprs(nil, exprs...)})
	return s
}

// Cube adds CUBE (exprs...) to GROUP BY. PostgreSQL and Oracle native; MySQL
// and SQLite return *UnsupportedError (FeatureCube).
func (s *SelectBuilder) Cube(exprs ...any) *SelectBuilder {
	s.groupBy = append(s.groupBy, cubeExpr{exprs: appendExprs(nil, exprs...)})
	return s
}

// GroupingSets adds GROUPING SETS ((...), (...), ()) to GROUP BY. Each set is
// a slice of expressions; an empty slice renders (). PostgreSQL and Oracle
// native; MySQL and SQLite return *UnsupportedError (FeatureGroupingSets).
func (s *SelectBuilder) GroupingSets(sets ...[]any) *SelectBuilder {
	g := groupingSetsExpr{sets: make([][]Expr, len(sets))}
	for i, set := range sets {
		g.sets[i] = appendExprs(nil, set...)
	}
	s.groupBy = append(s.groupBy, g)
	return s
}

type rollupExpr struct{ exprs []Expr }

func (r rollupExpr) writeSQL(c *ctx) {
	if len(r.exprs) == 0 {
		c.fail(errors.New("squill: Rollup requires at least one expression"))
		return
	}
	if !c.d.Supports(FeatureRollup) {
		c.unsupported(FeatureRollup)
		return
	}
	c.write("ROLLUP (")
	writeExprList(c, r.exprs)
	c.writeByte(')')
}

type cubeExpr struct{ exprs []Expr }

func (e cubeExpr) writeSQL(c *ctx) {
	if len(e.exprs) == 0 {
		c.fail(errors.New("squill: Cube requires at least one expression"))
		return
	}
	if !c.d.Supports(FeatureCube) {
		c.unsupported(FeatureCube)
		return
	}
	c.write("CUBE (")
	writeExprList(c, e.exprs)
	c.writeByte(')')
}

type groupingSetsExpr struct{ sets [][]Expr }

func (g groupingSetsExpr) writeSQL(c *ctx) {
	if len(g.sets) == 0 {
		c.fail(errors.New("squill: GroupingSets requires at least one set"))
		return
	}
	if !c.d.Supports(FeatureGroupingSets) {
		c.unsupported(FeatureGroupingSets)
		return
	}
	c.write("GROUPING SETS (")
	for i, set := range g.sets {
		if i > 0 {
			c.write(", ")
		}
		c.writeByte('(')
		writeExprList(c, set)
		c.writeByte(')')
	}
	c.writeByte(')')
}

// Lateral wraps a subquery as a LATERAL derived table:
// LATERAL (q) [AS] alias. Use it in From/Join, for example
// CrossJoin(Lateral(sub, "x")). Native on PostgreSQL and MySQL; other dialects
// return *UnsupportedError (FeatureLateral).
func Lateral(q any, alias string) Expr {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	return lateralExpr{q: e, alias: alias}
}

type lateralExpr struct {
	q     Expr
	alias string
}

func (l lateralExpr) writeSQL(c *ctx) {
	if !c.d.Supports(FeatureLateral) {
		c.unsupported(FeatureLateral)
		return
	}
	c.write("LATERAL (")
	writeSubquerySQL(c, l.q)
	if c.err != nil {
		return
	}
	c.writeByte(')')
	if l.alias != "" {
		if c.d.Support(FeatureTableAliasAS) == SupportNone {
			c.unsupported(FeatureTableAliasAS)
			return
		}
		if c.d.Supports(FeatureTableAliasAS) {
			c.write(" AS ")
		} else {
			c.writeByte(' ')
		}
		c.ident(l.alias)
	}
}
