package oracle

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns Oracle's timestamp with time zone: SYSTIMESTAMP. It is a niladic
// keyword, so it renders without parentheses.
func Now() squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("oracle.Now", squill.Keyword[time.Time]("SYSTIMESTAMP")))
}

// Ago returns a timestamp n <unit> in the past from SYSTIMESTAMP:
// (SYSTIMESTAMP - INTERVAL '35' MINUTE). Oracle has no interval * number for a
// bound count, so the count is inlined; use SubInterval with another anchor if
// the window should start elsewhere.
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("oracle.Ago", squill.SubInterval(Now(), n, unit)))
}
