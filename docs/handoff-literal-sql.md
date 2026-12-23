# Handoff - literal/raw SQL rendering mode (`ToRawSQL`) (candidate, planned for `0.4.4`, security-gated)

Status: **implemented on main** - still **security-gated**: explicit approval is
required before this is tagged/released (roadmap takeaway 6 / `DB.Interpolate`
policy). Scope captured from the `apimicro-testing-hub` /
`apimicro-testing-worker` ports. Additive: `ToSQL` and the `Statement`
interface are unchanged.

## 1. Motivation

`ToSQL()` returns `(sql, args)` for bind-capable transports (drivers, db-rest
`/api/query/params`). Text-only transports and tooling need a complete SQL
string with the values rendered into it:

- the worker's `utils.Query` text path currently interpolates with
  go-sqlbuilder (`sqlbuilder.PostgreSQL.Interpolate`), which rejects non-byte
  slices (`ErrInterpolateUnsupportedArgs`, e.g. `pg.AnyOf`'s `[]string`);
- logging, `EXPLAIN`, replay in `psql`, conformance/golden SQL, and
  non-`database/sql` transports all want literal SQL.

A `ToRawSQL() (string, error)` on the statement gives one dialect-correct path
instead of every consumer hand-rolling (or retaining) an interpolator.

**Not just `ToSQL` minus args.** A string with `$1`/`?` placeholders and no
arguments is not executable SQL. `ToRawSQL` must inline each bound value as a
dialect literal (or fail closed). The name `ToRawSQL` is provisional; it sits
close to the `DB.RawSQL(...)` input constructor - alternatives are
`ToLiteralSQL` / `ToInlineSQL`.

## 2. API shape

```go
// on every concrete builder + rawStatement, like ToSQL
func (b *SelectBuilder) ToRawSQL() (string, error)

// optional interface for callers holding a Statement (Statement itself is
// NOT changed - adding a method there would break external implementations)
type RawSQLer interface { ToRawSQL() (string, error) } // name TBD
func ToRawSQL(stmt Statement) (string, error)          // custom/unknown -> error
```

- Returns `(string, error)`: any value that cannot be rendered safely returns
  an error and no SQL, never partial output.
- Applies to `Raw(...)` arguments and `DB.RawSQL` commands too (`?`/`??`
  rewritten per dialect, args inlined at the bind point).
- `ToSQL()` stays the default execution path; `ToRawSQL` is opt-in per call for
  text transports, logging/replay, tooling - never a silent replacement.

## 3. Rendering design

- **Inline at bind time, not by post-processing SQL.** Rendering runs with an
  inline mode on `ctx`: `c.bind(v)` writes a quoted literal through the
  dialect's literal writer instead of emitting a placeholder. Post-processing
  `(sql, args)` would need a SQL parser to skip placeholders inside string
  literals, dollar-quoted text, comments and `Raw` fragments, and could inline
  with the wrong dialect. The dialect that rendered the statement is the only
  one that can quote its arguments (same rule as roadmap takeaway 6).
- **Dialects:** the literal writer is dialect data, not `d.Name()` branches.
  Custom dialects without an implementation return `*UnsupportedError`/error
  (optional interface, same pattern as `paramBudget`), never a guessed format.
- **Budget interaction:** inlining means no bound parameters, so the bind
  budget does not apply; `maxInList` expression caps still do. Document that
  `InChunked` / `InsertBuilder.Chunked` exist for bind budgets, while text
  length/server limits remain the caller's concern.

### Literal writer (fail closed per value kind)

| Value | Inline rendering | Notes |
|---|---|---|
| `nil` | `NULL` | |
| bool | `TRUE`/`FALSE` | Oracle 11g/12c SQL has no boolean literal - use `1`/`0` only if conformance proves it, else error |
| int/uint | decimal digits | `uint64` fits decimal everywhere |
| float32/64 | shortest round-trip decimal | reject `NaN` / `±Inf` (same rule as DDL `Default(float)`) |
| `string` | `'` doubled | NUL rejected everywhere; PostgreSQL backslash policy (reject unless a deterministic `E'...'`/hex path is approved); MySQL ASCII-only by default (legacy multibyte charsets make bytewise backslash doubling unsafe) unless a charset-safe hex introducer path is designed and verified; Oracle `''` is NULL - document |
| `[]byte` | dialect hex literal (`X'..'` MySQL/SQLite, `'\x..'::bytea` PG, `HEXTORAW('..')` Oracle) | verify exact form per engine in conformance |
| `time.Time` | dialect timestamp/date literal | timezone/precision semantics must match what the driver would send; if not exactly reproducible, fail closed (first slice may reject `time.Time`) |
| `[]T` slices | dialect array literal (e.g. PG `ARRAY[...]`) | optional first slice; this is what would let `pg.AnyOf` work on text transports without a slice codec. Not JSON/map/struct |
| `driver.Valuer` / custom | error | no `String()`/`fmt` guessing |

- Errors name the value type/position, not the value itself (do not leak
  secrets into logs/errors; consistent with `ToSQL` error policy).
- All temporary string/byte escaping is tested against placeholder-lookalike
  and injection inputs: `$1`, `?`, `??`, quotes, doubled quotes, backslashes,
  trailing backslash, NUL, non-ASCII/GBK-style edge bytes, newlines, dollar
  quotes, comments, SQL keywords.
- Prefer fail-closed over "close enough": a value the writer cannot quote
  safely is an error with a pointer to `ToSQL` + a bind-capable transport.

## 4. Non-goals

- Adding `ToRawSQL` to the `Statement` interface (breaking for external
  implementations); use the optional interface.
- Changing `ToSQL` or making inlining the default.
- A general SQL parser/interpolator over arbitrary SQL strings.
- Supporting every Go type in the first slice (start with the scalar table
  above; add slices/JSON/time only with conformance evidence).
- Using `ToRawSQL` with untrusted SQL fragments - the trust boundary stays:
  values are escaped, SQL text is code.

## 5. Acceptance (candidate DoD)

- `ToRawSQL() (string, error)` on every built-in builder + `rawStatement`, plus
  the optional interface helper (custom statements fail closed).
- Literal writer per built-in dialect with table-driven tests, security fuzz
  for strings/bytes, and real-engine conformance comparing `ToRawSQL` execution
  to the parameterized `ToSQL` result for every supported value kind.
- Placeholder/arg reuse, nested subqueries, CTE/UNION/upsert, `Raw` args, and
  placeholder-lookalike values (`$1`, `?`, `??`) covered.
- Literal mode and shared binds (`Param`, `OptionalEq`, `OptionalILikePrefix`):
  the literal renderer inlines the value at every occurrence instead of
  emitting a placeholder (two literals for a reused value); add conformance
  cases (`optional_eq_raw`, `param_raw`) across the engines.
- Budgets in literal mode: `ToRawSQL` skips the bind-parameter and IN-list
  budget checks (there are no binds) and applies a conservative statement-text
  length guard instead (Oracle caps SQL text at 64 KB; MySQL's
  `max_allowed_packet` stays server-side), with an error naming `InChunked` /
  `InsertBuilder.Chunked`. The exact limit is chosen in the security review.
- `docs/security.md` updated with the new literal sink + review checklist;
  `docs/reference.md`, README, `docs/migrating-from-go-sqlbuilder.md` §4
  updated (replace local interpolators / go-sqlbuilder once approved).
- Additive only; no new dependencies; `ToSQL` byte-identical for all existing
  statements; `go test -race ./...`, coverage floors, catalog unchanged.
- Release mechanics only after explicit approval (this candidate is
  security-gated; roadmap takeaway 6).

## 6. Implemented on main (2026-12-23) - decisions made

- API: `ToRawSQL() (string, error)` on every built-in statement builder
  (`Select`, `Insert`, `Update`, `Delete`, `Union`, `Values`, all DDL builders,
  `Column`/`ForeignKey` wrappers) and `rawStatement`; optional
  `RawSQLer` interface + `squill.ToRawSQL(stmt)` helper; custom statements
  fail closed. `Statement` and `ToSQL` are unchanged.
- Literal writer is built-in dialect data (`dialect.go`, `literalEnabled`);
  `NewDialect` and external `Dialect` implementations fail closed.
- Supported values: `nil` -> `NULL`; bool -> `TRUE`/`FALSE` where
  `FeatureBoolLiteral` is native (Oracle fails closed); all int/uint widths;
  finite `float32`/`float64`; `string` via `checkStringLiteral` (NUL rejected,
  MySQL backslash + ASCII-only, PostgreSQL backslash rejected); `[]byte`
  (PostgreSQL `E'\\x..'::bytea`, MySQL/SQLite `X'..'`, Oracle
  `HEXTORAW('..')`; nil slice -> `NULL`). `time.Time`, other slices, structs,
  `driver.Valuer`/custom types fail closed with position/type errors (no value).
- Shared binds/optional filters inline at every occurrence; Oracle statement
  text cap is `65536` bytes; bind budget skipped; IN-list expression cap kept.
- Tests: `rawsql_test.go` (dialects/values/budgets/nested/reuse/fail-closed
  dialects), `rawsql_fuzz_test.go` (strings/bytes), conformance cases
  `optional_eq_raw`, `param_raw`, `literal_values_raw` via `embedRaw`
  (`internal/conformance`); docs `reference.md`, `security.md` §10, README,
  `migrating-from-go-sqlbuilder.md` §4 updated.
- Still open before release: run `gofmt`/`vet`/`go test -race`/coverage,
  optionally live-engine verify the new `E'\\x..'` / `X'..'` / `HEXTORAW`
  literals, then create `docs/release-notes/v0.4.4.md` and tag only after
  explicit approval.
