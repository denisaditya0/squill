-- Harvest built-in PostgreSQL functions/aggregates/window functions as one JSON document.
--
-- Usage (from repo root):
--   psql "$DATABASE_URL" -At -f catalog/harvest/postgres.sql > catalog/functions/postgresql.json
--
-- Then refresh the dashboard:
--   go run ./cmd/catalog
-- and commit both catalog/functions/postgresql.json and docs/catalog.html.
SELECT json_build_object(
  'dialect', 'postgresql',
  'source', 'pg_catalog.pg_proc',
  'harvested_at', to_char(current_date, 'YYYY-MM-DD'),
  'server_version', current_setting('server_version'),
  'functions', COALESCE(json_agg(json_build_object(
      'name', p.proname,
      'args', pg_get_function_identity_arguments(p.oid),
      'returns', pg_get_function_result(p.oid),
      'kind', CASE p.prokind
                WHEN 'a' THEN 'aggregate'
                WHEN 'w' THEN 'window'
                WHEN 'p' THEN 'procedure'
                ELSE 'function'
              END
    ) ORDER BY p.proname, pg_get_function_identity_arguments(p.oid)), '[]'::json)
)
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace
WHERE n.nspname = 'pg_catalog';
