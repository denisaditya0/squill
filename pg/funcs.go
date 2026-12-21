package pg

import (
	"time"

	"github.com/denisaditya0/squill"
)

// Now returns PostgreSQL's transaction start timestamp: now().
func Now() squill.Value[time.Time] {
	return squill.Func[time.Time]("now")
}
