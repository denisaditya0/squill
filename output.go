package squill

import "errors"

// outputRefExpr renders an unqualified, dialect-quoted identifier for a
// select-list alias. It never re-emits the aliased expression.
type outputRefExpr struct{ alias string }

func (e outputRefExpr) writeSQL(c *ctx) { c.ident(e.alias) }

// Output[T] is a typed handle for a select-list alias created by AsOutput. It
// embeds Value[T] as a reference to the output column (the quoted alias), so
// predicates and ordering compose with it, while Projection() renders the
// aliased expression for the inner SELECT.
//
// The zero value (not built with AsOutput) fails closed at ToSQL.
type Output[T any] struct {
	Value[T]
	projection Expr
	alias      string
}

// AsOutput aliases a projection and returns a typed handle to its output
// column:
//
//	total := squill.AsOutput[int64](squill.Sum(ordersTotal).Value, "total")
//	inner := db.Select(ordersUserID, total.Projection()).From(orders).GroupBy(ordersUserID)
//	d := squill.SubqueryAs(inner, "d")
//	db.Select(d.Field[int64]("user_id")).From(d).
//	    Where(total.Gt(int64(10))).OrderBy(squill.Desc(total))
//
// Projection() renders `x AS "alias"` (the same SQL as As(x, alias)). The
// Output value itself is an **identifier reference** to the output column
// (quoted "alias"), so it replaces the hand-declared
// NewUnqualifiedField[any]("last_seen") for a typed outer Where/OrderBy on a
// single-source derived read, and works in the same SELECT's ORDER BY. The
// alias is a code-level identifier (quoted per dialect, never user input); an
// empty alias fails closed.
//
// Rules and caveats:
//   - Output never expands to the expression: Select(total) renders "total";
//     pass total.Projection() for the aliased expression.
//   - WHERE/HAVING cannot resolve a select alias on servers that reject it; the
//     outer-query use above works because the alias is a column of the derived
//     table. In the same SELECT, use Projection()'s underlying expression in
//     WHERE/HAVING.
//   - GROUP BY: PostgreSQL resolves an unqualified name to an input column
//     before an output alias, so GroupBy(total) where the alias shares a column
//     name (e.g. "service") groups the raw column rather than the aliased
//     expression. Group by the expression, or use a distinct alias. Output
//     stays a plain identifier reference and is never rewritten to the
//     expression.
//   - A multi-source outer query makes an unqualified output reference
//     ambiguous, exactly like NewUnqualifiedField; use SubqueryAs(...).Field[T]
//     or CTE.Field[T] for scoped reads.
func AsOutput[T any](x any, alias string) Output[T] {
	if alias == "" {
		err := errors.New("squill: AsOutput requires a non-empty alias")
		return Output[T]{
			Value:      NewValue[T](Err(err)),
			projection: Err(err),
		}
	}
	return Output[T]{
		Value:      NewValue[T](outputRefExpr{alias: alias}),
		projection: As(x, alias),
		alias:      alias,
	}
}

// Projection returns the select-list item `x AS "alias"`.
func (o Output[T]) Projection() Expr {
	if o.projection == nil {
		return Err(errors.New("squill: Output has no projection; create it with AsOutput"))
	}
	return o.projection
}

// Alias returns the output column alias ("" for the zero value).
func (o Output[T]) Alias() string { return o.alias }

// Name returns the output column alias, matching Value's column-name
// accessor (it is the name predicates and ORDER BY reference).
func (o Output[T]) Name() string { return o.alias }
