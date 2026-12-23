package squill

import (
	"errors"
	"fmt"
	"time"
)

// DateUnit is a code-constant truncation unit for DateTrunc.
type DateUnit string

// Truncation units accepted by DateTrunc.
const (
	DateYear    DateUnit = "year"
	DateQuarter DateUnit = "quarter"
	DateMonth   DateUnit = "month"
	DateWeek    DateUnit = "week"
	DateDay     DateUnit = "day"
	DateHour    DateUnit = "hour"
	DateMinute  DateUnit = "minute"
	DateSecond  DateUnit = "second"
)

var pgDateTruncUnits = map[DateUnit]string{
	DateYear:    "year",
	DateQuarter: "quarter",
	DateMonth:   "month",
	DateWeek:    "week",
	DateDay:     "day",
	DateHour:    "hour",
	DateMinute:  "minute",
	DateSecond:  "second",
}

// Least returns the smallest of vals, ignoring NULL arguments (the PostgreSQL
// LEAST contract; the result is NULL only when every argument is NULL). It
// requires at least two values; fewer fails closed at ToSQL.
//
// The matrix is deliberately strict about the NULL rule: PostgreSQL LEAST is
// native, while MySQL and Oracle LEAST return NULL when any argument is NULL
// and SQLite has no LEAST (scalar MIN propagates NULL), so those cells return
// *UnsupportedFunctionError with a gap entry instead of silently changing
// semantics. A custom dialect may declare Native with a Name when its engine
// follows the ignore-NULL contract.
func Least[T any](vals ...Value[T]) Value[T] {
	if len(vals) < 2 {
		return NewValue[T](Err(errors.New("squill: Least requires at least two values")))
	}
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return semanticCall[T](FunctionLeast, args...)
}

// DateTrunc truncates v to unit using the PostgreSQL date_trunc semantics:
// weeks start on Monday (ISO 8601), and the result keeps v's timestamp type.
//
// It is a core semantic helper with a code-constant DateUnit enum, not a name
// alias. PostgreSQL is native for every unit; Oracle TRUNC(datetime, fmt)
// returns DATE and uses format models, MySQL and SQLite have no equivalent, so
// those cells are SupportNone with gap entries. The unit grammar is
// dialect-specific, so a custom dialect cannot declare it with a bare Name.
func DateTrunc(unit DateUnit, v Value[time.Time]) Value[time.Time] {
	if _, ok := pgDateTruncUnits[unit]; !ok {
		return NewValue[time.Time](Err(fmt.Errorf("squill: DateTrunc: unknown unit %q", unit)))
	}
	return NewValue[time.Time](funcCall{fn: FunctionDateTrunc, args: []Expr{v}, unit: unit})
}

func writeDateTruncPG(c *ctx, call funcCall) {
	unit, ok := pgDateTruncUnits[call.unit]
	if !ok {
		c.fail(fmt.Errorf("squill: DateTrunc: unknown unit %q", call.unit))
		return
	}
	if len(call.args) != 1 || call.args[0] == nil {
		c.fail(errors.New("squill: DateTrunc: missing value"))
		return
	}
	c.write("date_trunc('")
	c.write(unit)
	c.write("', ")
	call.args[0].writeSQL(c)
	c.writeByte(')')
}
