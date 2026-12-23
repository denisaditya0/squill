package pg

import (
	"errors"

	"github.com/denisaditya0/squill"
)

// JSONBArrayElementsText renders jsonb_array_elements_text(v), PostgreSQL's
// set-returning function that expands a JSONB array into text elements (use it
// in a projection or relation position as the query shape requires). Other
// engines expose JSON elements with different shapes (SQLite json_each,
// MySQL/Oracle JSON_TABLE), so it stays dialect-only.
func JSONBArrayElementsText(v any) squill.Value[string] {
	return squill.NewValue[string](own("pg.JSONBArrayElementsText", squill.Func[string]("jsonb_array_elements_text", v)))
}

// Concat renders PostgreSQL's concat(vals...), which ignores NULL arguments.
// It is deliberately dialect-only: MySQL CONCAT propagates NULL, Oracle CONCAT
// takes only two arguments and propagates NULL, and SQLite has no portable
// equivalent. At least one value is required; non-Expr arguments are bound.
func Concat(vals ...any) squill.Value[string] {
	if len(vals) == 0 {
		return squill.NewValue[string](squill.Err(errors.New("pg.Concat requires at least one value")))
	}
	return squill.NewValue[string](own("pg.Concat", squill.Func[string]("concat", vals...)))
}

// GenRandomUUID renders CAST(gen_random_uuid() AS text) (PostgreSQL 13+): a
// random UUID as text for transports and columns that store UUIDs as strings.
// It stays dialect-only because other engines' generators differ in format and
// version semantics (MySQL UUID(), Oracle SYS_GUID() without hyphens, SQLite
// uuid() extensions).
func GenRandomUUID() squill.Value[string] {
	return squill.NewValue[string](own("pg.GenRandomUUID",
		squill.Cast[string](squill.Func[any]("gen_random_uuid"), "text")))
}
