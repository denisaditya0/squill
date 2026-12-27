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

// Core semantic and aggregate function ids. Aggregate rows are listed for
// introspection only: Agg carries its own rendering and feature cells.
// Dialect-only rows record that a dialect-owned helper exists for that
// semantic function in its owner package; they have no core callable helper.
const (
	FunctionCoalesce  Function = "coalesce"
	FunctionNullIf    Function = "nullif"
	FunctionLower     Function = "lower"
	FunctionUpper     Function = "upper"
	FunctionLength    Function = "length"
	FunctionSubstr    Function = "substr"
	FunctionRound     Function = "round"
	FunctionAbs       Function = "abs"
	FunctionLeast     Function = "least"
	FunctionDateTrunc Function = "date_trunc"

	FunctionCount Function = "count"
	FunctionSum   Function = "sum"
	FunctionAvg   Function = "avg"
	FunctionMin   Function = "min"
	FunctionMax   Function = "max"

	FunctionToChar                 Function = "to_char"
	FunctionJSONBArrayElementsText Function = "jsonb_array_elements_text"
	FunctionConcat                 Function = "concat"
	FunctionGenRandomUUID          Function = "gen_random_uuid"
)

type funcSpec struct {
	fn           Function
	name         string // standard SQL spelling
	fallback     bool   // unknown dialects may keep rendering name (portable helpers)
	customNative bool   // custom dialects may declare SupportNative with a bare Name
	dialectOnly  bool   // dialect-owned helper row: no core helper, not custom-declarable
}

var functionSpecsList = []funcSpec{
	{FunctionCoalesce, "COALESCE", true, true, false},
	{FunctionNullIf, "NULLIF", true, true, false},
	{FunctionLower, "LOWER", true, true, false},
	{FunctionUpper, "UPPER", true, true, false},
	{FunctionLength, "LENGTH", true, true, false},
	{FunctionSubstr, "SUBSTR", true, true, false},
	{FunctionRound, "ROUND", true, true, false},
	{FunctionAbs, "ABS", true, true, false},
	{FunctionLeast, "LEAST", false, true, false},
	{FunctionDateTrunc, "date_trunc", false, false, false},
	{FunctionCount, "COUNT", true, true, false},
	{FunctionSum, "SUM", true, true, false},
	{FunctionAvg, "AVG", true, true, false},
	{FunctionMin, "MIN", true, true, false},
	{FunctionMax, "MAX", true, true, false},
	{FunctionToChar, "to_char", false, false, true},
	{FunctionJSONBArrayElementsText, "jsonb_array_elements_text", false, false, true},
	{FunctionConcat, "concat", false, false, true},
	{FunctionGenRandomUUID, "gen_random_uuid", false, false, true},
}

// AllFunctions lists every matrix function in order: core semantic helpers,
// aggregate introspection rows, and dialect-only gap rows.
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
// For custom dialects built with NewDialect and derived dialects built with
// DeriveDialect, .Functions accepts data only: SupportNative with a valid
// SQL-identifier Name, or SupportNone (optionally with Reason/Alternate).
// SupportEmulated is rejected because emulation is implemented by built-in
// core cells. User-defined Function ids are accepted alongside the core ids.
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
	name      string // native SQL spelling when write == nil (kept for introspection when write != nil)
	write     func(c *ctx, call funcCall)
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

	// Semantic functions differ from the portable standard-name helpers.
	// Least has squill's ignore-NULL semantics: only PostgreSQL's LEAST matches
	// (MySQL and Oracle LEAST return NULL when any argument is NULL; SQLite has
	// no LEAST and scalar MIN propagates NULL), so the others fail closed.
	pg := out[idPostgres]
	pg[FunctionLeast] = funcCell{level: SupportNative, name: "LEAST"}
	pg[FunctionDateTrunc] = funcCell{level: SupportNative, name: "date_trunc", write: writeDateTruncPG}
	for _, id := range []dialectID{idMySQL, idSQLite, idOracle12, idOracle11} {
		out[id][FunctionLeast] = leastNoneCell(id)
		out[id][FunctionDateTrunc] = dateTruncNoneCell(id)
	}

	// Dialect-only rows: native only in the owner package's dialect(s), with
	// gap entries elsewhere. There is no core callable helper for these ids;
	// the rows exist for portability reporting and the gap register.
	out[idPostgres][FunctionToChar] = funcCell{level: SupportNative, name: "to_char"}
	out[idOracle12][FunctionToChar] = funcCell{level: SupportNative, name: "TO_CHAR"}
	out[idOracle11][FunctionToChar] = funcCell{level: SupportNative, name: "TO_CHAR"}
	out[idMySQL][FunctionToChar] = toCharNoneCell(idMySQL)
	out[idSQLite][FunctionToChar] = toCharNoneCell(idSQLite)

	out[idPostgres][FunctionJSONBArrayElementsText] = funcCell{level: SupportNative, name: "jsonb_array_elements_text"}
	out[idPostgres][FunctionConcat] = funcCell{level: SupportNative, name: "concat"}
	out[idPostgres][FunctionGenRandomUUID] = funcCell{level: SupportNative, name: "gen_random_uuid"}
	for _, id := range []dialectID{idMySQL, idSQLite, idOracle12, idOracle11} {
		out[id][FunctionJSONBArrayElementsText] = jsonbArrayElementsTextNoneCell(id)
		out[id][FunctionConcat] = concatNoneCell(id)
		out[id][FunctionGenRandomUUID] = genRandomUUIDNoneCell(id)
	}
	return out
}

func leastNoneCell(id dialectID) funcCell {
	switch id {
	case idMySQL:
		return funcCell{
			level:     SupportNone,
			reason:    "MySQL LEAST returns NULL when any argument is NULL; squill Least ignores NULLs",
			alternate: "use an explicit CASE/COALESCE expression",
		}
	case idOracle12, idOracle11:
		return funcCell{
			level:     SupportNone,
			reason:    "Oracle LEAST returns NULL when any argument is NULL; squill Least ignores NULLs",
			alternate: "use an explicit CASE/COALESCE expression",
		}
	default:
		return funcCell{
			level:     SupportNone,
			reason:    "SQLite has no LEAST and scalar MIN returns NULL when any argument is NULL; squill Least ignores NULLs",
			alternate: "use an explicit CASE expression",
		}
	}
}

func dateTruncNoneCell(id dialectID) funcCell {
	switch id {
	case idOracle12, idOracle11:
		return funcCell{
			level:     SupportNone,
			reason:    "Oracle TRUNC(datetime, fmt) returns DATE and uses format models; semantic equivalence is not conformance-verified",
			alternate: "use TRUNC(ts, fmt) explicitly",
		}
	case idMySQL:
		return funcCell{
			level:     SupportNone,
			reason:    "MySQL has no date_trunc equivalent",
			alternate: "build the truncation expression explicitly (DATE_FORMAT or timestamp arithmetic)",
		}
	default:
		return funcCell{
			level:     SupportNone,
			reason:    "SQLite has no timestamp date_trunc; datetime()/strftime() are string-based and not type-equivalent",
			alternate: "build the truncation expression explicitly with datetime()/strftime()",
		}
	}
}

func toCharNoneCell(id dialectID) funcCell {
	if id == idSQLite {
		return funcCell{
			level:     SupportNone,
			reason:    "SQLite has no TO_CHAR; strftime() uses a different format grammar",
			alternate: "rewrite explicitly with strftime(...) (format models differ)",
		}
	}
	return funcCell{
		level:     SupportNone,
		reason:    "MySQL has no TO_CHAR; DATE_FORMAT uses a different format grammar",
		alternate: "rewrite explicitly with DATE_FORMAT(...) (format models differ)",
	}
}

func jsonbArrayElementsTextNoneCell(id dialectID) funcCell {
	switch id {
	case idMySQL:
		return funcCell{
			level:     SupportNone,
			reason:    "MySQL exposes JSON array elements with JSON_TABLE, not a PostgreSQL set-returning function",
			alternate: "rewrite with JSON_TABLE explicitly",
		}
	case idOracle12, idOracle11:
		return funcCell{
			level:     SupportNone,
			reason:    "Oracle exposes JSON array elements with JSON_TABLE, not jsonb_array_elements_text",
			alternate: "rewrite with JSON_TABLE explicitly",
		}
	default:
		return funcCell{
			level:     SupportNone,
			reason:    "SQLite exposes JSON arrays with json_each, not jsonb_array_elements_text",
			alternate: "rewrite with json_each explicitly",
		}
	}
}

func concatNoneCell(id dialectID) funcCell {
	switch id {
	case idMySQL:
		return funcCell{
			level:     SupportNone,
			reason:    "MySQL CONCAT returns NULL when any argument is NULL; pg.Concat ignores NULLs",
			alternate: "use CONCAT_WS('', ...) or explicit COALESCE",
		}
	case idOracle12, idOracle11:
		return funcCell{
			level:     SupportNone,
			reason:    "Oracle CONCAT takes two arguments and propagates NULL; pg.Concat ignores NULLs",
			alternate: "chain CONCAT or use || with explicit NULL handling",
		}
	default:
		return funcCell{
			level:     SupportNone,
			reason:    "SQLite concat() differs in availability and NULL handling; pg.Concat ignores NULLs",
			alternate: "use || with explicit NULL handling",
		}
	}
}

func genRandomUUIDNoneCell(id dialectID) funcCell {
	switch id {
	case idMySQL:
		return funcCell{
			level:     SupportNone,
			reason:    "MySQL UUID() has different version/format semantics than PostgreSQL gen_random_uuid()",
			alternate: "use UUID() explicitly if its semantics are acceptable",
		}
	case idOracle12, idOracle11:
		return funcCell{
			level:     SupportNone,
			reason:    "Oracle SYS_GUID() returns 32 uppercase hex characters without hyphens",
			alternate: "use SYS_GUID() with explicit normalization",
		}
	default:
		return funcCell{
			level:     SupportNone,
			reason:    "SQLite has no built-in gen_random_uuid()",
			alternate: "use an extension or explicit lower(hex(randomblob(16)))",
		}
	}
}

// resolveFunctionCell resolves fn for d without exporting the internal cell:
// a derived dialect checks its own Functions map first and then its base,
// built-ins read funcSupport[d.id], NewDialect dialects read their validated
// .Functions cells, and everything else uses the fallback. The fallback keeps
// the standard spelling for portable helpers and fails closed for semantic
// functions (fallback=false).
func resolveFunctionCell(d Dialect, fn Function) (funcCell, bool) {
	if d == nil {
		return funcCell{}, false
	}
	if x, ok := d.(*dialect); ok && x != nil {
		if x.functionCells != nil {
			if cell, ok := x.functionCells[fn]; ok {
				return funcCell{level: cell.Level, name: cell.Name, reason: cell.Reason, alternate: cell.Alternate}, true
			}
		}
		if x.derivedFrom != nil {
			return resolveFunctionCell(x.derivedFrom, fn)
		}
		if x.id != "" {
			if row, ok := funcSupport[x.id]; ok {
				if cell, ok := row[fn]; ok {
					return cell, true
				}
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
// unit is used by functions whose SQL grammar carries a code-constant unit
// (DateTrunc); other functions leave it empty.
type funcCall struct {
	fn   Function
	args []Expr
	unit DateUnit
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
			cell.write(c, e)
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
		cell.write(c, e)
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

// SemanticFunc wraps fn(args...) as a typed value resolved through the
// dialect function matrix at render time (dialect-specific support/spelling).
// Unlike Func[T] (global plain call, no support check), SemanticFunc requires a
// usable function cell for the target dialect.
//
// It is the exported constructor for functions whose id a derived or custom
// dialect supplies with Functions, so a user package can build a typed helper
// without a core release:
//
//	func Greatest[T any](vals ...squill.Value[T]) squill.Value[T] {
//	    return squill.SemanticFunc[T]("greatest", vals...)
//	}
//
// Arguments that are Expr render as expressions; other values are bound like
// Func arguments. A dialect without a usable cell fails at ToSQL with
// *UnsupportedFunctionError, never partial SQL.
func SemanticFunc[T any](fn Function, args ...any) Value[T] {
	return semanticCall[T](fn, args...)
}
