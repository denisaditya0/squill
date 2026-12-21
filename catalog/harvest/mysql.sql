-- Harvest MySQL built-in functions via the server help tables.
--
-- MySQL does not expose built-in functions in information_schema, so this uses
-- the curated help topics under the "Functions" category tree (including its
-- child categories: numeric/string/date/aggregate/window/spatial/... functions).
-- Help tables must be populated (they are in the official mysql:8.4 image;
-- otherwise load fill_help_tables.sql).
--
-- Usage (from repo root):
--   mysql -N -B -e "source catalog/harvest/mysql.sql" > catalog/functions/mysql.json
--
-- For a definitive list compare with the official "Functions and Operators"
-- reference index for your server version.
WITH RECURSIVE fn_cats (id) AS (
  SELECT help_category_id FROM mysql.help_category WHERE name = 'Functions'
  UNION ALL
  SELECT c.help_category_id FROM mysql.help_category c JOIN fn_cats f ON c.parent_category_id = f.id
)
SELECT JSON_OBJECT(
  'dialect', 'mysql',
  'source', 'mysql.help_topic (Functions category tree)',
  'harvested_at', DATE_FORMAT(CURDATE(), '%Y-%m-%d'),
  'server_version', VERSION(),
  'functions', COALESCE((
    SELECT JSON_ARRAYAGG(JSON_OBJECT('name', name, 'url', url))
    FROM (
      SELECT name, url
      FROM mysql.help_topic
      WHERE help_category_id IN (SELECT id FROM fn_cats)
      ORDER BY name
    ) AS t
  ), JSON_ARRAY())
);
