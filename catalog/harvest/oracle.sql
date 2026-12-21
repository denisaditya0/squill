-- Harvest built-in Oracle SQL function metadata from V$SQLFN_METADATA.
--
-- SQL*Plus truncates/wraps a single huge JSON CLOB at LINESIZE, so this script
-- emits one tab-separated line per row instead:
--   BANNER<TAB><oracle banner>
--   FN<TAB>name<TAB>minargs<TAB>maxargs<TAB>datatype<TAB>analytic<TAB>aggregate
--
-- Usage (example with the gvenzl/oracle-free container):
--   docker exec -i squill-oracle sqlplus -S "/ as sysdba" < catalog/harvest/oracle.sql > oracle_dump.tsv
--
-- Then convert the TSV rows into catalog/functions/oracle12.json:
--   {"dialect":"oracle12","source":"V$SQLFN_METADATA","harvested_at":"YYYY-MM-DD",
--    "server_version":"<banner>","functions":[
--      {"name":"ABS","min_args":1,"max_args":1,"datatype":"NUMERIC",
--       "analytic":"NO","aggregate":"NO"}, ...]}
--
-- Committed snapshots (same query works on 11g and 12c+):
--   catalog/functions/oracle12.json: Oracle AI Database 26ai Free 23.26.4.0.0 (1462 rows)
--   catalog/functions/oracle11.json: Oracle Database 11g XE 11.2.0.2.0 (921 rows)
set heading off feedback off pagesize 0 linesize 1000 trimspool on verify off echo off
select 'BANNER' || CHR(9) || banner from v$version where rownum = 1;
select 'FN' || CHR(9) || name || CHR(9) || minargs || CHR(9) || maxargs || CHR(9) || datatype || CHR(9) || analytic || CHR(9) || aggregate from v$sqlfn_metadata order by name, minargs, maxargs;
exit;
