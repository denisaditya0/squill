package sqimport

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/schema"
)

// tables maps aliases/names in scope to *squill.Table.
type tables map[string]*squill.Table

// expr converts a parsed expression into a squill.Expr.
func (b *builder) expr(e schema.Expr, t tables) (squill.Expr, error) {
	switch v := e.(type) {
	case schema.LiteralExpr:
		switch v.Kind {
		case "null":
			return squill.Raw("NULL"), nil
		case "string":
			return squill.Val(v.Text), nil
		case "number":
			if i, err := strconv.ParseInt(v.Text, 10, 64); err == nil {
				return squill.Val(i), nil
			}
			f, err := strconv.ParseFloat(v.Text, 64)
			if err != nil {
				return squill.Raw(v.Text), nil
			}
			return squill.Val(f), nil
		case "bool":
			return squill.Val(v.Text == "true"), nil
		case "identifier":
			if t != nil {
				for _, tbl := range t {
					return tbl.Col(v.Text), nil
				}
			}
			return squill.C(v.Text), nil
		}
		return nil, fmt.Errorf("sqimport: unknown literal kind %q", v.Kind)
	case schema.ParamExpr:
		return squill.Param[any](nil), nil
	case schema.ColumnExpr:
		if v.Table != "" {
			if tbl, ok := t[v.Table]; ok {
				return tbl.Col(v.Name), nil
			}
			return squill.T(v.Table).Col(v.Name), nil
		}
		if t != nil {
			for _, tbl := range t {
				return tbl.Col(v.Name), nil
			}
		}
		return squill.C(v.Name), nil
	case schema.BinaryExpr:
		l, err := b.expr(v.Left, t)
		if err != nil {
			return nil, err
		}
		r, err := b.expr(v.Right, t)
		if err != nil {
			return nil, err
		}
		op := v.Op
		switch strings.ToUpper(op) {
		case "=":
			if vr, ok := eqValue(l, r); ok {
				return vr, nil
			}
		case "<>":
			if vr, ok := neValue(l, r); ok {
				return vr, nil
			}
		case ">":
			if vr, ok := gtValue(l, r); ok {
				return vr, nil
			}
		case ">=":
			if vr, ok := geValue(l, r); ok {
				return vr, nil
			}
		case "<":
			if vr, ok := ltValue(l, r); ok {
				return vr, nil
			}
		case "<=":
			if vr, ok := leValue(l, r); ok {
				return vr, nil
			}
		}
		return squill.Op(l, op, r), nil
	case schema.UnaryExpr:
		o, err := b.expr(v.Operand, t)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(v.Op, "NOT") {
			return squill.Not(o), nil
		}
		if v.Op == "-" {
			return squill.Op(squill.Val(int64(0)), "-", o), nil
		}
		return o, nil
	case schema.FuncExpr:
		args := make([]any, 0, len(v.Args)+boolToInt(v.Star))
		for _, a := range v.Args {
			ea, err := b.expr(a, t)
			if err != nil {
				return nil, err
			}
			args = append(args, ea)
		}
		if v.Star {
			args = append(args, squill.Raw("*"))
		}
		return squill.Func[any](v.Name, args...), nil
	case schema.CastExpr:
		vv, err := b.expr(v.Val, t)
		if err != nil {
			return nil, err
		}
		return squill.Cast[any](vv, v.Type), nil
	case schema.SubqueryExpr:
		sub, err := b.stmt(v.Query)
		if err != nil {
			return nil, err
		}
		return squill.Subquery(sub, "sqlb_w"), nil
	case schema.InExpr:
		l, err := b.expr(v.Left, t)
		if err != nil {
			return nil, err
		}
		if v.Subquery != nil {
			sub, err := b.stmt(v.Subquery)
			if err != nil {
				return nil, err
			}
			if v.Negated {
				return squill.Op(l, "NOT IN", squill.Subquery(sub, "sqlb_w")), nil
			}
			return sqInQuery(l, squill.Subquery(sub, "sqlb_w")), nil
		}
		vals := make([]any, 0, len(v.Right))
		for _, it := range v.Right {
			ea, err := b.expr(it, t)
			if err != nil {
				return nil, err
			}
			vals = append(vals, ea)
		}
		lv := squill.NewValue[any](l)
		if v.Negated {
			return lv.NotIn(vals...), nil
		}
		return lv.In(vals...), nil
	case schema.BetweenExpr:
		l, err := b.expr(v.Left, t)
		if err != nil {
			return nil, err
		}
		lo, err := b.expr(v.Low, t)
		if err != nil {
			return nil, err
		}
		hi, err := b.expr(v.High, t)
		if err != nil {
			return nil, err
		}
		lv := squill.NewValue[any](l)
		if v.Negated {
			return lv.NotBetween(lo, hi), nil
		}
		return lv.Between(lo, hi), nil
	case schema.IsExpr:
		l, err := b.expr(v.Left, t)
		if err != nil {
			return nil, err
		}
		lv := squill.NewValue[any](l)
		switch strings.ToUpper(v.What) {
		case "NULL":
			if v.Negated {
				return lv.IsNotNull(), nil
			}
			return lv.IsNull(), nil
		}
		return l, nil
	case schema.CaseExpr:
		c := squill.NewCase[any](nil)
		for _, w := range v.Whens {
			cond, err := b.expr(w.Cond, t)
			if err != nil {
				return nil, err
			}
			res, err := b.expr(w.Val, t)
			if err != nil {
				return nil, err
			}
			c = c.When(cond, res)
		}
		if v.Else != nil {
			el, err := b.expr(v.Else, t)
			if err != nil {
				return nil, err
			}
			c = c.Else(el)
		}
		return c, nil
	case schema.ArrayExpr:
		args := make([]any, 0, len(v.Items))
		for _, it := range v.Items {
			ea, err := b.expr(it, t)
			if err != nil {
				return nil, err
			}
			args = append(args, ea)
		}
		return squill.Func[any]("ARRAY", args...), nil
	case schema.ExtractExpr:
		vv, err := b.expr(v.Val, t)
		if err != nil {
			return nil, err
		}
		return squill.Extract(squill.ExtractField(v.Field), vv), nil
	}
	return nil, fmt.Errorf("sqimport: unsupported expression type %T", e)
}

// helpers for typed comparisons.
func eqValue(l, r squill.Expr) (squill.Expr, bool) {
	if lv, ok := l.(squill.Value[any]); ok {
		if rv, ok := r.(squill.Value[any]); ok {
			_ = rv
		}
		return lv.Eq(r), true
	}
	return nil, false
}
func neValue(l, r squill.Expr) (squill.Expr, bool) {
	if lv, ok := l.(squill.Value[any]); ok {
		return lv.Ne(r), true
	}
	return nil, false
}
func gtValue(l, r squill.Expr) (squill.Expr, bool) {
	if lv, ok := l.(squill.Value[any]); ok {
		return lv.Gt(r), true
	}
	return nil, false
}
func geValue(l, r squill.Expr) (squill.Expr, bool) {
	if lv, ok := l.(squill.Value[any]); ok {
		return lv.Gte(r), true
	}
	return nil, false
}
func ltValue(l, r squill.Expr) (squill.Expr, bool) {
	if lv, ok := l.(squill.Value[any]); ok {
		return lv.Lt(r), true
	}
	return nil, false
}
func leValue(l, r squill.Expr) (squill.Expr, bool) {
	if lv, ok := l.(squill.Value[any]); ok {
		return lv.Lte(r), true
	}
	return nil, false
}

// In helper.
func sqIn(l squill.Expr, vals []any, neg bool) squill.Expr {
	lv := squill.NewValue[any](l)
	if neg {
		return lv.NotIn(vals...)
	}
	return lv.In(vals...)
}

func sqInQuery(l squill.Expr, sub squill.Expr) squill.Expr {
	lv := squill.NewValue[any](l)
	return lv.InQuery(sub)
}

func sqBetween(l, lo, hi squill.Expr, neg bool) squill.Expr {
	lv := squill.NewValue[any](l)
	if neg {
		return lv.NotBetween(lo, hi)
	}
	return lv.Between(lo, hi)
}

func sqIsNull(l squill.Expr) squill.Expr {
	return squill.NewValue[any](l).IsNull()
}
func sqIsNotNull(l squill.Expr) squill.Expr {
	return squill.NewValue[any](l).IsNotNull()
}
func sqIsTrue(l squill.Expr, neg bool) squill.Expr {
	b := squill.IsTrue(squill.NewValue[bool](l))
	if neg {
		return squill.Not(b)
	}
	return b
}

// numberLiteral returns the numeric value of a LiteralExpr.
func numberLiteral(e schema.Expr) (int64, bool) {
	if v, ok := e.(schema.LiteralExpr); ok && v.Kind == "number" {
		if i, err := strconv.ParseInt(v.Text, 10, 64); err == nil {
			return i, true
		}
	}
	return 0, false
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// NotInQuery helper (squill has no NotInQuery; fall back to Op).
func sqNotInQuery(l squill.Expr, sub squill.Statement) squill.Expr {
	return squill.Op(l, "NOT IN", squill.Subquery(sub, "sqlb_w"))
}

// uint extracts a uint64 from a literal expression.
func (b *builder) uint(e schema.Expr) (uint64, error) {
	if v, ok := e.(schema.LiteralExpr); ok && v.Kind == "number" {
		n, err := strconv.ParseUint(v.Text, 10, 64)
		if err == nil {
			return n, nil
		}
	}
	return 0, fmt.Errorf("sqimport: expected unsigned integer, got %T", e)
}
