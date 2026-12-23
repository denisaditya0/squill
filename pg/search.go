package pg

import "github.com/denisaditya0/squill"

// TextSearchMatch renders (doc @@ query). Non-Expr queries are bound as
// tsquery (tsquery text syntax such as "fat & rat"); pass Raw/Field for an
// expression.
func TextSearchMatch(doc, query any) squill.Value[bool] {
	rhs := query
	if _, ok := query.(squill.Expr); !ok {
		rhs = squill.RawValue[any]("?::tsquery", query)
	}
	return squill.NewValue[bool](own("pg.TextSearchMatch", squill.Op(doc, "@@", rhs)))
}
