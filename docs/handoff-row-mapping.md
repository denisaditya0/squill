# Handoff - single-source schema/row mapping for JSON transports (candidate, planned for `0.4.4`)

Status: **candidate** - scope only, not implemented, no tag until explicitly
approved. Sequenced after the `0.4.3` batch (function matrix, typed DML
assignments, checked column metadata); independent of the port-feedback and
scoped-fields work shipping in `0.4.2`.

## 1. Motivation

The hub's `user_credential.go` keeps the same table shape three times:

- `credCol* = squill.NewField[T](credTbl, "col")` - query side;
- `CredentialRow` struct fields - result side;
- `mapCredentialRow` string keys (`"ciphertext"`, `"nonce"`, ...) - mapping.

`cmd/squill-gen -rows` already generates `schema.go` (`Table`/`Field`) **and**
`rows.go` (one `db`-tagged struct per table) from DDL/JSON/DSN, but generated
rows target `exec.StructScan` over `database/sql` rows. The hub's db-rest
transport returns JSON `map[string]any` rows, with `bytea` as base64 envelopes
(`{"$bytea":"..."}`) and timestamps as raw strings. Generated rows cannot be
scanned directly there, and the generator is one-way (schema -> Go): a
hand-written `CredentialRow` cannot drive `NewField` generation.

Both authoring styles should remain valid: generate from schema/struct once, or
keep writing `NewField` manually where naming/transport types differ.

## 2. Scope (proposed, additive)

1. **Single-source generation, both directions where practical**
   - Schema-first (exists): `squill-gen -ddl/-dsn -rows` emits `schema.go` +
     `rows.go`.
   - Optional struct-first: a `db`-tagged Go struct can drive generated
     `schema.go` (`Table`/`Field`) via `go/ast`/codegen (not runtime
     reflection), so `CredentialRow` + `NewField`s do not diverge.
   - Manual `NewField` stays fully supported; docs show both styles side by side.
2. **JSON map-row scanner**: map `map[string]any` / `[]map[string]any` into a
   `db`-tagged struct with the same tag/column matching rules as
   `exec.StructScan` (unknown columns fail, nullable pointer/`sql.Null[T]`,
   cached scan plans, zero third-party deps). Candidate location is a small
   stdlib-only package/helper, not `database/sql`-bound.
3. **Custom field decoders**: a `DecodeValue(any) error`-style hook on custom
   row field types (or a small type registry) so db-rest `{"$bytea":...}`
   base64 bytea, timestamp strings and `null`/blank values decode without
   hand-written `mapCredentialRow`: `decodeBytea`, `str(r["key"])` loops and
   duplicated key strings disappear.
4. **Adoption example**: generate `users` + `testing_hub_user_credential` schema
   and rows from a checked-in DDL snapshot (`-table` filters), then either use
   the generated row + scanner or keep manual `NewField` where needed; verify
   identical results to the current mapper.

## 3. Open design questions

- Struct-first input: `go/ast` parsing of `db` tags in the generator (safe,
  no reflection) vs schema-first only with row structs as output. Do not add
  runtime reflection for query building - it loses compile-time `Field[T]`
  typing.
- Scanner API surface and package: `squill/row`, an `exec` subpackage, or core
  helper; must not pull `database/sql` into a JSON-transport path.
- Null/missing semantics for JSON maps: absent key vs `null`, nullability style
  parity with `exec.StructScan`, unknown column errors.
- Decoder shape: interface on the field's Go type (like `sql.Scanner` for JSON
  values) vs per-field tag/registry. Today `gen.Config.TypeMap` maps SQL column
  types to Go globally (`numeric` -> `string`, `bytea` -> `[]byte`, timestamps
  -> `time.Time`); there is no per-column override and no decode hook, so
  bytea-as-base64 and timestamp-string transports need a decision (extend
  `TypeMap`, or keep decoding in the scanner).
- Whether the generator can also read struct tags to emit `schema.go`, or the
  documented answer is simply "schema-first gen + scanner" plus manual
  `NewField` as the escape hatch.

## 4. Non-goals

- Runtime reflection-based field derivation (`Struct[T](table)`) for query
  building.
- ORM features (relations, lazy loading, identity map, sessions).
- Changing the db-rest transport or adding a database driver to the main module.
- Breaking manual `NewField` usage or existing `squill-gen` output.

## 5. Acceptance (candidate DoD)

- Additive only; default `squill-gen` output unchanged unless a new flag/style
  is used.
- DDL fixture covering hub `users` + `testing_hub_user_credential` generates
  `schema.go` + `rows.go`; map scanner decodes base64 bytea and string
  timestamps to the same values as `mapCredentialRow`; parity tests against
  `exec.StructScan` for `database/sql` rows.
- Hub adoption sample removes hand `credCol*` (or keeps them as manual-style
  comparison) and `CredentialRow`/`mapCredentialRow` is replaced by generated
  row + scanner; tests for missing/unknown columns, nullable fields, bytea
  envelope and blank strings.
- No new dependencies; catalog unchanged 230/230; `docs/reference.md`,
  `docs/codegen.md`, README and security docs updated; `go test -race ./...`
  and coverage floors green.
- Release notes/CHANGELOG/roadmap status only after explicit approval.
