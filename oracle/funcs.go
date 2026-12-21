package oracle

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns the database server timestamp with time zone: SYSTIMESTAMP.
func Now() squill.Value[time.Time] {
	return squill.Keyword[time.Time]("SYSTIMESTAMP")
}
