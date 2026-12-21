-- Harvest MySQL data types as one JSON document.
--
-- MySQL does not expose a complete built-in type list in information_schema,
-- so this combines:
--   1. help topics under the "Data Types" category (normalised, dropping
--      non-type topics such as AUTO_INCREMENT),
--   2. distinct DATA_TYPE values used by system schemas in
--      information_schema.COLUMNS (adds JSON, ENUM, SET, spatial if present),
--   3. the documented MySQL spatial type names.
-- Help tables must be populated (they are in the official mysql:8.4 image;
-- otherwise load fill_help_tables.sql). Cross-check the MySQL "Data Types"
-- reference for your server version.
--
-- Usage (from repo root):
--   mysql -N -B -e "source catalog/harvest/mysql_types.sql" > catalog/types/mysql.json
WITH RECURSIVE dt (id) AS (
  SELECT help_category_id FROM mysql.help_category WHERE name = 'Data Types'
  UNION ALL
  SELECT c.help_category_id FROM mysql.help_category c JOIN dt ON c.parent_category_id = dt.id
),
help_names AS (
  SELECT DISTINCT
    CASE WHEN name LIKE '% DATA TYPE'
      THEN LEFT(name, CHAR_LENGTH(name) - 10)
      ELSE UPPER(TRIM(name))
    END AS name,
    'mysql.help_topic (Data Types)' AS origin
  FROM mysql.help_topic
  WHERE help_category_id IN (SELECT id FROM dt)
    AND name NOT IN ('AUTO_INCREMENT', 'SET DATA TYPE', 'CHAR BYTE')
),
isa_names AS (
  SELECT DISTINCT UPPER(DATA_TYPE) AS name, 'information_schema.COLUMNS' AS origin
  FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA IN ('mysql', 'sys', 'information_schema', 'performance_schema')
),
spatial_names AS (
  SELECT 'GEOMETRY' AS name, 'documented spatial' AS origin
  UNION ALL SELECT 'POINT', 'documented spatial'
  UNION ALL SELECT 'LINESTRING', 'documented spatial'
  UNION ALL SELECT 'POLYGON', 'documented spatial'
  UNION ALL SELECT 'MULTIPOINT', 'documented spatial'
  UNION ALL SELECT 'MULTILINESTRING', 'documented spatial'
  UNION ALL SELECT 'MULTIPOLYGON', 'documented spatial'
  UNION ALL SELECT 'GEOMETRYCOLLECTION', 'documented spatial'
),
all_names AS (
  SELECT name, MIN(origin) AS origin
  FROM (
    SELECT name, origin FROM help_names
    UNION ALL SELECT name, origin FROM isa_names
    UNION ALL SELECT name, origin FROM spatial_names
  ) AS merged
  GROUP BY name
)
SELECT JSON_OBJECT(
  'dialect', 'mysql',
  'source', 'mysql.help_topic (Data Types) + information_schema.COLUMNS + documented spatial types',
  'harvested_at', DATE_FORMAT(CURDATE(), '%Y-%m-%d'),
  'server_version', VERSION(),
  'types', COALESCE((
    SELECT JSON_ARRAYAGG(JSON_OBJECT('name', name, 'origin', origin))
    FROM (SELECT name, origin FROM all_names ORDER BY name) AS t
  ), JSON_ARRAY())
);
