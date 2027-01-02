package sqimport

import (
	"fmt"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/schema"
)

// insertStmt converts a parsed INSERT into an InsertBuilder.
func (b *builder) insertStmt(s *schema.InsertStmt) (*squill.InsertBuilder, error) {
	db := b.db()
	t := squill.T(s.Table)
	var q *squill.InsertBuilder

	if s.OrReplace {
		q = db.ReplaceInto(t)
	} else if s.Ignore {
		q = db.InsertInto(t).Ignore()
	} else {
		q = db.InsertInto(t)
	}
	if len(s.Columns) > 0 {
		q = q.Columns(s.Columns...)
	}
	if s.Select != nil {
		sub, err := b.stmt(s.Select)
		if err != nil {
			return nil, err
		}
		q = q.FromSelect(sub)
	} else {
		for _, row := range s.Rows {
			vals := make([]any, 0, len(row))
			for _, ce := range row {
				v, err := b.expr(ce, nil)
				if err != nil {
					return nil, err
				}
				vals = append(vals, v)
			}
			q = q.Values(vals...)
		}
	}
	if len(s.Returning) > 0 {
		rets := make([]any, 0, len(s.Returning))
		for _, re := range s.Returning {
			v, err := b.expr(re, nil)
			if err != nil {
				return nil, err
			}
			rets = append(rets, v)
		}
		q = q.Returning(rets...)
	}
	if c := s.Conflict; c != nil {
		switch c.Action {
		case "DO NOTHING":
			u := q.OnConflict(c.Target...)
			q = u.DoNothing()
		case "DO UPDATE":
			assigns := make([]squill.Assignment, 0, len(c.Assignments))
			for _, a := range c.Assignments {
				v, err := b.expr(a.Value, nil)
				if err != nil {
					return nil, err
				}
				assigns = append(assigns, squill.Assign(a.Column, v))
			}
			u := q.OnConflict(c.Target...)
			q = u.DoUpdateSet(assigns...)
			if c.Where != nil {
				w, err := b.expr(c.Where, nil)
				if err != nil {
					return nil, err
				}
				q = q.Where(w)
			}
		case "DUPLICATE KEY":
			// MySQL ON DUPLICATE KEY UPDATE.
			assigns := make([]squill.Assignment, 0, len(c.Assignments))
			for _, a := range c.Assignments {
				v, err := b.expr(a.Value, nil)
				if err != nil {
					return nil, err
				}
				assigns = append(assigns, squill.Assign(a.Column, v))
			}
			u := q.OnConflict()
			q = u.DoUpdateSet(assigns...)
		default:
			return nil, fmt.Errorf("sqimport: unsupported conflict action %q", c.Action)
		}
	}
	return q, nil
}

// updateStmt converts a parsed UPDATE into an UpdateBuilder.
func (b *builder) updateStmt(s *schema.UpdateStmt) (*squill.UpdateBuilder, error) {
	db := b.db()
	t := squill.T(s.Table)
	if s.Alias != "" {
		t = t.As(s.Alias)
	}
	q := db.Update(t)
	for _, a := range s.Sets {
		v, err := b.expr(a.Value, nil)
		if err != nil {
			return nil, err
		}
		q = q.Set(a.Column, v)
	}
	for _, fi := range s.From {
		q = q.From(b.table(fi))
	}
	if s.Where != nil {
		w, err := b.expr(s.Where, nil)
		if err != nil {
			return nil, err
		}
		q = q.Where(w)
	}
	if len(s.Returning) > 0 {
		rets := make([]any, 0, len(s.Returning))
		for _, re := range s.Returning {
			v, err := b.expr(re, nil)
			if err != nil {
				return nil, err
			}
			rets = append(rets, v)
		}
		q = q.Returning(rets...)
	}
	return q, nil
}

// deleteStmt converts a parsed DELETE into a DeleteBuilder.
func (b *builder) deleteStmt(s *schema.DeleteStmt) (*squill.DeleteBuilder, error) {
	db := b.db()
	t := squill.T(s.Table)
	if s.Alias != "" {
		t = t.As(s.Alias)
	}
	q := db.DeleteFrom(t)
	for _, fi := range s.Using {
		q = q.Using(b.table(fi))
	}
	if s.Where != nil {
		w, err := b.expr(s.Where, nil)
		if err != nil {
			return nil, err
		}
		q = q.Where(w)
	}
	if len(s.Returning) > 0 {
		rets := make([]any, 0, len(s.Returning))
		for _, re := range s.Returning {
			v, err := b.expr(re, nil)
			if err != nil {
				return nil, err
			}
			rets = append(rets, v)
		}
		q = q.Returning(rets...)
	}
	return q, nil
}
