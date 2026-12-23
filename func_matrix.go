package squill

import (
	"errors"
	"fmt"
	"strings"
)

// Function identifies a core semantic SQL function in the function matrix.
// Call sites use the typed helpers (Coalesce, Lower, Least, ...); the matrix
// decides how each dialect renders the function, exactly like featureSupport
// decides clause capabilities.
type Function string

// Core scalar and aggregate function ids. Aggregate rows are listed for
// introspection only: Agg carries its own rendering and feature cells.
const (
	FunctionCoalesce Function = "coalesce"
	FunctionNullIf   Function = "nullif"
	FunctionLower    Function = "lower"
	FunctionUpper    Function = "upper"
	FunctionLength   Function = "length"
	FunctionSubstr   Function = "substr"
	FunctionRound    Function = "round"
	FunctionAbs      Function = "abs"

	FunctionCount Function = "count"
	FunctionSum   Function = "sum"
	FunctionAvg   Function = "avg"
	FunctionMin   Function = "min"
	FunctionMax   Function = "max"
)

type funcSpec struct {
	fn       Function
	name     string // standard SQL spelling
	fallback bool   // unknown dialects may keep rendering name (portable helpers)
}

var functionSpecsList = []funcSpec{
	{FunctionCoalesce, "COALESCE", true},
	{FunctionNullIf, "NULLIF", true},
	{FunctionLower, "LOWER", true},
	{FunctionUpper, "UPPER", true},
	{FunctionLength, "LENGTH", true},
	{FunctionSubstr, "SUBSTR", true},
	{FunctionRound, "ROUND", true},
	{FunctionAbs, "ABS", true},
	{FunctionCount, "COUNT", true},
	{FunctionSum, "SUM", true},
	{FunctionAvg, "AVG", true},
	{FunctionMin, "MIN", true},
	{FunctionMax, "MAX", true},
}

// AllFunctions lists every core semantic function in matrix order.
var AllFunctions = func() []Function {
	out := make([]Function, len(functionSpecsList))
	for i, spec := range functionSpecsList {
		out[i] = spec.fn
	}
	return out
}()

var functionSpecs = func() map[Function]funcSpec {
	m := make(map[Function]funcSpec, len(functionSpecsList))
	for _, spec := range functionSpecsList {
		m[spec.fn] = spec
	}
	return m
}()

// FunctionCell describes how one dialect handles a core semantic function.
//
// Level is SupportNative (same documented semantics; Name is the SQL spelling
// written as Name(args...)), SupportEmulated (squill applies a deterministic
// core rewrite) or SupportNone (ToSQL fails closed with
// *UnsupportedFunctionError; Reason and Alternate form the gap-register
// entry). Alternate is a hint for the caller or a portability report and is
// never rendered automatically.
//
// For custom dialects built with NewDialect, .Functions accepts data only:
// SupportNative with a valid SQL-identifier Name, or SupportNone (optionally
// with Reason/Alternate). SupportEmulated is rejected because emulation is
// implemented by built-in core cells.
type FunctionCell struct {
	Level     SupportLevel
	Name      string
	Reason    string
	Alternate string
}

// UnsupportedFunctionError is returned at render time when a core semantic
// function has no usable cell for the target dialect.
type UnsupportedFunctionError struct {
	Dialect   string
	Function  Function
	Reason    string
	Alternate string
}

func (e *UnsupportedFunctionError) Error() string {
	msg := fmt.Sprintf("squill: function %s is not supported by dialect %s", e.Function, e.Dialect)
	if e.Reason != "" {
		msg += ": " + e.Reason
	}
	if e.Alternate != "" {
		msg += " (alternate: " + e.Alternate + ")"
	}
	return msg
}

// DialectFunctionSupport is one row of the function-support matrix.
type DialectFunctionSupport struct {
	Dialect   string
	Functions map[Function]FunctionCell
}

// funcCell is the internal, runnable cell. write is non-nil for cells whose
// arguments or spelling need a core emitter (dialect grammar, emulation);
// otherwise native cells are rendered as Name(args...).
type funcCell struct {
	level     SupportLevel
	name      string
	write     func(c *ctx, args []Expr)
	reason    string
	alternate string
}

func (c funcCell) export() FunctionCell {
	return FunctionCell{Level: c.level, Name: c.name, Reason: c.reason, Alternate: c.alternate}
}

// funcSupport is the single source of truth for built-in function cells,
// mirroring featureSupport. Dialect-specific Native/Emulated/None overrides
// belong here; until an override is needed, every dialect gets the standard
// portable cells built below.
var funcSupport = buildFuncSupport()

func buildFuncSupport() map[dialectID]map[Function]funcCell {
	ids := []dialectID{idPostgres, idMySQL, idSQLite, idOracle12, idOracle11}
	out := make(map[dialectID]map[Function]funcCell, len(ids))
	for _, id := range ids {
		row := make(map[Function]funcCell, len(functionSpecsList))
		for _, spec := range functionSpecsList {
			row[spec.fn] = funcCell{level: SupportNative, name: spec.name}
		}
		out[id] = row
	}
	return out
}

// resolveFunctionCell resolves fn for d without exporting the internal cell:
// built-ins read funcSupport[d.id], NewDialect dialects read their validated
// .Functions cells, and everything else uses the fallback. The fallback keeps
// the standard spelling for portable helpers and fails closed for semantic
// functions (fallback=false).
func resolveFunctionCell(d Dialect, fn Function) (funcCell, bool) {
	if d == nil {
		return funcCell{}, false
	}
	if x, ok := d.(*dialect); ok && x != nil {
		if x.id != "" {
			if row, ok := funcSupport[x.id]; ok {
				if cell, ok := row[fn]; ok {
					return cell, true
				}
			}
		} else if x.functionCells != nil {
			if cell, ok := x.functionCells[fn]; ok {
				return funcCell{level: cell.Level, name: cell.Name, reason: cell.Reason, alternate: cell.Alternate}, true
			}
		}
	}
	if spec, ok := functionSpecs[fn]; ok && spec.fallback {
		return funcCell{level: SupportNative, name: spec.name}, true
	}
	return funcCell{}, false
}

// FunctionSupport reports how d renders the core semantic function fn.
func FunctionSupport(d Dialect, fn Function) FunctionCell {
	if d == nil {
		return FunctionCell{Level: SupportNone, Reason: "no dialect"}
	}
	if cell, ok := resolveFunctionCell(d, fn); ok {
		return cell.export()
	}
	if _, known := functionSpecs[fn]; !known {
		return FunctionCell{Level: SupportNone, Reason: fmt.Sprintf("unknown function %q", fn)}
	}
	return FunctionCell{Level: SupportNone, Reason: "not supported by dialect " + d.Name()}
}

// FunctionMatrix returns, for every built-in dialect, the cell of every core
// semantic function. This is the programmatic view of function support for
// portability/retarget tooling.
func FunctionMatrix() []DialectFunctionSupport {
	builtins := BuiltinDialects()
	out := make([]DialectFunctionSupport, 0, len(builtins))
	for _, d := range builtins {
		cells := make(map[Function]FunctionCell, len(AllFunctions))
		for _, fn := range AllFunctions {
			cells[fn] = FunctionSupport(d, fn)
		}
		out = append(out, DialectFunctionSupport{Dialect: d.Name(), Functions: cells})
	}
	return out
}

// FunctionMatrixMarkdown renders the function-support matrix as a Markdown
// table (header + one row per core semantic function) for docs and reports.
func FunctionMatrixMarkdown() string {
	builtins := BuiltinDialects()
	var b strings.Builder
	b.WriteString("| Function |")
	for _, d := range builtins {
		b.WriteString(" " + d.Name() + " |")
	}
	b.WriteString("\n|---|")
	for range builtins {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	for _, fn := range AllFunctions {
		b.WriteString("| " + string(fn) + " |")
		for _, d := range builtins {
			b.WriteString(" " + FunctionSupport(d, fn).Level.String() + " |")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// funcCall is a semantic function call rendered through the function matrix.
type funcCall struct {
	fn   Function
	args []Expr
}

func (e funcCall) writeSQL(c *ctx) {
	cell, ok := resolveFunctionCell(c.d, e.fn)
	if !ok {
		reason := "not supported by dialect " + c.d.Name()
		if _, known := functionSpecs[e.fn]; !known {
			reason = fmt.Sprintf("unknown function %q", e.fn)
		}
		c.fail(&UnsupportedFunctionError{Dialect: c.d.Name(), Function: e.fn, Reason: reason})
		return
	}
	switch cell.level {
	case SupportNative:
		if cell.write != nil {
			cell.write(c, e.args)
			return
		}
		if cell.name == "" {
			c.fail(&UnsupportedFunctionError{Dialect: c.d.Name(), Function: e.fn, Reason: "no native spelling"})
			return
		}
		writeFuncCall(c, cell.name, e.args)
	case SupportEmulated:
		if cell.write == nil {
			c.fail(&UnsupportedFunctionError{Dialect: c.d.Name(), Function: e.fn, Reason: "emulation is not available"})
			return
		}
		cell.write(c, e.args)
	default:
		reason := cell.reason
		if reason == "" {
			reason = "not supported by dialect " + c.d.Name()
		}
		c.fail(&UnsupportedFunctionError{Dialect: c.d.Name(), Function: e.fn, Reason: reason, Alternate: cell.alternate})
	}
}

func writeFuncCall(c *ctx, name string, args []Expr) {
	c.write(name)
	c.writeByte('(')
	for i, a := range args {
		if i > 0 {
			c.write(", ")
		}
		if a == nil {
			c.fail(errors.New("squill: nil function argument"))
			return
		}
		a.writeSQL(c)
	}
	c.writeByte(')')
}

// semanticCall wraps fn/args as a typed value resolved through the matrix at
// render time. Non-Expr arguments are bound exactly like Func's arguments.
func semanticCall[T any](fn Function, args ...any) Value[T] {
	es := make([]Expr, len(args))
	for i, a := range args {
		es[i] = toValueExpr(a)
	}
	return NewValue[T](funcCall{fn: fn, args: es})
}
