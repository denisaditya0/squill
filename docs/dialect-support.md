# Dialect support matrix

Single source of truth: `featureSupport` in `features.go`; read it with
`squill.SupportMatrix()` or render it with `squill.SupportMatrixMarkdown()`.
Levels: `native` = emitted as-is, `emulated` = deterministic core rewrite,
`unsupported` = `*UnsupportedError` (fail closed). The Pages landing page and
catalog render the same matrix from `features.go`; this file is the
test-enforced copy (`TestREADMESupportMatrixInSync`).

<!-- support-matrix:start -->
| Feature | postgresql | mysql | sqlite | oracle (12c+) | oracle (11g) |
|---|---|---|---|---|---|
| ILIKE | native | emulated | emulated | emulated | emulated |
| RETURNING | native | unsupported | native | unsupported | unsupported |
| NULLS FIRST/LAST | native | emulated | native | native | native |
| RIGHT JOIN | native | native | native | native | native |
| FULL OUTER JOIN | native | unsupported | native | native | native |
| AS for table aliases | native | native | native | emulated | emulated |
| RECURSIVE keyword | native | native | native | emulated | emulated |
| aggregate FILTER (WHERE ...) | native | emulated | native | emulated | emulated |
| ORDER BY inside aggregate | native | unsupported | native | unsupported | unsupported |
| WITHIN GROUP (ORDER BY ...) | native | unsupported | unsupported | native | native |
| window functions (OVER) | native | native | native | native | native |
| GROUPS window frame | native | unsupported | native | unsupported | unsupported |
| named WINDOW clause | native | native | native | native | unsupported |
| window frame EXCLUDE | native | unsupported | native | unsupported | unsupported |
| IGNORE/RESPECT NULLS (window functions) | unsupported | unsupported | unsupported | native | native |
| RANGE frame with INTERVAL bounds | native | native | unsupported | native | native |
| ARRAY_AGG | native | unsupported | unsupported | unsupported | unsupported |
| JSON aggregation (JSON_AGG / JSON_ARRAYAGG) | native | native | native | native | unsupported |
| BOOL_AND / BOOL_OR | native | unsupported | unsupported | unsupported | unsupported |
| GROUPING() | native | native | unsupported | native | native |
| COLLATE | native | native | native | unsupported | unsupported |
| AT TIME ZONE | native | unsupported | unsupported | native | native |
| EXTRACT(field FROM ...) | native | native | unsupported | native | native |
| INTERVAL value literals | native | unsupported | unsupported | native | native |
| bitwise operators (& | ~ << >>) | native | native | native | unsupported | unsupported |
| bitwise XOR | native | native | unsupported | unsupported | unsupported |
| ON CONFLICT ... WHERE (partial index predicate) | native | unsupported | native | unsupported | unsupported |
| ALTER COLUMN type | native | native | unsupported | native | native |
| ALTER COLUMN SET/DROP DEFAULT | native | native | unsupported | native | native |
| ALTER COLUMN SET/DROP NOT NULL | native | unsupported | unsupported | native | native |
| ALTER TABLE ADD CONSTRAINT | native | native | unsupported | native | native |
| ALTER TABLE DROP CONSTRAINT | native | native | unsupported | native | native |
| ALTER TABLE RENAME TO | native | native | native | native | native |
| CREATE OR REPLACE VIEW | native | native | unsupported | native | native |
| CREATE VIEW IF NOT EXISTS | unsupported | unsupported | native | unsupported | unsupported |
| DROP VIEW IF EXISTS | native | native | native | unsupported | unsupported |
| CREATE SEQUENCE | native | unsupported | unsupported | native | native |
| DROP SEQUENCE | native | unsupported | unsupported | native | native |
| DROP SEQUENCE IF EXISTS | native | unsupported | unsupported | unsupported | unsupported |
| CREATE TABLE AS SELECT | native | native | native | native | native |
| CREATE TEMPORARY TABLE | native | native | native | native | native |
| generated columns | native | native | native | native | native |
| expression indexes | native | native | native | native | native |
| DESC index columns | native | native | native | native | native |
| index INCLUDE columns | native | unsupported | unsupported | unsupported | unsupported |
| INSERT IGNORE | unsupported | native | native | unsupported | unsupported |
| REPLACE INTO | unsupported | native | native | unsupported | unsupported |
| ALTER TABLE ADD COLUMN IF NOT EXISTS | native | unsupported | unsupported | unsupported | unsupported |
| ALTER TABLE DROP COLUMN IF EXISTS | native | unsupported | unsupported | unsupported | unsupported |
| DROP TABLE CASCADE | native | unsupported | unsupported | native | native |
| NEXTVAL / CURRVAL | native | unsupported | unsupported | native | native |
| index USING method | native | native | unsupported | unsupported | unsupported |
| CREATE INDEX CONCURRENTLY | native | unsupported | unsupported | unsupported | unsupported |
| WITH CHECK OPTION | native | native | unsupported | native | native |
| CREATE SCHEMA | native | native | unsupported | unsupported | unsupported |
| CREATE SCHEMA IF NOT EXISTS | native | native | unsupported | unsupported | unsupported |
| DROP SCHEMA | native | native | unsupported | unsupported | unsupported |
| DROP SCHEMA IF EXISTS | native | native | unsupported | unsupported | unsupported |
| DROP SCHEMA CASCADE | native | unsupported | unsupported | unsupported | unsupported |
| CTE SEARCH FIRST BY | native | unsupported | unsupported | native | native |
| CTE CYCLE | unsupported | unsupported | unsupported | native | native |
| CTE CYCLE ... USING (PostgreSQL) | native | unsupported | unsupported | unsupported | unsupported |
| SELECT ... INTO | native | unsupported | unsupported | unsupported | unsupported |
| IDENTITY / AUTO_INCREMENT columns | native | native | emulated | native | unsupported |
| CREATE TABLE IF NOT EXISTS | native | native | native | unsupported | unsupported |
| boolean literals | native | native | native | emulated | emulated |
| upsert (ON CONFLICT / ON DUPLICATE KEY / MERGE) | native | native | native | emulated | emulated |
| upsert DO NOTHING | native | unsupported | native | unsupported | unsupported |
| upsert DO UPDATE ... WHERE | native | unsupported | native | native | native |
| upsert ON CONSTRAINT target | native | unsupported | unsupported | unsupported | unsupported |
| multi-row INSERT VALUES (...), (...) | native | native | native | emulated | emulated |
| IS DISTINCT FROM | native | emulated | native | emulated | emulated |
| IS TRUE / IS FALSE | native | native | native | emulated | emulated |
| IS UNKNOWN | native | native | emulated | emulated | emulated |
| regular expression match (~ / REGEXP_LIKE) | native | native | unsupported | native | native |
| DROP TABLE IF EXISTS | native | native | native | unsupported | unsupported |
| TRUNCATE TABLE | native | native | unsupported | native | native |
| CREATE INDEX IF NOT EXISTS | native | unsupported | native | unsupported | unsupported |
| partial index (WHERE) | native | unsupported | native | unsupported | unsupported |
| DROP INDEX IF EXISTS | native | unsupported | native | unsupported | unsupported |
| FOREIGN KEY implicit target (omit referenced columns) | native | unsupported | native | native | native |
| FOREIGN KEY ON UPDATE | native | native | native | unsupported | unsupported |
| FOREIGN KEY ON DELETE RESTRICT/SET DEFAULT/NO ACTION | native | native | native | unsupported | unsupported |
| INSERT DEFAULT VALUES | native | emulated | native | unsupported | unsupported |
| UPDATE ... FROM | native | unsupported | native | unsupported | unsupported |
| DELETE ... USING | native | unsupported | unsupported | unsupported | unsupported |
| CTE MATERIALIZED hint | native | unsupported | native | unsupported | unsupported |
| DISTINCT ON | native | unsupported | unsupported | unsupported | unsupported |
| SELECT ... FOR UPDATE | native | native | unsupported | native | native |
| SELECT ... FOR SHARE | native | native | unsupported | unsupported | unsupported |
| SKIP LOCKED | native | native | unsupported | native | native |
| NOWAIT | native | native | unsupported | native | native |
| FOR NO KEY UPDATE | native | unsupported | unsupported | unsupported | unsupported |
| FOR KEY SHARE | native | unsupported | unsupported | unsupported | unsupported |
| FOR UPDATE OF | native | native | unsupported | native | native |
| FOR UPDATE WAIT n | unsupported | unsupported | unsupported | native | native |
| FETCH FIRST ... WITH TIES | native | unsupported | unsupported | native | unsupported |
| OFFSET without LIMIT | native | emulated | emulated | native | emulated |
| GROUP BY ROLLUP | native | native | unsupported | native | native |
| GROUP BY CUBE | native | unsupported | unsupported | native | native |
| GROUP BY GROUPING SETS | native | unsupported | unsupported | native | native |
| LATERAL derived table | native | native | unsupported | unsupported | unsupported |
| UPDATE ... JOIN | unsupported | native | unsupported | unsupported | unsupported |
| parenthesized set-op branches | native | native | unsupported | native | native |
| INTERSECT ALL / EXCEPT ALL | native | native | unsupported | unsupported | unsupported |
| EXCEPT set operator (MINUS on Oracle) | native | native | native | emulated | emulated |
| VALUES statement | native | emulated | native | unsupported | unsupported |
| ANY / ALL / SOME | native | native | unsupported | native | native |
| ADD COLUMN keyword | native | native | native | emulated | emulated |
| multiple ALTER TABLE actions | native | native | unsupported | unsupported | unsupported |
| row value comparisons | native | native | native | unsupported | unsupported |
| GROUP BY column positions | native | native | native | unsupported | unsupported |
| ALTER TABLE combined RENAME COLUMN | unsupported | native | unsupported | unsupported | unsupported |
<!-- support-matrix:end -->

Notes:

- Pagination numbers are inlined as `uint64` literals (also avoids Oracle 12.1
  `row_limiting_clause` bind quirks); Oracle 11g wraps in `ROWNUM`.
- `RETURNING` renders fields unqualified (`RETURNING "id"`); `ILIKE` emulation is
  `LOWER(col) LIKE LOWER(?)`; Oracle omits `AS` for table aliases and `RECURSIVE`.
- SQLite version notes: `RETURNING` needs 3.35+, `FULL`/`RIGHT JOIN` needs 3.39+.
- Per-feature details and examples: [`reference.md`](reference.md).
- Function-level support (per-dialect cells for semantic/dialect-only helpers):
  [`function-matrix.md`](function-matrix.md) and the generated table in
  [`reference.md`](reference.md).
