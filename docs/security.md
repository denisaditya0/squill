# Security model

How squill keeps untrusted input out of SQL, where the sharp edges are, and
what to review when changing the builder.

## Trust boundary

| Input kind | Examples | Allowed source | How squill handles it |
|---|---|---|---|
| **Values** | filter values, insert/update payloads, `IN` lists, LIKE patterns, `Values`/`Set`/`Assign`/`Func` args | Untrusted user input ✅ | Always bound via `c.bind` (placeholders); delivered as driver args. `ToRawSQL` is an explicit opt-in that inlines them through the dialect literal writer (see §10) |
| **Identifiers** | table names, column names, aliases, CTE names (DDL + `Table`/`Field`) | Code-defined `Table`/`Field[T]` (generated schema) only | Always quoted through `c.ident` (quote char doubled) |
| **Syntax / structure** | clauses, joins, operators, `ASC`/`DESC`, `LIMIT` values, `Default`/`StringAgg` separator | Builder methods / constants only | Not strings: `Asc`/`Desc` funcs, `uint64` pagination, dedicated nodes; literals are escaped per dialect (see §2) |
| **Inlined literal SQL (opt-in)** | `stmt.ToRawSQL()` / `squill.ToRawSQL(stmt)` with bound values | Values may come from input **only through typed/bound value positions**, never via raw SQL; text transports/tooling | Dialect-bound literal writer escapes each value per dialect and fails closed for unsupported/invalid values; SQL text remains code (see §10) |
| **Operators** | `Op(lhs, op, rhs)` token, `RegexMatch` pattern | Code constants / dialect helpers only | Token allowlisted to safe operator chars (no whitespace, quotes, semicolons or comment markers); operands are expressions or bound values; prefer `pg`/`mysql`/`sqlite`/`oracle` helpers |
| **Inlined literals in helpers** | Oracle `JSONValue`/`JSONQuery` path | Code constant only — never user input | Oracle requires a literal JSON path (`ORA-40454` for binds), so the path is inlined as an Oracle string literal with `'` doubled |
| **Raw SQL text** | `Raw(sql, args...)`, `RawSQL(sql, args...)` | Code constants only ❌ never user input | `?` placeholders rewritten; **args still bound**; `??` literal `?` |
| **Plain `string` in expression positions** | `Select`, `From`, `InsertInto`, `Update`, `DeleteFrom`, `Where`, `Having`, `GroupBy`, `OrderBy`, `Returning`, join conditions, `With`/`Union*` bodies, `As`/`Subquery`/`Lateral`/`Asc`/`Desc`, `Row`, `Case` operand, `Scalar(q)`, `Op` lhs, `Extract` value/`SubInterval` anchor, `PercentileCont`/`JSONAgg`/`Grouping` args, `Count`/`Filter`/`Agg.OrderBy`/`WithinGroup`, DDL `Check`/`ForeignKey` ref table/`CreateIndex.Where` | Code constants only ❌ never user input | Treated as **raw, unquoted SQL** (like `Raw`); they bypass identifier quoting. Only value positions (`Values`, `Set`, `Assign`, `Func` args, `RowVals`, comparisons) bind strings. `Cast`/`CastType` and `Index` bind a non-`Expr` argument (including a plain string); pass `Raw`/`Expr` for SQL. Referential actions in `ON DELETE`/`ON UPDATE` are whitelisted (`CASCADE`, `RESTRICT`, `SET NULL`, `SET DEFAULT`, `NO ACTION`) |

Rule of thumb: **user input may only ever flow into a value position.** For
anything that must be chosen dynamically from a request (sort column, filter
field, table), map the user's key through a whitelist to a code-level value.

## Why the non-raw path is structural

- Typed predicates bind automatically (`Field[T].Eq(v)` etc.); there is no string
  interpolation to forget.
- `IN (v1, v2, ...)` binds one placeholder per element; empty `In()` renders
  `1 = 0`, empty `NotIn()` renders `1 = 1`.
- `Limit(uint64)` / `Offset(uint64)` accept only unsigned integers; the values
  are emitted as numeric literals and cannot carry SQL. (Oracle 12c `OFFSET`/`FETCH`,
  MySQL/SQLite offset-only tricks, and Oracle 11g `ROWNUM` wrapping all use the
  same safe numeric values.)
- Direction is `Asc`/`Desc`, not a string. Ordering `NULLS` placement is a method.
- Placeholder numbering is centralized in `ctx`, so there is no "forgot an arg"
  class of bug; `Raw` / `RawSQL` also return an error when placeholder count and
  arg count disagree.
- Identifiers are quoted per dialect from `Table`/`Field` objects. Table aliases
  and identifiers with embedded quote characters are escaped by doubling.

### Whitelisting dynamic choices (recommended pattern)

```go
// sort column picked from request -> map key, never concatenated:
sortable := map[string]squill.Expr{
    "name":     usersName,
    "created":  usersCreated,
    "id":       usersID,
}
col, ok := sortable[r.URL.Query().Get("sort")]
if !ok {
    http.Error(w, "bad sort", http.StatusBadRequest)
    return
}
if r.URL.Query().Get("dir") == "desc" {
    q.OrderBy(squill.Desc(col))
} else {
    q.OrderBy(squill.Asc(col))
}
```

Future helpers that fit here: a generic whitelist lookup (map key → typed
`Expr`) and table-enum selection.

## Sharp edges (what to document and review)

### 1. `Raw` and `RawSQL` SQL text is an escape hatch

- Their **args are bound** and safe; their **SQL string is not escaped or
  parsed** — it is emitted verbatim (apart from `?` -> dialect placeholder).
- Never put user input in the SQL string: not in identifiers, keywords,
  numbers, or `LIKE` patterns. Use values for values.
- `??` renders a literal `?` (needed for operators like PostgreSQL JSONB `?`).
- Placeholder/arg mismatch is an error in both directions (too few args, extra
  args), which prevents silent positional drift.

### 2. Plain strings are raw SQL, and inlined literals must be constants

- Many `...any` methods accept a plain `string` and treat it as **raw SQL**:
  `Select`, `From`, `InsertInto`, `Update`, `DeleteFrom`, `Where`, `Having`,
  `GroupBy`, `OrderBy`, `Returning`, join conditions, `With`, `Union*`, `As`,
  `Subquery`, `Lateral`, `Asc`/`Desc`, `Row`, the `Case` operand,
  `Count`/`Filter`/`Agg.OrderBy`/`WithinGroup`.
  Unlike DDL (which quotes table/column names) and value positions (which bind
  strings), these strings are emitted verbatim and unquoted: passing a
  request-derived string there is direct SQL injection. Pass `Field[T]`,
  `Table`, `Col`, or `Raw`/`RawSQL` constants instead.
- `Cast`/`CastType` are the exception: a non-`Expr` argument (including a plain
  string) is **bound** as a parameter; embed an expression only by passing
  `Raw(...)` or another `Expr` explicitly.
- Where the builder must inline a **string literal** — `Column.Default(string)`
  on DDL and the `StringAgg` separator on MySQL/Oracle (those dialects require
  a literal) — it encodes it per dialect: `'` is doubled everywhere; MySQL
  also doubles `\` (its default backslash-escape mode would otherwise let
  `\'` break out of the literal); NUL bytes are rejected on every dialect.
  These values must still be code constants, never user input. On PostgreSQL
  with `standard_conforming_strings=off`, backslashes would need extra care —
  keep literals constant-only there too.
- **MySQL inline literals are ASCII-only by design.** Legacy client charsets
  such as GBK/SJIS can encode a multibyte character whose trailing byte is
  `0x5c` (`\`); bytewise backslash doubling would then consume the closing
  quote and allow breakout (the classic multibyte escaping bug). Because the
  builder cannot know the connection charset, any byte `>= 0x80` in a MySQL
  DDL default or `StringAgg` separator is rejected
  (`MySQL string literals must be ASCII`). Put non-ASCII text in **bound
  values** instead. Other dialects use SQL-standard quote doubling only, which
  is multibyte-safe, and keep accepting Unicode literals.
- **PostgreSQL inline literals reject backslash too**: with
  `standard_conforming_strings=off` a trailing `\` could escape the closing
  quote, and the builder cannot read the server setting. `LIKE ... ESCAPE` uses
  an explicit `E''` literal, so it is unaffected by the legacy setting.
- **External `Dialect` implementations** cannot implement the unexported
  string-literal writer. The fallback doubles `'` and fails closed on NUL and
  backslash instead of guessing a backslash-escape mode; dialect packages
  needing richer literals go through `NewDialect` / the built-in writer.
- Later features added more inline **literal/identifier sinks**, all documented
  as code-constant-only and all escaped/quoted by the builder:
  `AtTimeZone(zone)` (Oracle only accepts a literal zone),
  `NextVal`/`CurrVal(seq)` (PostgreSQL string literal, Oracle quoted
  identifier), CTE `Cycle(..., to, def)` mark values, `Collate(name)` and
  `Window(name)`/constraint/view/sequence/schema names (quoted identifiers),
  `CreateIndex.Using(method)` (identifier-validated token),
  `IntervalValue`/frame interval **units** (allowlisted to
  `YEAR/MONTH/DAY/HOUR/MINUTE/SECOND`), and inline counts
  (`NTILE`, `NTH_VALUE`, interval counts, Oracle `WAIT n`, pagination).
  Never derive any of them from request data.
- `Default(float)` rejects `NaN`/`±Inf` instead of emitting invalid SQL.

### 3. LIKE / ILIKE patterns are not parameter-injection, but are wildcard-injectable

`%` and `_` in user input change pattern semantics (`Like("%"+input+"%")`).
Build the pattern with `squill.EscapeLike(input)` (escapes `\`, `%`, `_`) and
use one of the `*Escape` methods, which emit a dialect-safe `ESCAPE '\'`:
`usersName.LikeEscape("%" + squill.EscapeLike(input) + "%")`, or
`ILikeEscape` / `NotLikeEscape` / `NotILikeEscape` for the variants. The
pattern itself is still bound; the ESCAPE character is a literal (`'\\'` on
MySQL).

`OptionalILikePrefix` applies `EscapeLike` itself and emits the same `ESCAPE`
clause, so a request prefix cannot expand into a wildcard. Both optional
filters short-circuit an empty input to the constant predicate `1 = 1` (no
bind), so "empty means every row" also holds on Oracle where `''` is NULL; a
non-empty value/prefix is bound, and the prefix pattern is escaped once at
construction.

### 4. Identifier / type / function names built at runtime

If a name must be dynamic and cannot come from a `Table`/`Field`:

- validate against `^[A-Za-z_][A-Za-z0-9_]*$` (plus optional `schema.` prefix)
  and reject everything else,
- prefer a whitelist over validation,
- never accept dotted multi-token expressions.

Function names (`Func`, `WindowFunc`, `Keyword`), cast type names (`Cast`,
`CastType`, `NativeType`) are validated against a strict identifier/type
pattern at construction; invalid names fail at `ToSQL()`. Raw table strings in
`Raw`/plain expression strings bypass validation and quote nothing — keep them
constants. Savepoint names in `exec.Tx.Savepoint/RollbackTo` are validated with
the identifier pattern (tested with an injection attempt).

Newer identifier/name positions follow the same rule: `Collate(collation)`,
`Window(name)`, view/sequence/schema names, ALTER constraint names and index
`Using(method)` are quoted as identifiers (method additionally validated
against the identifier pattern); `DropConstraint` names and `ConstraintKind`
are typed. Enumeration positions use allowlists instead of strings where the
value is not an identifier: `IntervalUnit` (interval frames/literals),
`ExtractField`, referential actions.

Function-matrix cells are data-only and validated at `Build()` (both
`NewDialect` and `DeriveDialect`): a `FunctionCell` with `SupportNative` needs
a valid SQL identifier `Name` (the pattern above), `SupportNone` may carry
`Reason`/`Alternate` but no executable SQL, and `SupportEmulated` is rejected
because emulation writers need `ctx` and stay built-in. A user-defined
`Function` id and its `Name` are the only new SQL name source; they are never
interpolated as raw fragments and are rendered as `NAME(args...)` through the
render context, with values still bound (or dialect literals in `ToRawSQL`).
Errors name the function id/type or dialect, never bound values. Plain
`pg.Default` and other unextended dialects keep the built-in matrix and fail
closed with `*UnsupportedFunctionError` for user ids; `Func[T]` remains the
caller-owned escape hatch.

Derived dialects (`DeriveDialect`) copy the base into a separate immutable
instance without mutating it; chaining is rejected and per-instance function
cells never leak into `AllFunctions`, `FunctionMatrix()` or another dialect.
Factory mixing is also fail-closed: a nested statement rendered under a
different dialect identity returns `*DialectMismatchError` (`Helper:
"nested statement"`, naming origin and render dialects) with empty SQL/args
before any partial output. `Raw` text stays opaque and caller-owned.

### 5. Emulation must not silently diverge

Emulated features are deterministic rewrites and are marked `emulated` in
`featureSupport`:

- `ILIKE` -> `LOWER(a) LIKE LOWER(b)` (locale/ASCII limitations: SQLite
  `LOWER` is ASCII-only; collation differences remain; plain B-tree indexes on
  the column are not used — create expression indexes if needed).
- MySQL `NULLS FIRST/LAST` -> leading `IS NULL` / `IS NOT NULL` sort key (the
  sort expression is rendered twice, so binds repeat and indexes may not apply).
- MySQL `IS [NOT] DISTINCT FROM` -> `<=>` / `NOT (a <=> b)` (renders each
  operand once). Oracle has no `<=>` and uses explicit NULL checks, which
  render operands/binds more than once.
- Aggregate `FILTER (WHERE ...)` off PostgreSQL/SQLite -> `CASE WHEN ...`.
- MySQL `VALUES` statement -> `VALUES ROW(...), ROW(...)`.
- Oracle upserts -> `MERGE` (one `SELECT ... FROM dual` source per row, joined
  with `UNION ALL`); Oracle 11g inserts -> `INSERT ALL`.
- Oracle omits `AS` for table aliases and the `RECURSIVE` keyword.
- Oracle 11g pagination via nested `ROWNUM`.
- Oracle treats empty string as NULL; beware behavior differences for values.

Because some emulations re-render an operand, a volatile function expression
there is evaluated more than once in the generated SQL; prefer binding computed
values when that matters.

Unsupported features return `*UnsupportedError` — fail closed. Never add a
silent fallback that changes semantics or needs an extra round-trip without an
explicit design decision.

### 6. Logging, errors and PII

- `ToSQL()` returns `(sql, args)` separately; errors from rendering do not
  include bound args. `Raw` error messages quote the raw SQL fragment so a
  developer can locate it — keep raw SQL free of secrets.
- Do not log `args` by default (passwords, tokens, PII). If debug logging is
  added later, mask values.
- Codegen (`cmd/squill-gen`) must not print DSNs/passwords; `-dsn` accepts only
  `env:NAME`/`file:PATH`. Use least-privilege read-only introspection users.

### 7. Exec layer (`squill/exec`)

- `WithTx` / `WithTxOptions` roll back on returned errors and panics (panic is
  re-raised after rollback). Commit is explicit.
- `ExecBatch` executes rendered statements only: it never splits one to fit a
  bind budget. Produce statements that already fit with `InsertBuilder.Chunked`
  / `Value.InChunked`, then pass them.
- Use context timeouts and least-privilege database roles at call sites.
- Driver-level `Tx.ExecContext` etc. are exposed for raw commands: same
  constants-only rule applies to their query strings.

### 8. DDL builders and codegen (codegen future)

- DDL builders (`CreateTable`, `CreateTableAs`, `CreateIndex`, `DropIndex`,
  `AlterTable`, `DropTable`, `Truncate`, `CreateView`, `DropView`,
  `CreateSequence`, `DropSequence`, `CreateSchema`, `DropSchema`) quote
  table/column/object identifiers and escape string literals as described in
  §2; dynamic names still belong in code constants.
- DDL expressions (column `DEFAULT`/`GENERATED`, table/index `CHECK` and partial
  `WHERE`, `ColumnDefaultExpr`, `Cycle` values) **cannot bind parameters**:
  `writeDDLExpr` rejects an expression that adds bound arguments instead of
  emitting a placeholder the server cannot accept. Use constants or `Raw`
  literal SQL there.
- Codegen (`squill/gen` + `cmd/squill-gen`, spec: [`codegen.md`](codegen.md), audit: [`audit-0.3.7.md`](audit-0.3.7.md)):
  - `harvest` prints read-only SQL. `-schema` names are dialect-aware SQL
    literals: NUL/control characters rejected, `\` rejected for PostgreSQL/MySQL
    (escape-enabled configurations), non-ASCII rejected for MySQL (charset
    unknown at render time). Names **never** appear in the `--` comment header,
    so a newline cannot terminate the comment and execute the remainder.
  - `-dsn` accepts only `env:NAME` or `file:PATH`; literal DSNs are rejected
    before any connection attempt, so credentials cannot leak through `ps` or
    shell history. Driver errors have the resolved DSN **and its password**
    (raw/percent-encoded) replaced with `<dsn>` before wrapping (tested).
    A `file:` DSN uses its first line, capped at 64 KiB; extra non-empty lines
    are rejected.
  - Live introspection is bounded (1,000,000 rows / 256 MiB), uses one
    connection with a context deadline (default 30s), and scans text only
    (`sql.NullString`). Oracle runs inside an explicit `SET TRANSACTION READ
    ONLY` transaction (the statement is transaction-scoped); other dialects use
    session settings.
  - Type maps are reviewed data: `go` values must match a strict type-expression
    grammar (no arbitrary declarations), imports are allowlisted, and
    `cmd/catalog` validates with the generator's own parser.
  - `gen.WriteFiles` writes atomically and refuses to overwrite files without
    the `// Code generated by squill-gen. DO NOT EDIT.` header; generated names
    are fixed (`schema.go`, `rows.go`).
  - `gen` never imports a database driver: the caller links it, so the core
    module stays dependency-free. The `unknown driver` error explains this.
  - Generated schema files are the trust boundary for identifiers; review their
    diffs like code. `db` tags are `strconv.Quote`d, so exotic column names
    cannot corrupt the tag.
  - Introspection queries must stay read-only and schema-scoped (`-schema`).

### 9. Parameter budgets fail closed

- Server bind limits are enforced by `ToSQL`, not discovered after a successful
  build: PostgreSQL/MySQL 65,535 parameters, SQLite 32,766, Oracle 65,535 plus
  1,000 expressions per `IN` list. The check runs once on the finished
  statement, so every bind counts (nested subqueries, emulated NULL-safe
  comparisons, upsert tails, `Raw` arguments).
- Over budget is an error naming the limit and the remedy (`InChunked`,
  `InsertBuilder.Chunked`). The builders never split, clamp or rewrite a
  statement on their own: a silent `IN` → `OR` rewrite would change the plan,
  and splitting rows would silently make a partial batch look complete.
- `InChunked` refuses more than eight lists (Oracle caps SQL text at 64 KB) and
  `Insert.Chunked` refuses shapes whose meaning does not survive the split
  (`RETURNING`, `WITH`, `FromSelect`, `DefaultValues`).
- Budgets describe server behaviour, not query syntax, so they are not
  `features.go` cells; an external `Dialect` without the optional
  `paramBudget` interface is treated as uncapped. Do not emulate a cap in a
  node.
- Tuple lists (`Row(...).In(tuples...)`) get no separate check: Oracle is the
  only capped dialect and rejects row values outright (`FeatureRowValues`),
  while PostgreSQL/MySQL/SQLite have no list cap.

### 10. Literal SQL rendering (`ToRawSQL`)

`stmt.ToRawSQL()` / `squill.ToRawSQL(stmt)` is a new, **explicit** literal sink:
it renders the statement with every bound value inlined as a dialect literal
instead of emitting a placeholder and args. It exists for text-only transports,
`EXPLAIN`, logging and replay; `ToSQL()` stays the default execution path and
`Statement` is unchanged (optional `RawSQLer` interface; custom statements fail
closed). Values still enter only through typed/bound value positions; the SQL
string passed to `Raw`/`RawSQL` is code and must stay a constant — never
concatenate request data into it.

The literal writer is dialect data (built-in dialects only; `NewDialect` and
external `Dialect` implementations fail closed; a `DeriveDialect` copy inherits
the base's verified writer). There is no user-supplied literal writer hook. The
writer **fails closed per value kind**:

- `nil` -> `NULL`; bool -> `TRUE`/`FALSE` on native `FeatureBoolLiteral`
  dialects (Oracle fails closed); integers -> decimal; floats -> shortest
  round-trip decimal with `NaN`/`±Inf` rejected.
- Strings go through the same rules as DDL defaults (`checkStringLiteral`):
  NUL rejected everywhere; `'` doubled; MySQL doubles `\` and rejects non-ASCII
  bytes; PostgreSQL rejects `\` (`standard_conforming_strings` is unknown to
  the builder).
- `[]byte` uses dialect hex/binary literals: PostgreSQL
  `E'\\x..'::bytea` (explicit escape string, independent of
  `standard_conforming_strings`), MySQL/SQLite `X'..'`, Oracle
  `HEXTORAW('..')`; only hex digits are interpolated. A nil slice renders
  `NULL`.
- `time.Time`, other slices, structs, `driver.Valuer` and custom types fail
  closed with an error naming argument position and Go type (never the value),
  returning no partial SQL.
- Shared binds (`Param`, `OptionalEq`, ...) inline the value at every
  occurrence. Oracle's 64 KB statement-text cap is enforced; the IN-list
  expression cap still applies; the bind-parameter budget does not (there are
  no binds).
- Fuzz targets (`rawsql_fuzz_test.go`) check string escaping and byte literals;
  `rawsql_test.go` table-tests all dialects/values and the mixing of nested
  queries/CTEs/UNION/upsert; conformance cases `optional_eq_raw`, `param_raw`
  and `literal_values_raw` execute literal SQL on real engines.

### 11. Test-only literal inlining (`internal/conformance`)

The conformance harness has to turn `(sql, args)` into a script an engine CLI
can run, so its baseline cases inline bound values with a **test-only**
helper. That code is **test-only and never shipped**: it lives in
`internal/conformance`, refuses values it cannot quote (NUL bytes, booleans,
times, byte slices), and the workflow pins MySQL's client to `utf8mb4` so
non-ASCII fixtures are not charset-dependent. The `*_raw` conformance cases
use the shipped `ToRawSQL` path (`embedRaw`) instead, so both paths are
exercised; neither is a precedent for post-processing arbitrary SQL strings.
The library still binds every value by default.

## Test expectations for security-relevant changes

- `security_test.go` covers: dialect-safe string literal escaping (MySQL
  backslash breakout, trailing backslash, NUL rejection, non-finite floats),
  `StringAgg` separator escaping, identifiers/aliases with embedded quote
  characters, the custom-`Dialect` fallback path, and `Raw` placeholder/arg
  mismatch errors.
- `budget_test.go` covers the fail-closed parameter budgets: the per-list limit
  (Oracle 1,000), statement-wide counts, `InChunked` chunk ordering and
  numbering, the eight-list ceiling, `Insert.Chunked` derived/explicit splits,
  and the shapes it refuses.
- New literal/identifier sinks have positive escaping tests:
  `operators_test.go` (`COLLATE` quote doubling, `AT TIME ZONE` literal
  escaping, `INTERVAL` unit rejection, `Using` method validation),
  `ddl28_test.go` (`NEXTVAL`/`CURRVAL` escaping), `ddl_extra_test.go` /
  `ddl28_test.go` (DDL bind rejection for checks, generated columns, index
  expressions).
- `mysql_multibyte_test.go`: GBK/SJIS-style byte pairs ending in `0x5c`/`0x27`
  and any non-ASCII byte are rejected for MySQL inline literals, ASCII escaping
  still doubles `'` and `\`, and PostgreSQL keeps Unicode literals.
- `rawsql_test.go` + `rawsql_fuzz_test.go`: ToRawSQL literal matrix per dialect
  (nil/bool/int/uint/float/string/bytes), MySQL backslash/ASCII and PostgreSQL
  backslash/NUL rejection, Oracle 64 KB cap, bind-budget bypass with IN-list
  cap kept, shared binds inlined twice, lookalike strings (`$1`, `?`, `??`),
  unsupported types (`time.Time`, slices, `driver.Valuer`) and custom/external
  dialect fail-closed; fuzz string/byte renderers against independent escaping
  expectations. Conformance `*_raw` cases execute literal SQL on real engines.
- `concurrency_test.go` + `exec/concurrency_test.go`: parallel `ToSQL` on one
  built statement, parallel `Clone` extension (independence), shared expression
  rendering across dialects, and concurrent `StmtCache` use. The full suite is
  run with `-race` in the hardening pass.
- Placeholder/arg mismatch errors for `Raw` and `RawSQL` (both directions).
- Savepoint name rejection tests.
- Unknown dialect features return `*UnsupportedError`.
- `EscapeLike` covers `%`, `_`, `\` and combinations (`enhancements_test.go`).

## Concurrency

- Built-in dialects and `featureSupport`/`typeNames` maps are immutable after
  init; `ToSQL()` on a constructed builder is read-only and safe to call
  concurrently, provided the builder/expression is not mutated.
- Builders mutate in place and return the receiver. Chainable expression
  methods (`Agg.Distinct/OrderBy/WithinGroup/Filter/Over`, `Case.When/Else`,
  `WinFn.Over`, `StringAgg.OrderBy`, `OrderTerm.NullsFirst/Last`) also mutate
  the receiver: do not share a value across goroutines while configuring it —
  build per query or treat it as frozen once shared.
- `Raw`/`RawValue`/`RawSQL` keep the variadic args slice; do not mutate a
  caller-owned slice after passing it.

## Review checklist

- [ ] No user input reaches identifier/type/function/raw SQL positions; user
      function ids/cells are validated identifiers and never raw fragments.
- [ ] Derived/user function cells stay per-instance; mixed-factory nested
      statements fail closed with no SQL.
- [ ] New literal/identifier sinks are documented as code-constant-only, escaped
      via `writeSQLStringLiteral` / quoted via `c.ident`, and tested.
- [ ] `ToRawSQL` literal writers fail closed per unsupported value kind
      (never `fmt.Sprintf`/`String()`) and errors name type/position, not value.
- [ ] DDL expressions reject bound parameters (`writeDDLExpr`).
- [ ] Token positions use allowlists/typed values (`IntervalUnit`,
      `ExtractField`, `ConstraintKind`, referential actions, `Using` methods).
- [ ] Values use `bindVal` / `c.bind` (never `fmt.Sprintf` into SQL).
- [ ] Dynamic choices are whitelisted to typed code values.
- [ ] New dialect behavior is `native` / `emulated` / `unsupported` in
      `features.go`, with behavior test + support-matrix page regen.
- [ ] Errors do not leak secrets or bound args.
- [ ] Any new `Raw`-like API documents the constant-only rule.
