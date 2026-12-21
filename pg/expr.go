package pg

import "github.com/denisaditya0/squill"

// PostgreSQL-specific expression helpers built on squill.Op. Document
// operands (any value accepted by squill.Op); text keys/paths/patterns are
// bound parameters with explicit ::text/::text[] casts so PostgreSQL can
// resolve the jsonb/tsquery operator overloads.

// JSONGet renders (doc -> key) returning jsonb; key is bound as text.
func JSONGet(doc any, key string) squill.Value[any] {
	return squill.NewValue[any](squill.Op(doc, "->", squill.RawValue[any]("?::text", key)))
}

// JSONGetText renders (doc ->> key) returning text; key is bound as text.
func JSONGetText(doc any, key string) squill.Value[string] {
	return squill.NewValue[string](squill.Op(doc, "->>", squill.RawValue[any]("?::text", key)))
}

// JSONGetIdx renders (doc -> idx) for a JSON array index; idx is bound as
// integer.
func JSONGetIdx(doc any, idx int) squill.Value[any] {
	return squill.NewValue[any](squill.Op(doc, "->", squill.RawValue[any]("?::integer", idx)))
}

// JSONPathGet renders (doc #> path) with a PostgreSQL text[] path written in
// array-literal form, e.g. "{a,b}"; path is bound as ::text[].
func JSONPathGet(doc any, path string) squill.Value[any] {
	return squill.NewValue[any](squill.Op(doc, "#>", squill.RawValue[any]("?::text[]", path)))
}

// JSONPathGetText renders (doc #>> path) returning text; path is bound as
// ::text[].
func JSONPathGetText(doc any, path string) squill.Value[string] {
	return squill.NewValue[string](squill.Op(doc, "#>>", squill.RawValue[any]("?::text[]", path)))
}

// JSONContains renders (doc @> candidate). Non-Expr candidates are bound as
// jsonb (pass a JSON string such as `{"a":1}`); pass Raw/RawValue/Field for an
// SQL expression.
func JSONContains(doc, candidate any) squill.Value[bool] {
	rhs := candidate
	if _, ok := candidate.(squill.Expr); !ok {
		rhs = squill.RawValue[any]("?::jsonb", candidate)
	}
	return squill.NewValue[bool](squill.Op(doc, "@>", rhs))
}

// JSONPathExists renders (doc ? key): whether the top-level JSON object has
// the key (jsonb ? text operator); key is bound as text. Note the operator is
// a literal `?`, not a bind placeholder.
func JSONPathExists(doc any, key string) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(doc, "?", squill.RawValue[any]("?::text", key)))
}

// RegexMatch renders the PostgreSQL regex operator (v ~ pattern); pattern is
// bound and cast to text. RegexIMatch is the case-insensitive ~* variant and
// RegexNotMatch/RegexNotIMatch are the negated !~ / !~* forms.
func RegexMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(v, "~", squill.RawValue[any]("?::text", pattern)))
}

// RegexIMatch renders (v ~* pattern) (case-insensitive match).
func RegexIMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(v, "~*", squill.RawValue[any]("?::text", pattern)))
}

// RegexNotMatch renders (v !~ pattern).
func RegexNotMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(v, "!~", squill.RawValue[any]("?::text", pattern)))
}

// RegexNotIMatch renders (v !~* pattern).
func RegexNotIMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(v, "!~*", squill.RawValue[any]("?::text", pattern)))
}

// TextSearchMatch renders (doc @@ query). Non-Expr queries are bound as
// tsquery (tsquery text syntax such as "fat & rat"); pass Raw/Field for an
// expression.
func TextSearchMatch(doc, query any) squill.Value[bool] {
	rhs := query
	if _, ok := query.(squill.Expr); !ok {
		rhs = squill.RawValue[any]("?::tsquery", query)
	}
	return squill.NewValue[bool](squill.Op(doc, "@@", rhs))
}

// ---------- array operators ----------

// ArrayContains renders (a @> b): the left array contains the right one.
// Both sides are PostgreSQL array expressions (columns or Raw).
func ArrayContains(a, b any) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(a, "@>", b))
}

// ArrayContainedBy renders (a <@ b): the left array is contained by the right.
func ArrayContainedBy(a, b any) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(a, "<@", b))
}

// ArrayOverlaps renders (a && b): the arrays share at least one element.
func ArrayOverlaps(a, b any) squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(a, "&&", b))
}
