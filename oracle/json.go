package oracle

import (
	"strings"

	"github.com/denisaditya0/squill"
)

// Oracle JSON helpers. Oracle requires JSON_VALUE/JSON_QUERY paths to be
// literals (a bind variable fails with ORA-40454), so the path is inlined.

// jsonPathLiteral renders a JSON path as an Oracle string literal with single
// quotes doubled. The path must be a code-level constant, never user input.
func jsonPathLiteral(path string) string {
	return "'" + strings.ReplaceAll(path, "'", "''") + "'"
}

// JSONValue renders JSON_VALUE(doc, 'path') returning a SQL scalar (Oracle
// 12c+). The path is inlined as an Oracle string literal because Oracle
// requires a literal path (ORA-40454 for bind variables), so it must be a
// code-level constant, never user input; single quotes are doubled.
func JSONValue(doc any, path string) squill.Value[string] {
	return squill.NewValue[string](own("oracle.JSONValue", squill.Func[string]("JSON_VALUE", doc, squill.Raw(jsonPathLiteral(path)))))
}

// JSONQuery renders JSON_QUERY(doc, 'path') (Oracle 12c+). The path follows the
// same literal rule as JSONValue.
func JSONQuery(doc any, path string) squill.Value[any] {
	return squill.NewValue[any](own("oracle.JSONQuery", squill.Func[any]("JSON_QUERY", doc, squill.Raw(jsonPathLiteral(path)))))
}
