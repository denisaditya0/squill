package sqlite

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns the current UTC date/time keyword: CURRENT_TIMESTAMP.
// The value is SQLite's text timestamp; use a driver/scan target that parses
// it when scanning into time.Time.
func Now() squill.Value[time.Time] {
	return squill.Keyword[time.Time]("CURRENT_TIMESTAMP")
}
