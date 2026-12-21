-- Harvest Oracle built-in scalar data types as TSV rows.
--
-- Oracle's ALL_TYPES/DBA_TYPES dictionary is dominated by internal SYS object
-- and collection types (908 rows on 11g, 1612 on 23ai) and does not enumerate
-- SQL scalar types. Built-in scalar type names are harvested from the
-- DATA_TYPE values used by SYS/SYSTEM dictionary columns in DBA_TAB_COLUMNS,
-- normalised to base families (TIMESTAMP precision, INTERVAL precision), and
-- supplemented with the documented built-ins not observed in dictionary
-- columns (BFILE, TIMESTAMP WITH LOCAL TIME ZONE, BINARY_FLOAT,
-- INTERVAL YEAR TO MONTH).
--
-- Output format (tab-separated, one row per type; JSON_OBJECT is unavailable
-- on 11g so a TSV intermediate is used, like catalog/harvest/oracle.sql):
--   BANNER<TAB><oracle banner>
--   TYPE<TAB><normalised type name><TAB><origin: DBA_TAB_COLUMNS|documented>
--
-- Usage (example with the gvenzl/oracle-free container, or oracle-xe:11-slim):
--   docker exec -i squill-oracle sqlplus -S "/ as sysdba" < catalog/harvest/oracle_types.sql > oracle_types.tsv
--   (append "alter session set container = FREEPDB1;" first on 23ai Free)
-- Then convert rows to catalog/types/oracle12.json (from oracle-free:23-slim,
-- dialect "oracle12") and catalog/types/oracle11.json (from oracle-xe:11-slim,
-- dialect "oracle11"), adding the documented additions above if absent.
--
-- Committed snapshots (harvested 2026-12-21):
--   catalog/types/oracle12.json: Oracle AI Database 26ai Free 23.26.4.0.0 (26 types)
--   catalog/types/oracle11.json: Oracle Database 11g XE 11.2.0.2.0 (24 types)
set heading off feedback off pagesize 0 linesize 1000 trimspool on verify off echo off
select 'BANNER' || CHR(9) || banner from v$version where rownum = 1;
select 'TYPE' || CHR(9) || name || CHR(9) || origin from (
  select name, min(origin) as origin from (
    select distinct case
        when upper(data_type) like 'TIMESTAMP(%) WITH TIME ZONE' then 'TIMESTAMP WITH TIME ZONE'
        when upper(data_type) like 'TIMESTAMP(%) WITH LOCAL TIME ZONE' then 'TIMESTAMP WITH LOCAL TIME ZONE'
        when upper(data_type) like 'TIMESTAMP(%)' then 'TIMESTAMP'
        when upper(data_type) like 'INTERVAL DAY(%) TO SECOND(%)' then 'INTERVAL DAY TO SECOND'
        when upper(data_type) like 'INTERVAL YEAR(%) TO MONTH' then 'INTERVAL YEAR TO MONTH'
        else upper(data_type)
      end as name,
      'DBA_TAB_COLUMNS' as origin
    from dba_tab_columns
    where owner in ('SYS','SYSTEM')
      and regexp_like(upper(data_type), '^((VARCHAR2|NVARCHAR2|CHAR|NCHAR|NUMBER|FLOAT|BINARY_FLOAT|BINARY_DOUBLE|DATE|LONG RAW|LONG|RAW|ROWID|UROWID|BLOB|CLOB|NCLOB|BFILE|XMLTYPE|JSON|BOOLEAN)|TIMESTAMP(\(|$| )|INTERVAL (DAY|YEAR))')
    union
    select 'BFILE', 'documented' from dual
    union
    select 'TIMESTAMP WITH LOCAL TIME ZONE', 'documented' from dual
    union
    select 'BINARY_FLOAT', 'documented' from dual
    union
    select 'INTERVAL YEAR TO MONTH', 'documented' from dual
  )
  group by name
)
order by name;
exit;
