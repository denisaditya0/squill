package squill

import (
	"errors"
	"fmt"
)

var comparisonOps = map[string]bool{
	"=": true, "<>": true, "!=": true, "<": true, "<=": true, ">": true, ">=": true,
}

type quantifiedExpr struct {
	lhs        Expr
	op         string
	quantifier string
	q          Expr
}

func (e quantifiedExpr) writeSQL(c *ctx) {
	if !c.d.Supports(FeatureQuantified) {
		c.unsupported(FeatureQuantified)
		return
	}
	if !comparisonOps[e.op] {
		c.fail(fmt.Errorf("squill: invalid comparison operator %q", e.op))
		return
	}
	if e.q == nil {
		c.fail(errors.New("squill: quantified comparison requires a subquery"))
		return
	}
	e.lhs.writeSQL(c)
	c.writeByte(' ')
	c.write(e.op)
	c.writeByte(' ')
	c.write(e.quantifier)
	c.write(" (")
	writeSubquerySQL(c, e.q)
	c.writeByte(')')
}

// Any renders v <op> ANY (subquery), e.g. Any(OrdersTotal, ">", sub).
// op must be one of =, <>, !=, <, <=, >, >=. Native on PostgreSQL, MySQL and
// Oracle; SQLite returns *UnsupportedError (FeatureQuantified).
func Any[T any](v Value[T], op string, q Expr) Expr {
	return quantifiedExpr{lhs: v, op: op, quantifier: "ANY", q: q}
}

// All renders v <op> ALL (subquery). See Any for operator/dialect notes.
func All[T any](v Value[T], op string, q Expr) Expr {
	return quantifiedExpr{lhs: v, op: op, quantifier: "ALL", q: q}
}

// Some renders v <op> SOME (subquery); SOME is a synonym for ANY.
func Some[T any](v Value[T], op string, q Expr) Expr {
	return quantifiedExpr{lhs: v, op: op, quantifier: "SOME", q: q}
}

// RowValue is a parenthesised tuple of expressions, e.g. (a, b).
type RowValue struct {
	exprs []Expr
}

// Row builds a column/expression tuple. Strings are raw SQL expressions (like
// Select arguments); use RowVals for bound literal values.
func Row(exprs ...any) RowValue {
	r := RowValue{exprs: make([]Expr, len(exprs))}
	for i, e := range exprs {
		r.exprs[i] = exprOrInvalid(e)
	}
	return r
}

// RowVals builds a tuple from values. Non-Expr values are bound as parameters;
// Expr values are rendered as expressions.
func RowVals(vals ...any) RowValue {
	r := RowValue{exprs: make([]Expr, len(vals))}
	for i, v := range vals {
		r.exprs[i] = toValueExpr(v)
	}
	return r
}

func (r RowValue) writeSQL(c *ctx) {
	if !c.d.Supports(FeatureRowValues) {
		c.unsupported(FeatureRowValues)
		return
	}
	if len(r.exprs) == 0 {
		c.fail(errors.New("squill: Row requires at least one expression"))
		return
	}
	c.writeByte('(')
	writeExprList(c, r.exprs)
	c.writeByte(')')
}

// Eq renders row = other row.
func (r RowValue) Eq(o RowValue) Expr { return binaryExpr{r, " = ", o} }

// Ne renders row <> other row.
func (r RowValue) Ne(o RowValue) Expr { return binaryExpr{r, " <> ", o} }

// Lt renders row < other row.
func (r RowValue) Lt(o RowValue) Expr { return binaryExpr{r, " < ", o} }

// Lte renders row <= other row.
func (r RowValue) Lte(o RowValue) Expr { return binaryExpr{r, " <= ", o} }

// Gt renders row > other row.
func (r RowValue) Gt(o RowValue) Expr { return binaryExpr{r, " > ", o} }

// Gte renders row >= other row.
func (r RowValue) Gte(o RowValue) Expr { return binaryExpr{r, " >= ", o} }

// In renders row IN ((...), (...)). With no tuples it renders 1 = 0 (always
// false), matching Value.In. Dialect support follows FeatureRowValues
// (PostgreSQL, MySQL, SQLite; Oracle unsupported).
func (r RowValue) In(rows ...RowValue) Expr {
	if len(rows) == 0 {
		return rawExpr{s: "1 = 0"}
	}
	return rowInExpr{lhs: r, rows: rows}
}

// NotIn renders row NOT IN ((...), (...)). With no tuples it renders 1 = 1.
func (r RowValue) NotIn(rows ...RowValue) Expr {
	if len(rows) == 0 {
		return rawExpr{s: "1 = 1"}
	}
	return rowInExpr{lhs: r, rows: rows, not: true}
}

// InQuery renders row IN (subquery) for a multi-column subquery.
func (r RowValue) InQuery(q Expr) Expr { return rowInExpr{lhs: r, q: q} }

// NotInQuery renders row NOT IN (subquery).
func (r RowValue) NotInQuery(q Expr) Expr { return rowInExpr{lhs: r, q: q, not: true} }

type rowInExpr struct {
	lhs  RowValue
	rows []RowValue
	q    Expr
	not  bool
}

func (e rowInExpr) writeSQL(c *ctx) {
	e.lhs.writeSQL(c)
	if c.err != nil {
		return
	}
	if e.q != nil {
		if e.not {
			c.write(" NOT IN (")
		} else {
			c.write(" IN (")
		}
		writeSubquerySQL(c, e.q)
		c.writeByte(')')
		return
	}
	if len(e.rows) == 0 {
		c.fail(errors.New("squill: RowValue.InQuery requires a non-nil subquery"))
		return
	}
	if e.not {
		c.write(" NOT IN (")
	} else {
		c.write(" IN (")
	}
	for i, row := range e.rows {
		if i > 0 {
			c.write(", ")
		}
		if len(row.exprs) != len(e.lhs.exprs) {
			c.fail(fmt.Errorf("squill: tuple IN rows must have the same number of expressions (lhs has %d, row %d has %d)", len(e.lhs.exprs), i+1, len(row.exprs)))
			return
		}
		row.writeSQL(c)
		if c.err != nil {
			return
		}
	}
	c.writeByte(')')
}
