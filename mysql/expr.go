package mysql

import "github.com/denisaditya0/squill"

// MySQL-specific expression helpers. Function-style helpers use squill.Func,
// so SQL-expression arguments render as expressions and plain values (paths,
// JSON text, patterns) are bound as parameters.

// JSONExtract renders JSON_EXTRACT(doc, path).
func JSONExtract(doc any, path string) squill.Value[any] {
	return squill.Func[any]("JSON_EXTRACT", doc, path)
}

// JSONUnquote renders JSON_UNQUOTE(v).
func JSONUnquote(v any) squill.Value[string] {
	return squill.Func[string]("JSON_UNQUOTE", v)
}

// JSONContains renders JSON_CONTAINS(doc, candidate).
func JSONContains(doc, candidate any) squill.Value[bool] {
	return squill.Func[bool]("JSON_CONTAINS", doc, candidate)
}

// JSONOverlaps renders JSON_OVERLAPS(a, b) (MySQL 8.0.17+).
func JSONOverlaps(a, b any) squill.Value[bool] {
	return squill.Func[bool]("JSON_OVERLAPS", a, b)
}

// JSONSet renders JSON_SET(doc, path, value).
func JSONSet(doc any, path string, value any) squill.Value[any] {
	return squill.Func[any]("JSON_SET", doc, path, value)
}

// RegexpMatch renders REGEXP_LIKE(v, pattern) with the pattern bound.
func RegexpMatch(v any, pattern string) squill.Value[bool] {
	return squill.Func[bool]("REGEXP_LIKE", v, pattern)
}
