package pg

import "github.com/denisaditya0/squill"

// PostgreSQL array operators. Both sides are PostgreSQL array expressions
// (columns, Raw or another helper), never a Go slice: a slice value belongs in
// pg.AnyOf or Field.In.

// ArrayContains renders (a @> b): the left array contains the right one.
func ArrayContains(a, b any) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.ArrayContains", squill.Op(a, "@>", b)))
}

// ArrayContainedBy renders (a <@ b): the left array is contained by the right.
func ArrayContainedBy(a, b any) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.ArrayContainedBy", squill.Op(a, "<@", b)))
}

// ArrayOverlaps renders (a && b): the arrays share at least one element.
func ArrayOverlaps(a, b any) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.ArrayOverlaps", squill.Op(a, "&&", b)))
}
