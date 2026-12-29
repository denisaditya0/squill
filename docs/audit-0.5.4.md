# Audit 0.5.4 — logic and semantics

A logic review was run after `v0.5.4` (coverage recovery) to identify bugs, dead code, and semantic gaps. Findings are split by disposition.

## Fixed in `0.5.4`

| ID | Severity | Finding | Fix |
|---|---|---|---|
| B1 | high | `schema.Diff` failed to emit `RenameColumn` (lookup by name always matched itself); renames silently became DropColumn + AddColumn. | Implemented conservative rename pairing (identical type+nullability, unambiguous from removed side). |
| B2 | high | `schema.Diff` panicked (index out of range) when a namespace in `s` was absent from `other`. | Replaced positional indexing with namespace-qualified map lookups. |
| B3 | high | `schema.Diff` cross-namespace matching was positional (s.Names[i] vs other.Names[i]); swapped namespace order reported phantom drops, and same-table-name in multiple namespaces caused incorrect matches. | Implemented `tableKey{ns, name}` for all lookups. Tables moved between namespaces are now correctly reported as DropTable + AddTable. |
| B5 | med | `schema.Change.NS` was always empty for column-level changes. | Populated `NS` for all change types. |
| B6 | med | `ALTER TABLE ... RENAME TO` updated the table name in the slice but left the `tableIndex` map stale; later statements using the new name failed with "unknown table" and old names shadowed new CREATE TABLEs. | `tableIndex` now updated synchronously on rename (delete old key, set new), with duplicate-name validation. |
| B8 | low | Unreachable Oracle parser branches: `NOT DEFERRABLE` in `parseColumn` was dead (consumed by `not` at line 494); `ORGANIZATION EXTERNAL` check was placed after a failing `acceptOne("index", "heap")`. | Removed dead `NOT DEFERRABLE` copy in `parseColumn`; reordered `ORGANIZATION EXTERNAL` check to fire before `acceptOne` (specific error now observable). |
| B9 | med | `CreateMigrationManifest` swallowed `readManifest` errors; a corrupt `migrations.json` silently reset all `applied` flags to false. | Propagated `readManifest` error to prevent silent state loss. |
| B10 | nit | `CreateMigrationManifest` sorted the caller's migration slice in place. | Now sorts a local copy. |
| B4 | med | `AddConstraint`/`DropConstraint` never emitted; `Diff` does not compare PK/Unique/FK/CHECK constraints. | **Fixed via shape-based diff (Option A)**: `Table.Checks []string` added (additive, no API break); `Diff` now emits `AddConstraint`/`DropConstraint` with a new `Change.ConstraintType` field for PK/Unique/FK/CHECK. Named-constraint identity (Option B) remains deferred — it is a **future API-breaking spec** (adds `Name` to PK/UK/FK and a `Checks{Name,Expr}` struct) that needs a name-policy decision (auto-generated names like `users_pkey`/`t_ibfk_1` are non-deterministic, so B requires a name-insensitive fallback that is exactly Option A's logic). |

## Deferred

| ID | Severity | Finding | Rationale |
|---|---|---|---|
| B7 | low | MySQL prefix/functional index parts (e.g. `name(10)`, `(score + 0)`) are silently truncated to the base column name. | Deferred: requires extending the `schema.Table` model to support index prefix lengths and expressions. |
| B11 | info | v0.5.2 release notes overstate `CheckMigrations` safety checks ("type-compatibility matrix"); the risky-change loop is currently an empty TODO. | Deferred: implementing real type-compatibility detection requires a full schema diff (not just SQL strings) to be passed into `CheckMigrations`. Documented as an overclaim in v0.5.2 notes. |
| B12 | low | `parseDrop` parses `DROP TABLE` but does not remove the table from the schema model. | Pinned as intentional behavior for this parser's current scope (see `schema/ddl.go` doc comment). |
