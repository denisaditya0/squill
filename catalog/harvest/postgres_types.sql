-- Harvest built-in PostgreSQL data types as one JSON document.
--
-- Usage (from repo root):
--   psql "$DATABASE_URL" -At -f catalog/harvest/postgres_types.sql > catalog/types/postgresql.json
--
-- Includes base/domain/enum/range/multirange types in pg_catalog, excluding
-- internal array element names (_foo) and pg_* internals. The "array" field
-- records the corresponding array type rendered by format_type (e.g. text[]).
SELECT json_build_object(
  'dialect', 'postgresql',
  'source', 'pg_catalog.pg_type',
  'harvested_at', to_char(current_date, 'YYYY-MM-DD'),
  'server_version', current_setting('server_version'),
  'types', COALESCE(json_agg(json_build_object(
      'name', t.typname,
      'sql', pg_catalog.format_type(t.oid, NULL),
      'kind', CASE t.typtype
                WHEN 'b' THEN 'base'
                WHEN 'd' THEN 'domain'
                WHEN 'e' THEN 'enum'
                WHEN 'r' THEN 'range'
                WHEN 'm' THEN 'multirange'
              END,
      'category', t.typcategory,
      'array', CASE WHEN t.typarray <> 0 THEN pg_catalog.format_type(t.typarray, NULL) END
    ) ORDER BY t.typname), '[]'::json)
)
FROM pg_type t
JOIN pg_namespace n ON n.oid = t.typnamespace
WHERE n.nspname = 'pg_catalog'
  AND t.typtype IN ('b', 'd', 'e', 'r', 'm')
  AND t.typname NOT LIKE '\_%'
  AND t.typname NOT LIKE 'pg\_%';
