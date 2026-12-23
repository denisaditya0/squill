package sqlite

import (
	"fmt"
	"time"

	"github.com/denisaditya0/squill"
)

// modifierWords maps an interval unit to the word SQLite's date/time modifiers
// use. Unknown units fail closed rather than rendering a modifier SQLite would
// ignore (an unrecognised modifier is silently a no-op in SQLite, which is the
// worst possible failure mode for a time window).
var modifierWords = map[squill.IntervalUnit]string{
	squill.IntervalYear:   "years",
	squill.IntervalMonth:  "months",
	squill.IntervalDay:    "days",
	squill.IntervalHour:   "hours",
	squill.IntervalMinute: "minutes",
	squill.IntervalSecond: "seconds",
}

// Now returns the current UTC date/time keyword: CURRENT_TIMESTAMP.
// The value is SQLite's text timestamp; use a driver/scan target that parses
// it when scanning into time.Time.
func Now() squill.Value[time.Time] {
	return squill.NewValue[time.Time](own("sqlite.Now", squill.Keyword[time.Time]("CURRENT_TIMESTAMP")))
}

// Ago returns a timestamp n <unit> in the past as SQLite expressions have to
// express it: datetime('now', '-35 minutes'). SQLite has no interval type and
// no bound interval, so the modifier is a literal string built from the count
// (uint64, injection-safe) and a fixed unit word.
//
//	updatedAt.LtExpr(sqlite.Ago(35, squill.IntervalMinute))
func Ago(n uint64, unit squill.IntervalUnit) squill.Value[time.Time] {
	word, ok := modifierWords[unit]
	if !ok {
		return squill.NewValue[time.Time](squill.Err(fmt.Errorf(
			"sqlite.Ago: interval unit %q is not one of YEAR/MONTH/DAY/HOUR/MINUTE/SECOND", unit)))
	}
	return squill.NewValue[time.Time](own("sqlite.Ago", squill.Func[time.Time]("datetime",
		squill.Raw("'now'"),
		squill.Raw(fmt.Sprintf("'-%d %s'", n, word)))))
}
