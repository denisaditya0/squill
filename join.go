package squill

import "errors"

// Join clauses live here rather than in select.go so the SELECT writer stays
// focused on projection/grouping and the join algebra (ON / USING / NATURAL /
// CROSS / LATERAL) has one home. All methods append to SelectBuilder.joins;
// rendering always emits joins in call order between FROM and WHERE, regardless
// of when the methods were called.

type joinKind int

const (
	joinInner joinKind = iota
	joinLeft
	joinRight
	joinFull
	joinCross
)

type joinClause struct {
	kind    joinKind
	natural bool
	target  Expr
	on      Expr     // may be nil
	using   []string // non-nil when USING(...) was requested
}

func (s *SelectBuilder) addJoin(kind joinKind, target any, on ...any) *SelectBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	s.joins = append(s.joins, &joinClause{kind: kind, target: e, on: And(on...)})
	return s
}

// InnerJoin adds an INNER JOIN ... ON ... clause.
func (s *SelectBuilder) InnerJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinInner, target, on...)
}

// LeftJoin adds a LEFT JOIN ... ON ... clause.
func (s *SelectBuilder) LeftJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinLeft, target, on...)
}

// RightJoin adds a RIGHT JOIN ... ON ... clause.
func (s *SelectBuilder) RightJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinRight, target, on...)
}

// FullJoin adds a FULL OUTER JOIN ... ON ... clause.
func (s *SelectBuilder) FullJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinFull, target, on...)
}

// CrossJoin adds a CROSS JOIN target clause.
func (s *SelectBuilder) CrossJoin(target any) *SelectBuilder {
	return s.addJoin(joinCross, target)
}

func (s *SelectBuilder) addJoinUsing(kind joinKind, target any, cols ...string) *SelectBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	using := make([]string, len(cols))
	copy(using, cols)
	s.joins = append(s.joins, &joinClause{kind: kind, target: e, using: using})
	return s
}

func (s *SelectBuilder) addNaturalJoin(kind joinKind, target any) *SelectBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	s.joins = append(s.joins, &joinClause{kind: kind, natural: true, target: e})
	return s
}

// InnerJoinUsing adds INNER JOIN target USING (cols...). Column names are
// quoted identifiers; USING requires at least one column at ToSQL time.
func (s *SelectBuilder) InnerJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinInner, target, cols...)
}

// LeftJoinUsing adds LEFT JOIN target USING (cols...).
func (s *SelectBuilder) LeftJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinLeft, target, cols...)
}

// RightJoinUsing adds RIGHT JOIN target USING (cols...) (dialect support as
// RightJoin: FeatureRightJoin).
func (s *SelectBuilder) RightJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinRight, target, cols...)
}

// FullJoinUsing adds FULL OUTER JOIN target USING (cols...) (dialect support as
// FullJoin: FeatureFullJoin).
func (s *SelectBuilder) FullJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinFull, target, cols...)
}

// NaturalJoin adds NATURAL INNER JOIN target (joins on all same-named columns;
// no ON/USING clause is emitted). Supported by all built-in dialects.
func (s *SelectBuilder) NaturalJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinInner, target)
}

// NaturalLeftJoin adds NATURAL LEFT JOIN target.
func (s *SelectBuilder) NaturalLeftJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinLeft, target)
}

// NaturalRightJoin adds NATURAL RIGHT JOIN target (FeatureRightJoin).
func (s *SelectBuilder) NaturalRightJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinRight, target)
}

// NaturalFullJoin adds NATURAL FULL OUTER JOIN target (FeatureFullJoin).
func (s *SelectBuilder) NaturalFullJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinFull, target)
}

func (s *SelectBuilder) writeJoin(c *ctx, j *joinClause) {
	if j.natural {
		c.write(" NATURAL ")
	} else {
		c.writeByte(' ')
	}
	switch j.kind {
	case joinInner:
		c.write("INNER JOIN ")
	case joinLeft:
		c.write("LEFT JOIN ")
	case joinRight:
		if !c.d.Supports(FeatureRightJoin) {
			c.unsupported(FeatureRightJoin)
			return
		}
		c.write("RIGHT JOIN ")
	case joinFull:
		if !c.d.Supports(FeatureFullJoin) {
			c.unsupported(FeatureFullJoin)
			return
		}
		c.write("FULL OUTER JOIN ")
	case joinCross:
		c.write("CROSS JOIN ")
	}
	j.target.writeSQL(c)
	if j.on != nil {
		c.write(" ON ")
		j.on.writeSQL(c)
	}
	if j.using != nil {
		if len(j.using) == 0 {
			c.fail(errors.New("squill: JOIN ... USING requires at least one column"))
			return
		}
		c.write(" USING (")
		writeIdentList(c, j.using)
		c.writeByte(')')
	}
}
