# Function matrix, derived dialects and factory mixing

The function matrix makes portability **data**, like `featureSupport` does for
clauses. The call site states *what* a function means (`squill.Least(a, b)`,
`squill.DateTrunc(squill.DateDay, ts)`, `squill.SemanticFunc[T](fn, args...)`);
the dialect's cell decides *how* it renders:

- `native` — same documented semantics, emitted in the dialect's spelling;
- `emulated` — a core-owned deterministic rewrite, proven by conformance;
- `unsupported` — `*UnsupportedFunctionError` at `ToSQL` (fail closed), with a
  gap entry carrying `Reason` and a valid `Alternate`. A similar name with
  different NULL/format/unit semantics is never mapped silently.

Status: the matrix shipped in `v0.4.3`; derived dialects (`DeriveDialect`),
user-supplied cells and `SemanticFunc[T]`, and the factory-mixing errors
shipped in `v0.4.5`. Custom-dialect authoring completion is implemented on
`main` as a `0.7.0` prerequisite
([`handoff-dialect-authoring.md`](handoff-dialect-authoring.md)). Operative
specs: [`handoff-dialect-extension.md`](handoff-dialect-extension.md),
[`handoff-dialect-authoring.md`](handoff-dialect-authoring.md).

## How a call resolves

```mermaid
flowchart TD
    call["Call site states the meaning:<br/>Least(a, b) · DateTrunc(unit, ts) · SemanticFunc(fn, args)"] --> ctx["ToSQL() renders top-down;<br/>the render ctx carries the target dialect"]
    ctx --> mix{"Nested statement built by<br/>another dialect identity?"}
    mix -- "yes" --> fail["*DialectMismatchError<br/>Helper: nested statement<br/>empty SQL and args"]
    mix -- "no" --> resolve["resolveFunctionCell(dialect, fn)"]
    resolve --> own["1. own .Functions cells<br/>(DeriveDialect / NewDialect)"]
    own -- "hit" --> level{"Cell level"}
    own -- "miss" --> base["2. inherited base cells<br/>then built-in funcSupport row"]
    base -- "hit" --> level
    base -- "miss" --> fallback["3. fallback:<br/>portable keeps the standard name<br/>semantic / unknown fails closed"]
    fallback --> level
    level -- "native" --> emit["Emit Name(args...) through ctx<br/>values stay bound"]
    level -- "emulated" --> emu["Core-owned deterministic rewrite<br/>(proven by conformance)"]
    level -- "none / unknown" --> unsup["*UnsupportedFunctionError<br/>carries Reason + Alternate"]
```

The generated per-function table lives in
[`reference.md`](reference.md#function-matrix) and on the
[functions page](https://denisaditya0.github.io/squill/functions.html);
`AllFunctions` / `FunctionMatrix()` / `FunctionMatrixMarkdown()` stay the
built-in baseline.

## Custom dialect cells (`NewDialect`)

Cells are data only, validated at `Build`: a valid `Function` id and
SQL-identifier `Name` for `SupportNative`, `SupportNone` with optional
`Reason`/`Alternate`, no custom emitters (`SupportEmulated` is rejected —
emulation writers need `ctx` and stay built-in):

```go
d, err := squill.NewDialect("mssql").
	Quote(...).Placeholder(...).Pagination(...).
	Features(features).Types(types).
	Functions(map[squill.Function]squill.FunctionCell{
		squill.FunctionLeast: {Level: squill.SupportNative, Name: "LEAST"},
		// omitted FunctionDateTrunc -> SupportNone (fail closed)
	}).
	Build()
```

## Derived dialects (`DeriveDialect`)

When an engine has a function squill has not modelled yet (for example
PostgreSQL `GREATEST`), a service can register the missing data on **its own
dialect instance** without changing built-ins:

```go
ext, err := squill.DeriveDialect(squill.Postgres).
	Functions(map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	}).
	Build()
myPG := squill.New(ext)
_ = myPG.Select(squill.SemanticFunc[int64]("greatest", score, 0)) // GREATEST("score", $1)
```

Rules:

- `DeriveDialect` copies a built-in or `NewDialect` base (quoting, placeholder,
  pagination, features, types, built-in function cells and every optional
  capability hook) into a new instance; the base is never mutated and user maps
  are validated and copied. It is a general override builder, not a
  Functions-only tool: any `DialectBuilder` setter can be applied to the copy.
  `Name` renames the copy for errors/diagnostics without changing the base
  family (for example `DeriveDialect(squill.MySQL).Name("mariadb")`).
- No chaining: deriving from an already-derived dialect is rejected — declare
  all cells in one `Functions` map. Two derived instances never share added
  cells.
- Resolution order: own `.Functions` cells first, then inherited base cells,
  then the standard fallback (portable helpers keep their standard spelling;
  semantic functions and unknown ids fail closed).
- User-defined ids never enter `AllFunctions` or `FunctionMatrix()`;
  `FunctionSupport(ext, "greatest")` answers per instance. If a user id later
  becomes a core id, the instance's explicit cell stays an override for that
  factory and the built-in matrix remains canonical.
- Plain `pg.Default` and any other dialect without the cell fail closed with
  `*UnsupportedFunctionError` — never partial SQL.

## Typed helpers with `SemanticFunc[T]`

`SemanticFunc[T](fn, args...)` resolves `fn` through the matrix at render time
(same path as `Least`/`DateTrunc`): `Expr` arguments render as expressions,
other values are bound. A user package can wrap it without a core release:

```go
func Greatest[T any](vals ...squill.Value[T]) squill.Value[T] {
	return squill.SemanticFunc[T]("greatest", vals...)
}
```

## Ownership and factory mixing

Dialect-only helpers (`pg.ToChar`, `oracle.ToDate`, `pg.GenRandomUUID`, ...) stay
in their dialect package, wrapped in `Owned(...)`; see
[`dialect-ownership.md`](dialect-ownership.md) for the full policy. With derived
dialects the rules are:

| Situation | Result |
|---|---|
| `pg.*`/`mysql.*`/... helper rendered through `DeriveDialect(Postgres)` factory | renders — the base built-in family is kept |
| `Owned(ext, ...)` helper rendered by the base `pg.Default` or another derived instance | `*DialectMismatchError` — user-owned helpers match only their own instance |
| `pg.Default` builder nested inside `myPG` (or the reverse), `myPG1` inside `myPG2` | `*DialectMismatchError{Helper: "nested statement"}` at `ToSQL()`/`ToRawSQL()`, empty SQL/args |
| two `*DB` values sharing one dialect value (`squill.New(ext)` twice, `pg.Default` + `squill.New(squill.Postgres)`) | allowed |
| `Raw`/`RawSQL` text | opaque, caller-owned; no dialect origin |

Statement composition requires the **exact dialect identity** (not merely the
same family); ownership keeps family compatibility so existing package helpers
keep working through derived factories. Security notes (validated identifiers
are the only new SQL name source; errors name ids, never bound values):
[`security.md`](security.md).
