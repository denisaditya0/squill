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
	case framePreceding:
		c.write(strconv.FormatUint(b.n, 10) + " PRECEDING")
	case frameCurrentRow:
		c.write("CURRENT ROW")
	case frameFollowing:
		c.write(strconv.FormatUint(b.n, 10) + " FOLLOWING")
	case frameUnboundedFollowing:
		c.write("UNBOUNDED FOLLOWING")
	}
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
	c.write(f.kind)
	c.write(" BETWEEN ")
	f.start.writeSQL(c)
	c.write(" AND ")
	f.end.writeSQL(c)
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
	c.write(" OVER (")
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
	}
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
	valid bool
}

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
	c.writeByte(')')
	w.over.writeSQL(c)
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
