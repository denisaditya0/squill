package pg

import (
	"time"

	"github.com/denisaditya0/squill"
)

// PostgreSQL clocks and interval shorthand. The clock choice is a semantic
// decision: now() is the transaction start, so use SubInterval with an explicit
// anchor where a long transaction must see time move.

// Now returns PostgreSQL's transaction start timestamp: now().
func Now() squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("pg.Now", squill.Func[time.Time]("now")))
}

// ClockTimestamp returns the actual wall clock: clock_timestamp(). Use it for a
// reclaim window that must move during a long transaction, where now() stays
// frozen at the transaction start.
func ClockTimestamp() squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("pg.ClockTimestamp", squill.Func[time.Time]("clock_timestamp")))
}

// StatementTimestamp returns the start of the current statement:
// statement_timestamp(). It advances between statements in one transaction.
func StatementTimestamp() squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("pg.StatementTimestamp", squill.Func[time.Time]("statement_timestamp")))
}

// LocalTimestamp returns LOCALTIMESTAMP: the transaction start without a time
// zone.
func LocalTimestamp() squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("pg.LocalTimestamp", squill.Keyword[time.Time]("LOCALTIMESTAMP")))
}

// Ago returns a timestamp n <unit> in the past from the transaction start:
// (now() - INTERVAL '35' MINUTE). now() is frozen for the whole transaction, so
// a long-running reclaim loop should anchor explicitly instead:
//
//	updatedAt.LtExpr(squill.SubInterval(pg.ClockTimestamp(), 35, squill.IntervalMinute))
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("pg.Ago", squill.SubInterval(Now(), n, unit)))
}
