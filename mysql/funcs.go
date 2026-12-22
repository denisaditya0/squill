package mysql

import (
	"strconv"
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns the current session date/time: NOW().
func Now() squill.Value[time.Time] {
	return squill.Func[time.Time]("NOW")
}

// Ago returns a timestamp n <unit> in the past: (NOW() - INTERVAL 35 MINUTE).
// MySQL's interval literal takes no quotes and no bind, so the count is inlined
// (uint64, injection-safe) exactly as jOOQ does; the unit must be one of the
// squill.Interval* constants.
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	if !mysqlIntervalUnit[unit] {
		// Fail closed at render: IntervalValue reports the unsupported-interval
		// error for MySQL instead of emitting a bogus unit.
		return squill.NewValue[time.Time](squill.IntervalValue(n, unit))
	}
	return squill.NewValue[time.Time](squill.Op(Now(), "-",
		squill.Raw("INTERVAL "+strconv.FormatUint(n, 10)+" "+string(unit))))
}

// mysqlIntervalUnit accepts the units MySQL's INTERVAL syntax understands.
var mysqlIntervalUnit = map[squill.IntervalUnit]bool{
	squill.IntervalYear: true, squill.IntervalMonth: true, squill.IntervalDay: true,
	squill.IntervalHour: true, squill.IntervalMinute: true, squill.IntervalSecond: true,
}
