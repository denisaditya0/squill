package gen

import (
	"fmt"
	"strings"
)

// HarvestSQL returns a read-only query whose result is a squill-harvest/1
// stream (see ParseHarvest): one tab-separated row per column, plus a format
// header and a dialect header. The query is printed, never executed by squill,
// so no driver or DSN is involved.
//
// Schema names are developer-supplied identifiers. They are escaped as SQL
// string literals with the same per-dialect rules as the core renderer
// (backslash and non-ASCII rules included) and never appear in the comment
// header, so a newline or quote cannot break out of this SQL.
func HarvestSQL(dialect string, schemas []string) (string, error) {
	switch dialect {
	case "postgresql":
		return pgHarvestSQL(schemas)
	case "mysql":
		return mysqlHarvestSQL(schemas)
	case "sqlite":
		return sqliteHarvestSQL(schemas)
	case "oracle12", "oracle11":
		return oracleHarvestSQL(dialect, schemas)
	default:
		return "", fmt.Errorf("unknown dialect %q", dialect)
	}
}

// sqlLiteral escapes an identifier-like value as an SQL string literal.
// MySQL and PostgreSQL both support backslash escapes in some configurations,
// so a backslash is rejected there (matching the core renderer); MySQL also
// rejects non-ASCII because the connection charset is unknowable at render time.
// Control characters and NUL are always rejected.
func sqlLiteral(dialect, s string) (string, error) {
	if s == "" {
		return "", fmt.Errorf("empty schema name")
	}
	for _, r := range s {
		switch {
		case r == 0:
			return "", fmt.Errorf("schema name contains NUL")
		case r < 0x20 || r == 0x7f:
			return "", fmt.Errorf("schema name %q contains a control character", s)
		}
	}
	switch dialect {
	case "postgresql", "mysql":
		if strings.ContainsRune(s, '\\') {
			return "", fmt.Errorf("schema name %q contains a backslash, which is an escape character for %s", s, dialect)
		}
	}
	if dialect == "mysql" {
		for _, r := range s {
			if r > 0x7f {
				return "", fmt.Errorf("schema name %q is not ASCII; MySQL literals must be ASCII", s)
			}
		}
	}
	return "'" + strings.ReplaceAll(s, "'", "''") + "'", nil
}

// schemaFilter builds an "IN (...)" filter or reports whether "*" was passed.
func schemaFilter(dialect string, schemas []string) (all bool, lits []string, err error) {
	for _, s := range schemas {
		if s == "*" {
			all = true
			continue
		}
		lit, err := sqlLiteral(dialect, s)
		if err != nil {
			return false, nil, err
		}
		lits = append(lits, lit)
	}
	return all, lits, nil
}

func pgHarvestSQL(schemas []string) (string, error) {
	if len(schemas) == 0 {
		schemas = []string{"public"}
	}
	all, lits, err := schemaFilter("postgresql", schemas)
	if err != nil {
		return "", err
	}
	var filter string
	switch {
	case all && len(lits) > 0:
		filter = "AND n.nspname NOT IN ('pg_catalog', 'information_schema')\n    AND n.nspname NOT LIKE 'pg\\_%'\n    AND n.nspname NOT IN (" + strings.Join(lits, ", ") + ")"
	case all:
		filter = "AND n.nspname NOT IN ('pg_catalog', 'information_schema')\n    AND n.nspname NOT LIKE 'pg\\_%'"
	default:
		filter = "AND n.nspname IN (" + strings.Join(lits, ", ") + ")"
	}

	return fmt.Sprintf(`-- squill-gen harvest (dialect=postgresql)
-- Run with: psql "$DATABASE_URL" -At -f this-file.sql > schema.tsv
-- then:     squill-gen -json schema.tsv -dialect postgresql -pkg ...
SELECT '#%s'
UNION ALL SELECT concat('#dialect', chr(9), 'postgresql')
UNION ALL
SELECT concat_ws(chr(9), x.ns, x.tbl, x.col, x.type, x.nullable, x.pk, x.pos)
FROM (
    SELECT n.nspname                                AS ns,
           c.relname                                AS tbl,
           a.attname                                AS col,
           format_type(a.atttypid, a.atttypmod)     AS type,
           CASE WHEN a.attnotnull THEN '0' ELSE '1' END AS nullable,
           CASE WHEN EXISTS (
               SELECT 1 FROM pg_index i
               WHERE i.indrelid = c.oid
                 AND i.indisprimary
                 AND a.attnum = ANY (i.indkey)
           ) THEN '1' ELSE '0' END                  AS pk,
           a.attnum::text                           AS pos
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    JOIN pg_attribute a ON a.attrelid = c.oid
                       AND a.attnum > 0
                       AND NOT a.attisdropped
    WHERE c.relkind IN ('r', 'p')
      %s
    ORDER BY n.nspname, c.relname, a.attnum
) x;`, HarvestFormat, filter), nil
}

func mysqlHarvestSQL(schemas []string) (string, error) {
	all, lits, err := schemaFilter("mysql", schemas)
	if err != nil {
		return "", err
	}
	var where string
	switch {
	case all && len(lits) > 0:
		where = "NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')\n      AND c.table_schema NOT IN (" + strings.Join(lits, ", ") + ")"
	case all:
		where = "NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')"
	case len(lits) > 0:
		where = "IN (" + strings.Join(lits, ", ") + ")"
	default:
		where = "= DATABASE()"
	}
	return fmt.Sprintf(`-- squill-gen harvest (dialect=mysql)
-- Run with: mysql -N -B -r < this-file.sql > schema.tsv
-- then:     squill-gen -json schema.tsv -dialect mysql -pkg ...
SELECT '#%s'
UNION ALL SELECT concat('#dialect', char(9), 'mysql')
UNION ALL
SELECT concat_ws(char(9), x.ns, x.tbl, x.col, x.type, x.nullable, x.pk, x.pos)
FROM (
    SELECT c.table_schema                    AS ns,
           c.table_name                      AS tbl,
           c.column_name                     AS col,
           c.column_type                     AS type,
           CASE WHEN c.is_nullable = 'YES' THEN '1' ELSE '0' END AS nullable,
           CASE WHEN EXISTS (
               SELECT 1 FROM information_schema.key_column_usage k
               WHERE k.table_schema = c.table_schema
                 AND k.table_name   = c.table_name
                 AND k.column_name  = c.column_name
                 AND k.constraint_name = 'PRIMARY'
           ) THEN '1' ELSE '0' END           AS pk,
           c.ordinal_position                 AS pos
    FROM information_schema.columns c
    WHERE c.table_schema %s
    ORDER BY c.table_schema, c.table_name, c.ordinal_position
) x;`, HarvestFormat, where), nil
}

func sqliteHarvestSQL(schemas []string) (string, error) {
	for _, s := range schemas {
		if s != "*" && !strings.EqualFold(s, "main") {
			return "", fmt.Errorf("sqlite has only the \"main\" namespace (got %q)", s)
		}
	}
	return fmt.Sprintf(`-- squill-gen harvest (dialect=sqlite)
-- Run with: sqlite3 app.db < this-file.sql > schema.tsv
-- then:     squill-gen -json schema.tsv -dialect sqlite -pkg ...
SELECT '#%s'
UNION ALL SELECT '#dialect' || char(9) || 'sqlite'
UNION ALL
SELECT line FROM (
    SELECT 'main' || char(9) || m.name || char(9) || p.name || char(9) ||
           CASE WHEN p.type = '' THEN 'any' ELSE p.type END || char(9) ||
           CASE WHEN p."notnull" = 0 AND p.pk = 0 THEN '1' ELSE '0' END || char(9) ||
           CASE WHEN p.pk > 0 THEN '1' ELSE '0' END || char(9) ||
           (p.cid + 1) AS line
    FROM sqlite_master m
    JOIN pragma_table_info(m.name) p
    WHERE m.type = 'table'
      AND m.name NOT LIKE 'sqlite\_%%' ESCAPE '\'
    ORDER BY m.name, p.cid
) x;`, HarvestFormat), nil
}

func oracleHarvestSQL(dialect string, schemas []string) (string, error) {
	all, lits, err := schemaFilter(dialect, schemas)
	if err != nil {
		return "", err
	}
	// Unquoted Oracle identifiers fold to upper case.
	for i, lit := range lits {
		lits[i] = strings.ToUpper(lit)
	}
	var where string
	switch {
	case all && len(lits) > 0:
		where = "t.owner NOT IN ('SYS', 'SYSTEM', 'XDB', 'MDSYS', 'CTXSYS', 'ORDSYS', 'OUTLN')\n      AND t.owner NOT IN (" + strings.Join(lits, ", ") + ")"
	case all:
		where = "t.owner NOT IN ('SYS', 'SYSTEM', 'XDB', 'MDSYS', 'CTXSYS', 'ORDSYS', 'OUTLN')"
	case len(lits) > 0:
		where = "t.owner IN (" + strings.Join(lits, ", ") + ")"
	default:
		where = "t.owner = SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA')"
	}
	return fmt.Sprintf(`-- squill-gen harvest (dialect=%[1]s)
-- Run with: sqlplus -S user/pw@service @this-file.sql  (prepend SET PAGESIZE 0 FEEDBACK OFF HEADING OFF LINESIZE 32767)
-- then:     squill-gen -json schema.tsv -dialect %[1]s -pkg ...
SELECT '#%[2]s' FROM dual
UNION ALL SELECT '#dialect' || chr(9) || '%[1]s' FROM dual
UNION ALL
SELECT x.ns || chr(9) || x.tbl || chr(9) || x.col || chr(9) || x.type ||
       chr(9) || x.nullable || chr(9) || x.pk || chr(9) || x.pos
FROM (
    SELECT t.owner                     AS ns,
           t.table_name                AS tbl,
           c.column_name               AS col,
           CASE
               WHEN c.data_type = 'NUMBER' AND c.data_precision IS NOT NULL
                   THEN 'NUMBER(' || c.data_precision || ',' || NVL(c.data_scale, 0) || ')'
               WHEN c.data_type IN ('VARCHAR2', 'NVARCHAR2', 'CHAR', 'NCHAR', 'RAW')
                   THEN c.data_type || '(' || c.data_length || ')'
               ELSE c.data_type
           END                         AS type,
           CASE WHEN c.nullable = 'Y' THEN '1' ELSE '0' END AS nullable,
           CASE WHEN k.column_name IS NULL THEN '0' ELSE '1' END AS pk,
           c.column_id                 AS pos
    FROM all_tables t
    JOIN all_tab_columns c
      ON c.owner = t.owner
     AND c.table_name = t.table_name
    LEFT JOIN (
        SELECT k.owner, k.table_name, kc.column_name
        FROM all_constraints k
        JOIN all_cons_columns kc
          ON kc.owner = k.owner
         AND kc.constraint_name = k.constraint_name
         AND kc.table_name = k.table_name
        WHERE k.constraint_type = 'P'
    ) k
      ON k.owner = c.owner
     AND k.table_name = c.table_name
     AND k.column_name = c.column_name
    WHERE %[3]s
      AND c.column_id IS NOT NULL
      AND t.nested = 'NO'
    ORDER BY t.owner, t.table_name, c.column_id
) x;`, dialect, HarvestFormat, where), nil
}
