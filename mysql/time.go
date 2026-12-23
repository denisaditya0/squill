package mysql

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns the current session date/time: NOW(). MySQL's clock is the
// statement, not the transaction.
func Now() squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("mysql.Now", squill.Func[time.Time]("NOW")))
}

// Ago returns a timestamp n <unit> in the past from NOW():
// (NOW() - INTERVAL 35 MINUTE). MySQL's interval has no quotes and no bind, so
// the count is inlined (uint64, injection-safe) exactly as jOOQ does.
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("mysql.Ago", squill.SubInterval(Now(), n, unit)))
}
