package oracle

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns the database server timestamp with time zone: SYSTIMESTAMP.
func Now() squill.Value[time.Time] {
	return squill.Keyword[time.Time]("SYSTIMESTAMP")
}

// Ago returns a timestamp n <unit> in the past: (SYSTIMESTAMP - INTERVAL '35'
// MINUTE). Oracle has no interval * number for a bound count, so the count is
// inlined; use Op(IntervalValue(1, unit), "*", ...) if the count is a variable.
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	return squill.NewValue[time.Time](squill.Op(Now(), "-", squill.IntervalValue(n, unit)))
}
