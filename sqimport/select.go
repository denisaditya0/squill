package sqimport

import (
	"fmt"
	"strings"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/schema"
)

// stmt converts a parsed statement into a squill Statement.
func (b *builder) stmt(s schema.SQLStmt) (squill.Statement, error) {
	switch st := s.(type) {
	case *schema.SelectStmt:
		return b.selectStmt(st)
	case *schema.InsertStmt:
		return b.insertStmt(st)
	case schema.InsertStmt:
		return b.insertStmt(&st)
	case *schema.UpdateStmt:
		return b.updateStmt(st)
	case schema.UpdateStmt:
		return b.updateStmt(&st)
	case *schema.DeleteStmt:
		return b.deleteStmt(st)
	case schema.DeleteStmt:
		return b.deleteStmt(&st)
	case *schema.ValuesStmt:
		return nil, fmt.Errorf("sqimport: standalone VALUES is not a squill Statement")
	case schema.ValuesStmt:
		return nil, fmt.Errorf("sqimport: standalone VALUES is not a squill Statement")
	default:
		return nil, fmt.Errorf("sqimport: unsupported statement kind %T", s)
	}
}

// selectStmt converts a parsed SELECT into a SelectBuilder.
func (b *builder) selectStmt(s *schema.SelectStmt) (*squill.SelectBuilder, error) {
	db := b.db()
	var q *squill.SelectBuilder
	var err error

	// Projections (needed before Select call); star handled via SelectFrom.
	star := len(s.Projections) == 0
	for _, p := range s.Projections {
		if p.Star {
			star = true
		}
	}

	if star && len(s.From) > 0 && !s.Distinct && len(s.DistinctOn) == 0 {
		// SELECT * FROM first-table; extra FROM items become cross joins.
		q = db.SelectFrom(b.table(s.From[0]))
		for _, fi := range s.From[1:] {
			q = q.From(b.table(fi))
		}
	} else {
		cols := make([]any, 0, len(s.Projections))
		for _, p := range s.Projections {
			if p.Star {
				// t.* or *: express as Raw to keep the star verbatim.
				if p.Table != "" {
					cols = append(cols, squill.Raw(p.Table+".*"))
				} else {
					cols = append(cols, squill.Raw("*"))
				}
				continue
			}
			e, eErr := b.expr(p.Expr, nil)
			if eErr != nil {
				return nil, eErr
			}
			if p.Alias != "" {
				cols = append(cols, squill.As(e, p.Alias))
			} else {
				cols = append(cols, e)
			}
		}
		q = db.Select(cols...)
		for _, fi := range s.From {
			q = q.From(b.table(fi))
		}
	}

	if s.Distinct {
		q = q.Distinct()
	}
	if len(s.DistinctOn) > 0 {
		dOn := make([]any, 0, len(s.DistinctOn))
		for _, e := range s.DistinctOn {
			ge, eErr := b.expr(e, nil)
			if eErr != nil {
				return nil, eErr
			}
			dOn = append(dOn, ge)
		}
		q = q.DistinctOn(dOn...)
	}

	// JOINs.
	for _, j := range s.Joins {
		target := b.table(j.Target)
		switch j.Kind {
		case "INNER":
			q = b.joinOn(q.InnerJoin, target, j)
		case "LEFT":
			q = b.joinOn(q.LeftJoin, target, j)
		case "RIGHT":
			q = b.joinOn(q.RightJoin, target, j)
		case "FULL":
			q = b.joinOn(q.FullJoin, target, j)
		case "CROSS":
			q = q.CrossJoin(target)
		case "NATURAL":
			q = q.NaturalJoin(target)
		case "NATURAL LEFT":
			q = q.NaturalLeftJoin(target)
		case "NATURAL RIGHT":
			q = q.NaturalRightJoin(target)
		case "NATURAL FULL":
			q = q.NaturalFullJoin(target)
		default:
			return nil, fmt.Errorf("sqimport: unsupported join kind %q", j.Kind)
		}
	}

	if s.Where != nil {
		w, eErr := b.expr(s.Where, nil)
		if eErr != nil {
			return nil, eErr
		}
		q = q.Where(w)
	}
	if len(s.GroupBy) > 0 {
		g := make([]any, 0, len(s.GroupBy))
		for _, e := range s.GroupBy {
			ge, eErr := b.expr(e, nil)
			if eErr != nil {
				return nil, eErr
			}
			g = append(g, ge)
		}
		q = q.GroupBy(g...)
	}
	if s.Having != nil {
		h, eErr := b.expr(s.Having, nil)
		if eErr != nil {
			return nil, eErr
		}
		q = q.Having(h)
	}
	if len(s.Order) > 0 {
		terms := make([]any, 0, len(s.Order))
		for _, o := range s.Order {
			oe, eErr := b.expr(o.Expr, nil)
			if eErr != nil {
				return nil, eErr
			}
			switch {
			case o.Desc && o.Nulls == "FIRST":
				terms = append(terms, squill.Desc(oe))
			case o.Desc && o.Nulls == "LAST":
				terms = append(terms, squill.Desc(oe))
			case o.Desc:
				terms = append(terms, squill.Desc(oe))
			case o.Nulls == "FIRST":
				terms = append(terms, squill.Asc(oe))
			case o.Nulls == "LAST":
				terms = append(terms, squill.Asc(oe))
			default:
				terms = append(terms, squill.Asc(oe))
			}
		}
		q = q.OrderBy(terms...)
	}
	if s.Limit != nil {
		n, eErr := b.uint(s.Limit)
		if eErr != nil {
			return nil, fmt.Errorf("sqimport: LIMIT: %w", eErr)
		}
		q = q.Limit(n)
	}
	if s.Offset != nil {
		n, eErr := b.uint(s.Offset)
		if eErr != nil {
			return nil, fmt.Errorf("sqimport: OFFSET: %w", eErr)
		}
		q = q.Offset(n)
	}
	switch s.Locking {
	case "":
	case "FOR UPDATE":
		q = q.ForUpdate()
	case "FOR SHARE":
		q = q.ForShare()
	default:
		return nil, fmt.Errorf("sqimport: unsupported locking clause %q", s.Locking)
	}
	switch s.LockingWait {
	case "":
	case "SKIP LOCKED":
		q = q.SkipLocked()
	case "NOWAIT":
		q = q.NoWait()
	default:
		return nil, fmt.Errorf("sqimport: unsupported locking wait %q", s.LockingWait)
	}

	if len(s.With) > 0 {
		ctes, eErr := b.ctes(s.With)
		if eErr != nil {
			return nil, eErr
		}
		q = q.With(ctes...)
	}
	_ = err
	return q, nil
}

// joinOn applies an inner/left/right/full join with its ON condition.
func (b *builder) joinOn(fn func(any, ...any) *squill.SelectBuilder, target *squill.Table, j schema.JoinClause) *squill.SelectBuilder {
	if j.On != nil {
		on, err := b.expr(j.On, nil)
		if err == nil {
			return fn(target, on)
		}
	}
	if len(j.Using) > 0 {
		return fn(squill.Raw(tableNameOf(j.Target)), squill.Raw(strings.Join(j.Using, ", ")))
	}
	return fn(target)
}

// ctes converts WITH clauses to CTE nodes.
func (b *builder) ctes(ws []schema.WithClause) ([]*squill.CTE, error) {
	ctes := make([]*squill.CTE, 0, len(ws))
	for _, w := range ws {
		sub, err := b.stmt(w.Query)
		if err != nil {
			return nil, err
		}
		ctes = append(ctes, b.db().With(w.Name, sub))
	}
	return ctes, nil
}

func tableNameOf(fi schema.FromItem) string {
	if fi.Alias != "" {
		return fi.Table + " " + fi.Alias
	}
	return fi.Table
}

// table converts a FROM item to a *Table (subqueries unsupported here).
func (b *builder) table(fi schema.FromItem) *squill.Table {
	t := squill.T(fi.Table)
	if fi.Alias != "" {
		t = t.As(fi.Alias)
	}
	return t
}
