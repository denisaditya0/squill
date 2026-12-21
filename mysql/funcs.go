package mysql

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns the current session date/time: NOW().
func Now() squill.Value[time.Time] {
	return squill.Func[time.Time]("NOW")
}
