package mysql

import "github.com/denisaditya0/squill"

// MySQL JSON function helpers. Function-style helpers use squill.Func, so
// SQL-expression arguments render as expressions and plain values (paths, JSON
// text, patterns) are bound as parameters.

// JSONExtract renders JSON_EXTRACT(doc, path).
func JSONExtract(doc any, path string) squill.Value[any] {
	return squill.NewValue[any](own("mysql.JSONExtract", squill.Func[any]("JSON_EXTRACT", doc, path)))
}

// JSONUnquote renders JSON_UNQUOTE(v).
func JSONUnquote(v any) squill.Value[string] {
	return squill.NewValue[string](own("mysql.JSONUnquote", squill.Func[string]("JSON_UNQUOTE", v)))
}

// JSONContains renders JSON_CONTAINS(doc, candidate).
func JSONContains(doc, candidate any) squill.Value[bool] {
	return squill.NewValue[bool](own("mysql.JSONContains", squill.Func[bool]("JSON_CONTAINS", doc, candidate)))
}

// JSONOverlaps renders JSON_OVERLAPS(a, b) (MySQL 8.0.17+).
func JSONOverlaps(a, b any) squill.Value[bool] {
	return squill.NewValue[bool](own("mysql.JSONOverlaps", squill.Func[bool]("JSON_OVERLAPS", a, b)))
}

// JSONSet renders JSON_SET(doc, path, value).
func JSONSet(doc any, path string, value any) squill.Value[any] {
	return squill.NewValue[any](own("mysql.JSONSet", squill.Func[any]("JSON_SET", doc, path, value)))
}
