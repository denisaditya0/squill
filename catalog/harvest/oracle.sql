-- Harvest built-in Oracle SQL function metadata as one JSON document.
--
-- Usage (from repo root, SQL*Plus or SQLcl):
--   sqlplus -s user/pass@db @catalog/harvest/oracle.sql > catalog/functions/oracle12.json
--
-- Notes:
--   * V$SQLFN_METADATA lists built-in SQL functions with min/max arg counts.
--   * JSON_ARRAYAGG over ~1000 rows can exceed VARCHAR2 limits on old versions;
--     JSON_OBJECT ... RETURNING CLOB is supported on 12.2+. On 12.1 / 11g export
--     from a newer client or dump rows and convert.
--   * The script labels the snapshot dialect as "oracle12". For an 11g server,
--     change 'dialect' to 'oracle11' in the output file (same function set for
--     builder purposes).
SET LONG 10000000
SET LINESIZE 32767
SET PAGESIZE 0
SET FEEDBACK OFF
SET HEADING OFF
SELECT JSON_OBJECT(
  'dialect' VALUE 'oracle12',
  'source' VALUE 'V$SQLFN_METADATA',
  'harvested_at' VALUE TO_CHAR(SYSDATE, 'YYYY-MM-DD'),
  'server_version' VALUE (SELECT banner FROM v$version WHERE ROWNUM = 1),
  'functions' VALUE JSON_ARRAYAGG(
      JSON_OBJECT('name' VALUE name, 'min_args' VALUE minargs, 'max_args' VALUE maxargs)
      RETURNING CLOB
  )
  RETURNING CLOB
)
FROM v$sqlfn_metadata;
EXIT;
