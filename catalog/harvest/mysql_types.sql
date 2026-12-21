-- Harvest MySQL data-type help topics as one JSON document.
--
-- MySQL does not expose built-in type names in information_schema, so this

-- uses the "Data Types" category in the server help tables (populated in the
-- official mysql:8.4 image; otherwise load fill_help_tables.sql). The help
-- category also contains a few related entries such as AUTO_INCREMENT and
-- "SET DATA TYPE"; cross-check the MySQL "Data Types" reference for your
-- server version.
--
-- Usage (from repo root):
--   mysql -N -B -e "source catalog/harvest/mysql_types.sql" > catalog/types/mysql.json
SELECT JSON_OBJECT(
  'dialect', 'mysql',
  'source', 'mysql.help_topic (Data Types category)',
  'harvested_at', DATE_FORMAT(CURDATE(), '%Y-%m-%d'),
  'server_version', VERSION(),
  'types', COALESCE((
    SELECT JSON_ARRAYAGG(JSON_OBJECT('name', name, 'url', url))
    FROM (
      SELECT name, url
      FROM mysql.help_topic
      WHERE help_category_id = (
        SELECT help_category_id FROM mysql.help_category WHERE name = 'Data Types'
      )
      ORDER BY name
    ) AS t
  ), JSON_ARRAY())
);
