-- Harvest built-in SQLite functions as one JSON document.
--
-- Usage (from repo root):
--   sqlite3 :memory: < catalog/harvest/sqlite.sql > catalog/functions/sqlite.json
--
-- Then refresh the dashboard:
--   go run ./cmd/catalog
-- and commit both catalog/functions/sqlite.json and docs/catalog.html.
SELECT json_object(
  'dialect', 'sqlite',
  'source', 'PRAGMA function_list',
  'harvested_at', date('now'),
  'server_version', sqlite_version(),
  'functions', json_group_array(json_object(
      'name', name,
      'n_arg', narg,
      'type', type,
      'enc', enc
  ))
)
FROM (
  SELECT name, narg, type, enc
  FROM pragma_function_list
  ORDER BY name, narg, type, enc
);
