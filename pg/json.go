package pg

import "github.com/denisaditya0/squill"

// PostgreSQL JSON/JSONB helpers built on squill.Op. Document operands accept
// any value squill.Op accepts; text keys/paths are bound parameters with
// explicit ::text/::text[] casts so PostgreSQL can resolve the jsonb operator
// overloads.

// JSONGet renders (doc -> key) returning jsonb; key is bound as text.
func JSONGet(doc any, key string) squill.Value[any] {
	return squill.NewValue[any](own("pg.JSONGet", squill.Op(doc, "->", squill.RawValue[any]("?::text", key))))
}

// JSONGetText renders (doc ->> key) returning text; key is bound as text.
func JSONGetText(doc any, key string) squill.Value[string] {
	return squill.NewValue[string](own("pg.JSONGetText", squill.Op(doc, "->>", squill.RawValue[any]("?::text", key))))
}

// JSONGetIdx renders (doc -> idx) for a JSON array index; idx is bound as
// integer.
func JSONGetIdx(doc any, idx int) squill.Value[any] {
	return squill.NewValue[any](own("pg.JSONGetIdx", squill.Op(doc, "->", squill.RawValue[any]("?::integer", idx))))
}

// JSONPathGet renders (doc #> path) with a PostgreSQL text[] path written in
// array-literal form, e.g. "{a,b}"; path is bound as ::text[].
func JSONPathGet(doc any, path string) squill.Value[any] {
	return squill.NewValue[any](own("pg.JSONPathGet", squill.Op(doc, "#>", squill.RawValue[any]("?::text[]", path))))
}

// JSONPathGetText renders (doc #>> path) returning text; path is bound as
// ::text[].
func JSONPathGetText(doc any, path string) squill.Value[string] {
	return squill.NewValue[string](own("pg.JSONPathGetText", squill.Op(doc, "#>>", squill.RawValue[any]("?::text[]", path))))
}

// JSONContains renders (doc @> candidate). Non-Expr candidates are bound as
// jsonb (pass a JSON string such as `{"a":1}`); pass Raw/RawValue/Field for an
// SQL expression.
func JSONContains(doc, candidate any) squill.Value[bool] {
	rhs := candidate
	if _, ok := candidate.(squill.Expr); !ok {
		rhs = squill.RawValue[any]("?::jsonb", candidate)
	}
	return squill.NewValue[bool](own("pg.JSONContains", squill.Op(doc, "@>", rhs)))
}

// JSONPathExists renders (doc ? key): whether the top-level JSON object has
// the key (jsonb ? text operator); key is bound as text. Note the operator is
// a literal `?`, not a bind placeholder.
func JSONPathExists(doc any, key string) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.JSONPathExists", squill.Op(doc, "?", squill.RawValue[any]("?::text", key))))
}
