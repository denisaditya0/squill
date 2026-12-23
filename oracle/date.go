package oracle

import (
	"errors"
	"time"

	"github.com/denisaditya0/squill"
)

// ToDate parses text or a bound value with an Oracle format model:
// TO_DATE(:1, 'YYYY-MM-DD'). Use it instead of Func with a hand-built format
// argument, because the model is inlined as a literal (Oracle can bind it, but
// db-rest's schema extractor rejects the bound form on this path) and the
// allowlist below is what keeps the literal safe.
//
// Accepted model characters: ASCII letters, digits, space, and - / : . , . An
// empty or otherwise unsafe model fails closed at render time.
func ToDate(v any, format string) squill.Value[time.Time] {
	if !ValidDateFormat(format) {
		return squill.NewValue[time.Time](squill.Err(
			errors.New("oracle.ToDate: format model must be non-empty and use only A-Z a-z 0-9 space - / : . , (got " + format + ")")))
	}
	return squill.NewValue[time.Time](own("oracle.ToDate", squill.Func[time.Time]("TO_DATE", v, squill.Raw("'"+format+"'"))))
}

// ValidDateFormat reports whether format is safe to inline as a TO_DATE model
// literal. It is exported so callers can validate config before building SQL.
func ValidDateFormat(format string) bool {
	if format == "" {
		return false
	}
	for i := 0; i < len(format); i++ {
		c := format[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == ' ', c == '-', c == '/', c == ':', c == '.', c == ',':
		default:
			return false
		}
	}
	return true
}
