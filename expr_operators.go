package squill

import (
	"errors"
	"fmt"
	"time"
)

// ---------- COLLATE ----------

type collateExpr struct {
	v    Expr
	name string
}

func (e collateExpr) writeSQL(c *ctx) {
	if e.name == "" {
		c.fail(errors.New("squill: Collate requires a collation name"))
		return
	}
	if !c.d.Supports(FeatureCollate) {
		c.unsupported(FeatureCollate)
		return
	}
	c.writeByte('(')
	e.v.writeSQL(c)
	c.write(" COLLATE ")
	c.ident(e.name)
	c.writeByte(')')
}

// Collate applies a collation to an expression: (expr COLLATE "name"). The
// collation name is identifier-quoted per dialect (PostgreSQL "C", MySQL
// `utf8mb4_bin`, SQLite "NOCASE") and must be a code-level constant, never user
// input. Native on PostgreSQL, MySQL and SQLite; Oracle returns
// *UnsupportedError (FeatureCollate).
func Collate[T any](v Value[T], collation string) Value[T] {
	return NewValue[T](collateExpr{v: v, name: collation})
}

// ---------- AT TIME ZONE ----------

type atTimeZoneExpr struct {
	v    Expr
	zone string
}

func (e atTimeZoneExpr) writeSQL(c *ctx) {
	if e.zone == "" {
		c.fail(errors.New("squill: AtTimeZone requires a time zone"))
		return
	}
	if !c.d.Supports(FeatureAtTimeZone) {
		c.unsupported(FeatureAtTimeZone)
		return
	}
	c.writeByte('(')
	e.v.writeSQL(c)
	c.write(" AT TIME ZONE ")
	// The zone is a code constant; Oracle only accepts a literal here, so it is
	// written as an escaped SQL string rather than a bind parameter.
	writeSQLStringLiteral(c, e.zone)
	c.writeByte(')')
}

// AtTimeZone renders (expr AT TIME ZONE 'zone'), e.g.
// pg.Default.Select(AtTimeZone(OrdersCreatedAt, "UTC")). The zone must be a
// code-level constant (it is rendered as an escaped SQL literal). Native on
// PostgreSQL and Oracle; MySQL and SQLite return *UnsupportedError
// (FeatureAtTimeZone).
func AtTimeZone[T any](v Value[T], zone string) Value[time.Time] {
	return NewValue[time.Time](atTimeZoneExpr{v: v, zone: zone})
}

// ---------- EXTRACT ----------

// ExtractField is a SQL datetime field for Extract. Only the constants below are
// accepted; the field is a code-level token, never user input.
type ExtractField string

// Datetime fields accepted by Extract.
const (
	ExtractYear       ExtractField = "YEAR"
	ExtractMonth      ExtractField = "MONTH"
	ExtractDay        ExtractField = "DAY"
	ExtractHour       ExtractField = "HOUR"
	ExtractMinute     ExtractField = "MINUTE"
	ExtractSecond     ExtractField = "SECOND"
	ExtractQuarter    ExtractField = "QUARTER"
	ExtractWeek       ExtractField = "WEEK"
	ExtractDayOfYear  ExtractField = "DOY"
	ExtractDayOfWeek  ExtractField = "DOW"
	ExtractEpoch      ExtractField = "EPOCH"
	ExtractTimeZoneHr ExtractField = "TIMEZONE_HOUR"
	ExtractTimeZoneMn ExtractField = "TIMEZONE_MINUTE"
)

var extractFields = map[ExtractField]bool{
	ExtractYear: true, ExtractMonth: true, ExtractDay: true, ExtractHour: true,
	ExtractMinute: true, ExtractSecond: true, ExtractQuarter: true,
	ExtractWeek: true, ExtractDayOfYear: true, ExtractDayOfWeek: true,
	ExtractEpoch: true, ExtractTimeZoneHr: true, ExtractTimeZoneMn: true,
}

type extractExpr struct {
	field ExtractField
	v     Expr
}

func (e extractExpr) writeSQL(c *ctx) {
	if !extractFields[e.field] {
		c.fail(fmt.Errorf("squill: Extract: invalid field %q", string(e.field)))
		return
	}
	if !c.d.Supports(FeatureExtract) {
		c.unsupported(FeatureExtract)
		return
	}
	c.write("EXTRACT(")
	c.write(string(e.field))
	c.write(" FROM ")
	e.v.writeSQL(c)
	c.writeByte(')')
}

// Extract renders EXTRACT(field FROM expr), e.g. Extract(ExtractYear, CreatedAt).
// Native on PostgreSQL, MySQL and Oracle; SQLite returns *UnsupportedError
// (FeatureExtract).
func Extract(field ExtractField, v any) Value[float64] {
	return NewValue[float64](extractExpr{field: field, v: exprOrInvalid(v)})
}

// ---------- INTERVAL literals ----------

type intervalExpr struct {
	n    uint64
	unit IntervalUnit
}

func (e intervalExpr) writeSQL(c *ctx) {
	if !c.d.Supports(FeatureIntervalLiteral) {
		c.unsupported(FeatureIntervalLiteral)
		return
	}
	if !writeIntervalLiteral(c, e.n, e.unit) && c.err == nil {
		c.unsupported(FeatureIntervalLiteral)
	}
}

// IntervalValue renders an INTERVAL literal value: INTERVAL '1' DAY on
// PostgreSQL/Oracle, INTERVAL 1 DAY on MySQL (dialect data). The count is
// inlined as a uint64 and the unit must be one of the Interval* constants.
// Native on PostgreSQL and Oracle; MySQL (INTERVAL is not a value expression
// there) and SQLite return *UnsupportedError (FeatureIntervalLiteral).
func IntervalValue(n uint64, unit IntervalUnit) Value[any] {
	return NewValue[any](intervalExpr{n: n, unit: unit})
}

// subIntervalExpr renders (anchor - INTERVAL n UNIT). Unlike intervalExpr, the
// interval here sits inside date arithmetic, which MySQL accepts as infix
// syntax even though it has no standalone interval value.
type subIntervalExpr struct {
	anchor Expr
	n      uint64
	unit   IntervalUnit
}

func (e subIntervalExpr) writeSQL(c *ctx) {
	if e.anchor == nil {
		c.fail(errors.New("squill: SubInterval requires an anchor expression"))
		return
	}
	c.writeByte('(')
	e.anchor.writeSQL(c)
	c.write(" - ")
	if !writeIntervalLiteral(c, e.n, e.unit) && c.err == nil {
		c.unsupported(FeatureIntervalLiteral)
		return
	}
	c.writeByte(')')
}

// SubInterval subtracts an interval from an anchor timestamp:
//
//	squill.SubInterval(squillpg.ClockTimestamp(), 35, squill.IntervalMinute)
//	-- (clock_timestamp() - INTERVAL '35' MINUTE)
//
// The anchor is an expression, not a built-in "now": PostgreSQL's now() is the
// transaction start, while clock_timestamp() is the wall clock and
// statement_timestamp() the statement start, and a reclaim window usually wants
// one of those. The count is inlined (uint64, injection-safe) and the unit must
// be one of the Interval* constants; a dialect with no interval syntax (SQLite)
// returns *UnsupportedError (FeatureIntervalLiteral).
func SubInterval(anchor any, n uint64, unit IntervalUnit) Value[time.Time] {
	e := toExpr(anchor)
	if e == nil {
		e = invalidExpr{anchor}
	}
	return NewValue[time.Time](subIntervalExpr{anchor: e, n: n, unit: unit})
}

// ---------- unary and bitwise operators ----------

type unaryOpExpr struct {
	op      string
	v       Expr
	feature Feature
}

func (e unaryOpExpr) writeSQL(c *ctx) {
	if e.feature != "" && !c.d.Supports(e.feature) {
		c.unsupported(e.feature)
		return
	}
	c.writeByte('(')
	c.write(e.op)
	e.v.writeSQL(c)
	c.writeByte(')')
}

// Neg renders (-expr).
func Neg[T Number](v Value[T]) Value[T] {
	return NewValue[T](unaryOpExpr{op: "-", v: v})
}

// BitNot renders (~expr) (PostgreSQL, MySQL, SQLite; Oracle returns
// *UnsupportedError, FeatureBitwise).
func BitNot[T Number](v Value[T]) Value[T] {
	return NewValue[T](unaryOpExpr{op: "~", v: v, feature: FeatureBitwise})
}

type bitwiseExpr struct {
	op  string
	xor bool
	a   Expr
	b   Expr
}

func (e bitwiseExpr) writeSQL(c *ctx) {
	feature := FeatureBitwise
	op := e.op
	if e.xor {
		feature = FeatureBitwiseXor
		namer, ok := c.d.(bitXorNamer)
		if !ok || namer.bitXorOperator() == "" {
			c.unsupported(feature)
			return
		}
		op = namer.bitXorOperator()
	}
	if !c.d.Supports(feature) {
		c.unsupported(feature)
		return
	}
	c.writeByte('(')
	e.a.writeSQL(c)
	c.writeByte(' ')
	c.write(op)
	c.writeByte(' ')
	e.b.writeSQL(c)
	c.writeByte(')')
}

// BitAnd renders (a & b) (PostgreSQL, MySQL, SQLite; Oracle unsupported).
func BitAnd[T Number](a, b Value[T]) Value[T] {
	return NewValue[T](bitwiseExpr{op: "&", a: a, b: b})
}

// BitOr renders (a | b) (PostgreSQL, MySQL, SQLite; Oracle unsupported).
func BitOr[T Number](a, b Value[T]) Value[T] {
	return NewValue[T](bitwiseExpr{op: "|", a: a, b: b})
}

// BitXor renders the dialect's bitwise XOR: (a # b) on PostgreSQL, (a ^ b) on
// MySQL. SQLite and Oracle return *UnsupportedError (FeatureBitwiseXor).
func BitXor[T Number](a, b Value[T]) Value[T] {
	return NewValue[T](bitwiseExpr{xor: true, a: a, b: b})
}

// ShiftLeft renders (a << b) (PostgreSQL, MySQL, SQLite; Oracle unsupported).
func ShiftLeft[T Number](a, b Value[T]) Value[T] {
	return NewValue[T](bitwiseExpr{op: "<<", a: a, b: b})
}

// ShiftRight renders (a >> b) (PostgreSQL, MySQL, SQLite; Oracle unsupported).
func ShiftRight[T Number](a, b Value[T]) Value[T] {
	return NewValue[T](bitwiseExpr{op: ">>", a: a, b: b})
}
