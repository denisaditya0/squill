package pg

import "github.com/denisaditya0/squill"

// ToChar formats v (a timestamp, number or expression) with a PostgreSQL
// to_char format pattern. The pattern is bound as a parameter like any other
// value, so it is not SQL text and needs no allowlist; the format grammar
// itself is PostgreSQL-only (other engines spell it DATE_FORMAT / strftime).
func ToChar(v any, format string) squill.Value[string] {
	return squill.NewValue[string](own("pg.ToChar", squill.Func[string]("to_char", v, format)))
}
