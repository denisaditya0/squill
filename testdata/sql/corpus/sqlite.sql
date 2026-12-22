-- S1 simple paged select
SELECT "d"."id", "d"."status"
FROM "datatest" "d"
WHERE "d"."env" = ?
ORDER BY "d"."id" DESC
LIMIT 20 OFFSET 40;

-- S2 upsert: ON CONFLICT DO NOTHING / DO UPDATE
INSERT INTO "service_host" ("host", "active") VALUES (?, ?)
ON CONFLICT ("host") DO NOTHING;

-- S3 INSERT OR IGNORE
INSERT OR IGNORE INTO "service_host" ("host", "active") VALUES (?, ?);

-- S4 time window: SQLite has no interval type, only datetime() modifiers
SELECT "e"."id"
FROM "epc_execution" "e"
WHERE "e"."updated_at" < datetime('now', '-35 minutes');

-- S5 json access
SELECT json_extract("j"."payload", '$.status') AS "status"
FROM "epc_execution" "j"
WHERE json_extract("j"."payload", '$.status') = ?;

-- S6 DDL the generator has to survive: WITHOUT ROWID is a table option
CREATE TABLE "kv" ("k" TEXT PRIMARY KEY, "v" BLOB) WITHOUT ROWID;

-- S7 STRICT is a separate table option (no comma list: squill rejects one)
CREATE TABLE "kv_strict" ("k" TEXT PRIMARY KEY, "v" BLOB) STRICT;
