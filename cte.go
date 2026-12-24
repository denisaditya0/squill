package squill

import (
	"errors"
)

// CTE is a common table expression created by DB.With / DB.WithRecursive.
//
//	active := db.With("active_users", db.Select(UsersID).From(Users).Where(UsersActive.Eq(true)))
//	q := db.Select(...).From(active.Ref()).With(active)
type CTE struct {
	name         string
	cols         []string
	query        Expr
	recursive    bool
	materialized *bool
	searchOrder  string // "DEPTH" or "BREADTH"
	searchBy     []string
	searchSet    string
	cycleBy      []string
	cycleSet     string
	cycleTo      any
	cycleDefault any
	cycleUsing   string
}

// With declares a common table expression. It is attached to a query with the
// query's With(...) method.
func (db *DB) With(name string, q any) *CTE {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	return &CTE{name: name, query: e}
}

// WithRecursive declares a recursive common table expression (WITH RECURSIVE).
// Dialects that do not accept the RECURSIVE keyword (Oracle) omit it.
func (db *DB) WithRecursive(name string, q any) *CTE {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	return &CTE{name: name, query: e, recursive: true}
}

// Columns sets an explicit column list for the CTE: name (a, b) AS (...).
func (cte *CTE) Columns(cols ...string) *CTE {
	cte.cols = append(cte.cols, cols...)
	return cte
}

// Ref returns a table reference usable in FROM/JOIN clauses of the query that
// declares this CTE.
func (cte *CTE) Ref() *Table { return T(cte.name) }

// Materialized renders AS MATERIALIZED (...). Native on PostgreSQL and SQLite;
// other dialects return *UnsupportedError (FeatureCTEMaterialized).
func (cte *CTE) Materialized() *CTE {
	v := true
	cte.materialized = &v
	return cte
}

// NotMaterialized renders AS NOT MATERIALIZED (...). Native on PostgreSQL and
// SQLite; other dialects return *UnsupportedError.
func (cte *CTE) NotMaterialized() *CTE {
	v := false
	cte.materialized = &v
	return cte
}

// Name returns the CTE name.
func (cte *CTE) Name() string { return cte.name }

// SearchDepthFirst adds SEARCH DEPTH FIRST BY cols SET setCol (PostgreSQL 14+,
// Oracle; FeatureCTESearch). byCols and setCol are quoted identifiers.
func (cte *CTE) SearchDepthFirst(byCols []string, setCol string) *CTE {
	cte.searchOrder = "DEPTH"
	cte.searchBy = append([]string(nil), byCols...)
	cte.searchSet = setCol
	return cte
}

// SearchBreadthFirst adds SEARCH BREADTH FIRST BY cols SET setCol.
func (cte *CTE) SearchBreadthFirst(byCols []string, setCol string) *CTE {
	cte.searchOrder = "BREADTH"
	cte.searchBy = append([]string(nil), byCols...)
	cte.searchSet = setCol
	return cte
}

// Cycle adds CYCLE cols SET setCol TO to DEFAULT def (PostgreSQL 14+, Oracle;
// FeatureCTECycle). to and def are code-level literal values; PostgreSQL also
// requires CycleUsing for the path column.
func (cte *CTE) Cycle(byCols []string, setCol string, to, def any) *CTE {
	cte.cycleBy = append([]string(nil), byCols...)
	cte.cycleSet = setCol
	cte.cycleTo = to
	cte.cycleDefault = def
	return cte
}

// CycleUsing adds USING pathCol to CYCLE (required on PostgreSQL; Oracle has no
// USING form and rejects it).
func (cte *CTE) CycleUsing(pathCol string) *CTE {
	cte.cycleUsing = pathCol
	return cte
}

func (cte *CTE) writeSQL(c *ctx) {
	c.ident(cte.name)
	if len(cte.cols) > 0 {
		c.write(" (")
		for i, col := range cte.cols {
			if i > 0 {
				c.write(", ")
			}
			c.ident(col)
		}
		c.writeByte(')')
	}
	if cte.materialized != nil {
		if !c.d.Supports(FeatureCTEMaterialized) {
			c.unsupported(FeatureCTEMaterialized)
			return
		}
		if *cte.materialized {
			c.write(" AS MATERIALIZED (")
		} else {
			c.write(" AS NOT MATERIALIZED (")
		}
	} else {
		c.write(" AS (")
	}
	cte.query.writeSQL(c)
	c.writeByte(')')
	if c.err != nil {
		return
	}
	if cte.searchOrder != "" {
		if !c.d.Supports(FeatureCTESearch) {
			c.unsupported(FeatureCTESearch)
			return
		}
		if len(cte.searchBy) == 0 || cte.searchSet == "" {
			c.fail(errors.New("squill: CTE Search requires BY columns and a SET column"))
			return
		}
		c.write(" SEARCH ")
		c.write(cte.searchOrder)
		c.write(" FIRST BY ")
		writeIdentList(c, cte.searchBy)
		c.write(" SET ")
		c.ident(cte.searchSet)
	}
	if len(cte.cycleBy) > 0 {
		requiresUsing := false
		if s, ok := c.d.(cycleClauser); ok {
			requiresUsing = s.cycleRequiresUsing()
		}
		if cte.cycleUsing != "" {
			if !requiresUsing || !c.d.Supports(FeatureCTECycleUsing) {
				c.unsupported(FeatureCTECycleUsing)
				return
			}
		} else {
			if requiresUsing {
				// PostgreSQL's CYCLE form always takes USING, so the plain
				// form is unsupported on that profile.
				c.unsupported(FeatureCTECycle)
				return
			}
			if !c.d.Supports(FeatureCTECycle) {
				c.unsupported(FeatureCTECycle)
				return
			}
		}
		if cte.cycleSet == "" || cte.cycleTo == nil || cte.cycleDefault == nil {
			c.fail(errors.New("squill: CTE Cycle requires a SET column, To value and Default value"))
			return
		}
		c.write(" CYCLE ")
		writeIdentList(c, cte.cycleBy)
		c.write(" SET ")
		c.ident(cte.cycleSet)
		c.write(" TO ")
		writeDefaultValue(c, cte.cycleTo)
		c.write(" DEFAULT ")
		writeDefaultValue(c, cte.cycleDefault)
		if cte.cycleUsing != "" {
			c.write(" USING ")
			c.ident(cte.cycleUsing)
		}
	}
}

func writeWith(c *ctx, ctes []*CTE) {
	if len(ctes) == 0 {
		return
	}
	recursive := false
	for _, cte := range ctes {
		if cte.recursive {
			recursive = true
		}
	}
	c.write("WITH ")
	if recursive {
		if c.d.Support(FeatureRecursiveKW) == SupportNone {
			c.unsupported(FeatureRecursiveKW)
			return
		}
		if c.d.Supports(FeatureRecursiveKW) {
			c.write("RECURSIVE ")
		}
	}
	for i, cte := range ctes {
		if i > 0 {
			c.write(", ")
		}
		cte.writeSQL(c)
	}
	c.write(" ")
}
