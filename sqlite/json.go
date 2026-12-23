package sqlite

import "github.com/denisaditya0/squill"

// SQLite JSON1 expression helpers (built into modern SQLite). Paths and values
// are bound as parameters through squill.Func.

// JSONExtract renders json_extract(v, path).
func JSONExtract(v any, path string) squill.Value[any] {
	return squill.NewValue[any](own("sqlite.JSONExtract", squill.Func[any]("json_extract", v, path)))
}

// JSONSet renders json_set(v, path, value).
func JSONSet(v any, path string, value any) squill.Value[any] {
	return squill.NewValue[any](own("sqlite.JSONSet", squill.Func[any]("json_set", v, path, value)))
}

// JSONType renders json_type(v[, path]); pass a single argument for the root
// type.
func JSONType(v any, path ...string) squill.Value[string] {
	args := []any{v}
	for _, p := range path {
		args = append(args, p)
	}
	return squill.NewValue[string](own("sqlite.JSONType", squill.Func[string]("json_type", args...)))
}

// JSONValid renders json_valid(v) (1/0).
func JSONValid(v any) squill.Value[bool] {
	return squill.NewValue[bool](own("sqlite.JSONValid", squill.Func[bool]("json_valid", v)))
}
