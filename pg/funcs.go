package pg

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns PostgreSQL's transaction start timestamp: now().
func Now() squill.Value[time.Time] {
	return squill.Func[time.Time]("now")
}

// Ago returns a timestamp n <unit> in the past: (now() - INTERVAL '35' MINUTE).
// The count is inlined (uint64, injection-safe) and the unit must be one of the
// squill.Interval* constants. Compare a column with it directly:
//
//	updatedAt.LtExpr(pg.Ago(35, squill.IntervalMinute))
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	return squill.NewValue[time.Time](squill.Op(Now(), "-", squill.IntervalValue(n, unit)))
}
