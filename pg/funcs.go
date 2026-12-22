package pg

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns PostgreSQL's transaction start timestamp: now().
func Now() squill.Value[time.Time] {
	return squill.Func[time.Time]("now")
}

// ClockTimestamp returns the actual wall clock: clock_timestamp(). Use it for a
// reclaim window that must move during a long transaction, where now() stays
// frozen at the transaction start.
func ClockTimestamp() squill.Value[time.Time] {
	return squill.Func[time.Time]("clock_timestamp")
}

// StatementTimestamp returns the start of the current statement:
// statement_timestamp(). It advances between statements in one transaction.
func StatementTimestamp() squill.Value[time.Time] {
	return squill.Func[time.Time]("statement_timestamp")
}

// LocalTimestamp returns LOCALTIMESTAMP: the transaction start without a time
// zone.
func LocalTimestamp() squill.Value[time.Time] {
	return squill.Keyword[time.Time]("LOCALTIMESTAMP")
}

// Ago returns a timestamp n <unit> in the past from the transaction start:
// (now() - INTERVAL '35' MINUTE). now() is frozen for the whole transaction, so
// a long-running reclaim loop should anchor explicitly instead:
//
//	updatedAt.LtExpr(squill.SubInterval(pg.ClockTimestamp(), 35, squill.IntervalMinute))
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	return squill.SubInterval(Now(), n, unit)
}

// WasInserted reports whether the current row was INSERTed rather than UPDATEed
// by an upsert: (xmax = 0). Use it in RETURNING to split the two cases in one
// round trip:
//
//	db.InsertInto(t).Columns("host").Values(h).
//	    OnConflict("host").DoUpdate("host").
//	    Returning("host", squill.As(pg.WasInserted(), "is_insert"))
//
// xmax is PostgreSQL's deleting-transaction id; an inserted row has none, an
// updated row has the transaction that replaced the old version.
func WasInserted() squill.Value[bool] {
	return squill.NewValue[bool](squill.Op(squill.Raw("xmax"), "=", squill.Raw("0")))
}
