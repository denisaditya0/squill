package oracle

import (
	"errors"

	"github.com/denisaditya0/squill"
)

// ToChar formats v with an Oracle format model: TO_CHAR(:1, 'YYYY-MM-DD').
// The format model is inlined as a literal through the same allowlist as
// ToDate (see ValidDateFormat), so an empty or unsafe model fails closed at
// render time. Use it instead of Func with a hand-built format argument: the
// format grammar is Oracle-only, so the helper is owned by this package.
func ToChar(v any, format string) squill.Value[string] {
	if !ValidDateFormat(format) {
		return squill.NewValue[string](squill.Err(
			errors.New("oracle.ToChar: format model must be non-empty and use only A-Z a-z 0-9 space - / : . , (got " + format + ")")))
	}
	return squill.NewValue[string](own("oracle.ToChar", squill.Func[string]("TO_CHAR", v, squill.Raw("'"+format+"'"))))
}
