package squill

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
	if recursive && c.d.Supports(FeatureRecursiveKW) {
		c.write("RECURSIVE ")
	}
	for i, cte := range ctes {
		if i > 0 {
			c.write(", ")
		}
		cte.writeSQL(c)
	}
	c.write(" ")
}
