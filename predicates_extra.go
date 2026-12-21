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
	e.q.writeSQL(c)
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
