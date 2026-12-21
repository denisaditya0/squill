-- Best-effort MySQL built-in function listing via the server help tables.
--
-- MySQL does not expose built-in functions in information_schema, so this uses
-- the curated help topics (mysql.help_topic) as a heuristic: topics whose name
-- is an uppercase identifier (ABS, CONCAT, JSON_EXTRACT, ...). Load help tables
-- first if `mysql.help_topic` is empty (mysql_upgrade / fill_help_tables.sql).
--
-- Usage:
--   mysql -N -B -e "source catalog/harvest/mysql.sql" > catalog/functions/mysql.json
--
-- For a definitive list compare with the official "Functions and Operators"
-- reference index for your server version.
SELECT JSON_OBJECT(
  'dialect', 'mysql',
  'source', 'mysql.help_topic (function-like topics)',
  'harvested_at', DATE_FORMAT(CURDATE(), '%Y-%m-%d'),
  'server_version', VERSION(),
  'functions', JSON_ARRAYAGG(JSON_OBJECT('name', name, 'url', url))
)
FROM (
  SELECT name, url
  FROM mysql.help_topic
  WHERE name = UPPER(name)
    AND name REGEXP '^[A-Z][A-Z0-9_]*$'
  ORDER BY name
) AS t;
