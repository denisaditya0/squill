package squill

// CTE is a common table expression created by DB.With / DB.WithRecursive.
//
//	active := db.With("active_users", db.Select(UsersID).From(Users).Where(UsersActive.Eq(true)))
//	q := db.Select(...).From(active.Ref()).With(active)
type CTE struct {
	name      string
	cols      []string
	query     Expr
	recursive bool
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
	c.write(" AS (")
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
