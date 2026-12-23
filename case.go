package squill

import "errors"

type whenClause struct {
	cond   Expr
	result Expr
}

// Case is a typed CASE expression. It embeds Value[T], so the result can be
// used anywhere a typed value is accepted:
//
//	NewCase[int64](nil).When(UsersActive.Eq(true), int64(1)).Else(int64(0)).Gt(int64(0))
//
// With a nil operand it is a searched CASE (WHEN <condition> THEN ...). With an
// operand it is a simple CASE (CASE <operand> WHEN <value> THEN ...).
//
// Predicates/ordering (Eq, Gt, In, ...) work directly on *Case because it
// embeds Value[T]. When a helper takes Value[T] (Sum, Add, Lower, ...), pass
// the embedded value explicitly: Sum(c.Value).
type Case[T any] struct {
	Value[T]
	operand Expr
	whens   []whenClause
	elseVal Expr
	hasElse bool
}

// NewCase starts a CASE expression whose result type is T. Pass nil for a
// searched CASE, or a value/expression operand for a simple CASE.
func NewCase[T any](operand any) *Case[T] {
	c := &Case[T]{}
	if operand != nil {
		c.operand = toExpr(operand)
	}
	c.Value = NewValue[T](c)
	return c
}

// When adds a WHEN branch. For searched CASE cond is a predicate Expr; for
// simple CASE cond is the value compared with the operand. Non-Expr arguments
// are bound as parameters; Expr arguments are rendered as SQL expressions.
func (c *Case[T]) When(cond any, result any) *Case[T] {
	c.whens = append(c.whens, whenClause{
		cond:   toValueExpr(cond),
		result: toValueExpr(result),
	})
	return c
}

// Else sets the ELSE branch; non-Expr values are bound as parameters.
func (c *Case[T]) Else(v any) *Case[T] {
	c.elseVal = toValueExpr(v)
	c.hasElse = true
	return c
}

// ElseNull sets ELSE NULL as a literal, with no bound parameter. Use it where a
// bound nil would be rejected or an extra parameter is unwanted:
//
//	NewCase[float64](nil).When(cond, secs).ElseNull()
func (c *Case[T]) ElseNull() *Case[T] {
	c.elseVal = nullExpr{}
	c.hasElse = true
	return c
}

func (c *Case[T]) writeSQL(ctx *ctx) {
	if len(c.whens) == 0 {
		ctx.fail(errors.New("squill: Case requires at least one When"))
		return
	}
	ctx.write("CASE")
	if c.operand != nil {
		ctx.writeByte(' ')
		c.operand.writeSQL(ctx)
	}
	for _, w := range c.whens {
		ctx.write(" WHEN ")
		w.cond.writeSQL(ctx)
		ctx.write(" THEN ")
		w.result.writeSQL(ctx)
	}
	if c.hasElse {
		ctx.write(" ELSE ")
		c.elseVal.writeSQL(ctx)
	}
	ctx.write(" END")
}
