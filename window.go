package squill

import (
	"errors"
	"fmt"
	"strconv"
)

// WindowOption configures an OVER (...) clause. Build options with
// PartitionBy, OrderBy, RowsBetween, RangeBetween and GroupsBetween.
type WindowOption interface {
	applyWindow(*windowSpec)
}

type windowOptionFunc func(*windowSpec)

func (f windowOptionFunc) applyWindow(w *windowSpec) { f(w) }

type windowSpec struct {
	partitionBy []Expr
	orderBy     []Expr
	frame       *frameClause
	exclude     frameExclude
	ref         string // reference to a named window: OVER w
}

func applyWindowOptions(w *windowSpec, opts []WindowOption) *windowSpec {
	if w == nil {
		w = &windowSpec{}
	}
	for _, o := range opts {
		if o != nil {
			o.applyWindow(w)
		}
	}
	return w
}

// PartitionBy adds PARTITION BY expressions to a window.
func PartitionBy(exprs ...any) WindowOption {
	return windowOptionFunc(func(w *windowSpec) {
		w.partitionBy = appendExprs(w.partitionBy, exprs...)
	})
}

// OrderBy adds ORDER BY terms to a window. Use Asc/Desc for direction; the
// NULLS FIRST/LAST modifiers on OrderTerm are honoured per dialect.
func OrderBy(terms ...any) WindowOption {
	return windowOptionFunc(func(w *windowSpec) {
		w.orderBy = appendExprs(w.orderBy, terms...)
	})
}

type frameBoundKind int

const (
	frameUnboundedPreceding frameBoundKind = iota
	framePreceding
	frameCurrentRow
	frameFollowing
	frameUnboundedFollowing
)

// FrameBound is a window-frame boundary such as UNBOUNDED PRECEDING or 3 FOLLOWING.
type FrameBound struct {
	kind frameBoundKind
	n    uint64
	unit IntervalUnit // non-empty for INTERVAL bounds (RANGE frames only)
}

// UnboundedPreceding is the UNBOUNDED PRECEDING frame boundary.
func UnboundedPreceding() FrameBound { return FrameBound{kind: frameUnboundedPreceding} }

// Preceding is the "<n> PRECEDING" frame boundary.
func Preceding(n uint64) FrameBound { return FrameBound{kind: framePreceding, n: n} }

// CurrentRow is the CURRENT ROW frame boundary.
func CurrentRow() FrameBound { return FrameBound{kind: frameCurrentRow} }

// Following is the "<n> FOLLOWING" frame boundary.
func Following(n uint64) FrameBound { return FrameBound{kind: frameFollowing, n: n} }

// UnboundedFollowing is the UNBOUNDED FOLLOWING frame boundary.
func UnboundedFollowing() FrameBound { return FrameBound{kind: frameUnboundedFollowing} }

func (b FrameBound) writeSQL(c *ctx) {
	switch b.kind {
	case frameUnboundedPreceding:
		c.write("UNBOUNDED PRECEDING")
		return
	case frameCurrentRow:
		c.write("CURRENT ROW")
		return
	case frameUnboundedFollowing:
		c.write("UNBOUNDED FOLLOWING")
		return
	}
	if b.unit != "" {
		if !writeIntervalLiteral(c, b.n, b.unit) && c.err == nil {
			c.unsupported(FeatureWindowRangeInterval)
		}
	} else {
		c.write(strconv.FormatUint(b.n, 10))
	}
	if b.kind == framePreceding {
		c.write(" PRECEDING")
	} else {
		c.write(" FOLLOWING")
	}
}

// IntervalUnit is a code-constant interval unit for RANGE frame bounds, such
// as RANGE BETWEEN INTERVAL '1' DAY PRECEDING AND CURRENT ROW.
type IntervalUnit string

// Interval units accepted in RANGE frame bounds.
const (
	IntervalYear   IntervalUnit = "YEAR"
	IntervalMonth  IntervalUnit = "MONTH"
	IntervalDay    IntervalUnit = "DAY"
	IntervalHour   IntervalUnit = "HOUR"
	IntervalMinute IntervalUnit = "MINUTE"
	IntervalSecond IntervalUnit = "SECOND"
)

var intervalUnits = map[IntervalUnit]bool{
	IntervalYear: true, IntervalMonth: true, IntervalDay: true,
	IntervalHour: true, IntervalMinute: true, IntervalSecond: true,
}

// PrecedingInterval is an INTERVAL n <unit> PRECEDING frame boundary for RANGE
// frames. n is always inlined (uint64, injection-safe); the unit must be one of
// the Interval* constants.
func PrecedingInterval(n uint64, unit IntervalUnit) FrameBound {
	return FrameBound{kind: framePreceding, n: n, unit: unit}
}

// FollowingInterval is an INTERVAL n <unit> FOLLOWING frame boundary for RANGE
// frames.
func FollowingInterval(n uint64, unit IntervalUnit) FrameBound {
	return FrameBound{kind: frameFollowing, n: n, unit: unit}
}

// writeIntervalLiteral writes INTERVAL n UNIT in the dialect's own syntax and
// reports whether the dialect has one at all: `INTERVAL '1' DAY` (PostgreSQL,
// Oracle) or `INTERVAL 1 DAY` (MySQL). A dialect with no interval syntax
// returns false so the caller can name the capability it needs.
func writeIntervalLiteral(c *ctx, n uint64, unit IntervalUnit) bool {
	if !intervalUnits[unit] {
		c.fail(fmt.Errorf("squill: interval unit %q is not one of YEAR/MONTH/DAY/HOUR/MINUTE/SECOND", unit))
		return false
	}
	style := intervalNone
	if st, ok := c.d.(intervalStyler); ok {
		style = st.intervalLiteralStyle()
	}
	switch style {
	case intervalStandard:
		c.write("INTERVAL '")
		c.write(strconv.FormatUint(n, 10))
		c.write("' ")
		c.write(string(unit))
	case intervalMySQLStyle:
		c.write("INTERVAL ")
		c.write(strconv.FormatUint(n, 10))
		c.writeByte(' ')
		c.write(string(unit))
	default:
		return false
	}
	return true
}

type frameClause struct {
	kind       string // ROWS, RANGE or GROUPS
	start, end FrameBound
}

func (f *frameClause) writeSQL(c *ctx) {
	if f.kind == "GROUPS" && !c.d.Supports(FeatureWindowFrameGroups) {
		c.unsupported(FeatureWindowFrameGroups)
		return
	}
	if f.start.unit != "" || f.end.unit != "" {
		if f.kind != "RANGE" {
			c.fail(errors.New("squill: INTERVAL frame bounds require RangeBetween"))
			return
		}
		if !c.d.Supports(FeatureWindowRangeInterval) {
			c.unsupported(FeatureWindowRangeInterval)
			return
		}
	}
	c.write(f.kind)
	c.write(" BETWEEN ")
	f.start.writeSQL(c)
	c.write(" AND ")
	f.end.writeSQL(c)
}

// frameExclude is the window-frame EXCLUDE mode.
type frameExclude int

const (
	excludeNone frameExclude = iota
	excludeCurrentRow
	excludeGroup
	excludeTies
	excludeNoOthers
)

// ExcludeCurrentRow adds EXCLUDE CURRENT ROW to the window frame.
func ExcludeCurrentRow() WindowOption {
	return windowOptionFunc(func(w *windowSpec) { w.exclude = excludeCurrentRow })
}

// ExcludeGroup adds EXCLUDE GROUP to the window frame.
func ExcludeGroup() WindowOption {
	return windowOptionFunc(func(w *windowSpec) { w.exclude = excludeGroup })
}

// ExcludeTies adds EXCLUDE TIES to the window frame.
func ExcludeTies() WindowOption {
	return windowOptionFunc(func(w *windowSpec) { w.exclude = excludeTies })
}

// ExcludeNoOthers adds EXCLUDE NO OTHERS (the SQL default) to the window frame.
func ExcludeNoOthers() WindowOption {
	return windowOptionFunc(func(w *windowSpec) { w.exclude = excludeNoOthers })
}

func (e frameExclude) writeSQL(c *ctx) {
	switch e {
	case excludeCurrentRow:
		c.write("EXCLUDE CURRENT ROW")
	case excludeGroup:
		c.write("EXCLUDE GROUP")
	case excludeTies:
		c.write("EXCLUDE TIES")
	case excludeNoOthers:
		c.write("EXCLUDE NO OTHERS")
	}
}

// RowsBetween adds a ROWS BETWEEN <start> AND <end> frame clause.
func RowsBetween(start, end FrameBound) WindowOption {
	return windowOptionFunc(func(w *windowSpec) {
		w.frame = &frameClause{kind: "ROWS", start: start, end: end}
	})
}

// RangeBetween adds a RANGE BETWEEN <start> AND <end> frame clause.
func RangeBetween(start, end FrameBound) WindowOption {
	return windowOptionFunc(func(w *windowSpec) {
		w.frame = &frameClause{kind: "RANGE", start: start, end: end}
	})
}

// GroupsBetween adds a GROUPS BETWEEN <start> AND <end> frame clause.
// Native on PostgreSQL and SQLite; other dialects return *UnsupportedError.
func GroupsBetween(start, end FrameBound) WindowOption {
	return windowOptionFunc(func(w *windowSpec) {
		w.frame = &frameClause{kind: "GROUPS", start: start, end: end}
	})
}

func (w *windowSpec) writeSQL(c *ctx) {
	if !c.d.Supports(FeatureWindow) {
		c.unsupported(FeatureWindow)
		return
	}
	if w.ref != "" {
		if len(w.partitionBy) > 0 || len(w.orderBy) > 0 || w.frame != nil || w.exclude != excludeNone {
			c.fail(errors.New("squill: a named window reference cannot carry its own definition"))
			return
		}
		c.write(" OVER ")
		c.ident(w.ref)
		return
	}
	c.write(" OVER (")
	w.writeBody(c)
	c.writeByte(')')
}

// writeBody renders the inside of a window specification, shared by OVER (...)
// and by WINDOW name AS (...).
func (w *windowSpec) writeBody(c *ctx) {
	first := true
	if len(w.partitionBy) > 0 {
		c.write("PARTITION BY ")
		writeExprList(c, w.partitionBy)
		first = false
	}
	if len(w.orderBy) > 0 {
		if !first {
			c.writeByte(' ')
		}
		c.write("ORDER BY ")
		writeExprList(c, w.orderBy)
		first = false
	}
	if w.frame != nil {
		if !first {
			c.writeByte(' ')
		}
		w.frame.writeSQL(c)
		if c.err != nil {
			return
		}
		if w.exclude != excludeNone {
			if !c.d.Supports(FeatureWindowFrameExclude) {
				c.unsupported(FeatureWindowFrameExclude)
				return
			}
			c.writeByte(' ')
			w.exclude.writeSQL(c)
		}
		return
	}
	if w.exclude != excludeNone {
		c.fail(errors.New("squill: EXCLUDE requires a frame clause (RowsBetween/RangeBetween/GroupsBetween)"))
	}
}

// WindowDef is a named window specification: WINDOW name AS (...). Build it
// with Window and attach it to a SELECT with SelectBuilder.Window.
type WindowDef struct {
	name string
	spec *windowSpec
}

// Window defines a named window for the SELECT WINDOW clause:
//
//	w := squill.Window("w", squill.PartitionBy(UsersActive), squill.OrderBy(squill.Desc(UsersID)))
//	pg.Default.Select(squill.RowNumber().OverNamed("w"), UsersID).From(Users).Window(w)
//
// Named windows are native on the built-in dialects that support window
// functions; others return *UnsupportedError (FeatureNamedWindow).
func Window(name string, opts ...WindowOption) *WindowDef {
	return &WindowDef{name: name, spec: applyWindowOptions(nil, opts)}
}

func (d *WindowDef) writeSQL(c *ctx) {
	if d == nil || d.name == "" {
		c.fail(errors.New("squill: Window() requires a non-empty name"))
		return
	}
	c.ident(d.name)
	c.write(" AS (")
	d.spec.writeBody(c)
	c.writeByte(')')
}

// WinFn is a window function call; it embeds Value[T] so predicates/ordering
// work on its result. Attach the window with Over(...):
//
//	RowNumber().Over(PartitionBy(UsersActive), OrderBy(Desc(OrdersTotal))).Lte(int64(10))
type WinFn[T any] struct {
	Value[T]
	name  string
	args  []Expr
	over  *windowSpec
	nulls nullsTreatment
	valid bool
}

// nullsTreatment is the RESPECT/IGNORE NULLS modifier of a window call.
type nullsTreatment int

const (
	winNullsDefault nullsTreatment = iota
	winNullsIgnore
	winNullsRespect
)

// WindowFunc builds a generic window function call:
//
//	WindowFunc[int64]("LAG", OrdersTotal, 1).Over(OrderBy(OrdersID))
//
// Non-Expr arguments are bound as parameters. Over(...) is required; rendering
// without it returns an error.
func WindowFunc[T any](name string, args ...any) *WinFn[T] {
	xs := make([]Expr, len(args))
	for i, a := range args {
		xs[i] = toValueExpr(a)
	}
	w := &WinFn[T]{name: name, args: xs, valid: sqlNameRe.MatchString(name)}
	w.Value = NewValue[T](w)
	return w
}

// Over attaches the window specification to the function call.
func (w *WinFn[T]) Over(opts ...WindowOption) *WinFn[T] {
	w.over = applyWindowOptions(w.over, opts)
	return w
}

// OverNamed references a named window: OVER w, where w was defined with
// Window(...) and attached with SelectBuilder.Window. Native where named
// windows are supported (FeatureNamedWindow).
func (w *WinFn[T]) OverNamed(name string) *WinFn[T] {
	w.over = &windowSpec{ref: name}
	return w
}

// IgnoreNulls renders IGNORE NULLS inside the call, e.g.
// FIRST_VALUE(name IGNORE NULLS) OVER (...). Oracle only; other dialects return
// *UnsupportedError (FeatureIgnoreNulls).
func (w *WinFn[T]) IgnoreNulls() *WinFn[T] {
	w.nulls = winNullsIgnore
	return w
}

// RespectNulls renders RESPECT NULLS inside the call (Oracle only).
func (w *WinFn[T]) RespectNulls() *WinFn[T] {
	w.nulls = winNullsRespect
	return w
}

func (w *WinFn[T]) writeSQL(c *ctx) {
	if !w.valid {
		c.fail(fmt.Errorf("squill: WindowFunc: invalid function name %q", w.name))
		return
	}
	if w.over == nil {
		c.fail(errors.New("squill: window function requires Over(...)"))
		return
	}
	c.write(w.name)
	c.writeByte('(')
	writeExprList(c, w.args)
	if w.nulls != winNullsDefault {
		if !c.d.Supports(FeatureIgnoreNulls) {
			c.unsupported(FeatureIgnoreNulls)
			return
		}
		if w.nulls == winNullsIgnore {
			c.write(" IGNORE NULLS")
		} else {
			c.write(" RESPECT NULLS")
		}
	}
	c.writeByte(')')
	w.over.writeSQL(c)
}

// CumeDist renders CUME_DIST() OVER (...).
func CumeDist() *WinFn[float64] { return WindowFunc[float64]("CUME_DIST") }

// PercentRank renders PERCENT_RANK() OVER (...).
func PercentRank() *WinFn[float64] { return WindowFunc[float64]("PERCENT_RANK") }

// NthValue renders NTH_VALUE(v, n) OVER (...). n is inlined as a numeric
// literal (uint64, injection-safe).
func NthValue[T any](v Value[T], n uint64) *WinFn[T] {
	return WindowFunc[T]("NTH_VALUE", v, rawExpr{s: strconv.FormatUint(n, 10)})
}

// RowNumber renders ROW_NUMBER() OVER (...).
func RowNumber() *WinFn[int64] { return WindowFunc[int64]("ROW_NUMBER") }

// Rank renders RANK() OVER (...).
func Rank() *WinFn[int64] { return WindowFunc[int64]("RANK") }

// DenseRank renders DENSE_RANK() OVER (...).
func DenseRank() *WinFn[int64] { return WindowFunc[int64]("DENSE_RANK") }

// Ntile renders NTILE(buckets) OVER (...) with the bucket count inlined
// (uint64, injection-safe).
func Ntile(buckets uint64) *WinFn[int64] {
	return WindowFunc[int64]("NTILE", rawExpr{s: strconv.FormatUint(buckets, 10)})
}

func offsetWinFn[T any](name string, v Value[T], offset []int64) *WinFn[T] {
	args := []any{v}
	if len(offset) > 0 {
		args = append(args, rawExpr{s: strconv.FormatInt(offset[0], 10)})
	}
	return WindowFunc[T](name, args...)
}

// Lead renders LEAD(v [, offset]) OVER (...). Use WindowFunc("LEAD", v, offset,
// default) when a default value argument is also needed.
func Lead[T any](v Value[T], offset ...int64) *WinFn[T] {
	return offsetWinFn("LEAD", v, offset)
}

// Lag renders LAG(v [, offset]) OVER (...).
func Lag[T any](v Value[T], offset ...int64) *WinFn[T] {
	return offsetWinFn("LAG", v, offset)
}

// FirstValue renders FIRST_VALUE(v) OVER (...).
func FirstValue[T any](v Value[T]) *WinFn[T] { return WindowFunc[T]("FIRST_VALUE", v) }

// LastValue renders LAST_VALUE(v) OVER (...).
func LastValue[T any](v Value[T]) *WinFn[T] { return WindowFunc[T]("LAST_VALUE", v) }
