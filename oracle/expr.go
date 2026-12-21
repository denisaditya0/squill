package oracle

import (
	"strings"

	"github.com/denisaditya0/squill"
)

// jsonPathLiteral renders a JSON path as an Oracle string literal. Oracle
// requires JSON_VALUE/JSON_QUERY paths to be literals (a bind variable fails
// with ORA-40454), so the path is inlined with single quotes doubled. The path
// must be a code-level constant, never user input.
func jsonPathLiteral(path string) string {
	return "'" + strings.ReplaceAll(path, "'", "''") + "'"
}

// RegexpLike renders REGEXP_LIKE(v, pattern) with the pattern bound. On 11g
// REGEXP_LIKE is a condition, so use it in WHERE/HAVING rather than a SELECT
// projection.
func RegexpLike(v any, pattern string) squill.Value[bool] {
	return squill.Func[bool]("REGEXP_LIKE", v, pattern)
}

// JSONValue renders JSON_VALUE(doc, 'path') returning a SQL scalar (Oracle
// 12c+). The path is inlined as an Oracle string literal because Oracle
// requires a literal path (ORA-40454 for bind variables), so it must be a
// code-level constant, never user input; single quotes are doubled.
func JSONValue(doc any, path string) squill.Value[string] {
	return squill.Func[string]("JSON_VALUE", doc, squill.Raw(jsonPathLiteral(path)))
}

// JSONQuery renders JSON_QUERY(doc, 'path') (Oracle 12c+). The path follows the
// same literal rule as JSONValue.
func JSONQuery(doc any, path string) squill.Value[any] {
	return squill.Func[any]("JSON_QUERY", doc, squill.Raw(jsonPathLiteral(path)))
}
