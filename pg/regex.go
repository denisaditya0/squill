package pg

import "github.com/denisaditya0/squill"

// PostgreSQL regular-expression operators. Patterns are bound and cast to text.

// RegexMatch renders the PostgreSQL regex operator (v ~ pattern); pattern is
// bound and cast to text. RegexIMatch is the case-insensitive ~* variant and
// RegexNotMatch/RegexNotIMatch are the negated !~ / !~* forms.
func RegexMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.RegexMatch", squill.Op(v, "~", squill.RawValue[any]("?::text", pattern))))
}

// RegexIMatch renders (v ~* pattern) (case-insensitive match).
func RegexIMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.RegexIMatch", squill.Op(v, "~*", squill.RawValue[any]("?::text", pattern))))
}

// RegexNotMatch renders (v !~ pattern).
func RegexNotMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.RegexNotMatch", squill.Op(v, "!~", squill.RawValue[any]("?::text", pattern))))
}

// RegexNotIMatch renders (v !~* pattern).
func RegexNotIMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](own("pg.RegexNotIMatch", squill.Op(v, "!~*", squill.RawValue[any]("?::text", pattern))))
}
