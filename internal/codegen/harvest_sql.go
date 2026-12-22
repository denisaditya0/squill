package codegen

import (
	"fmt"
	"strings"
)

// HarvestSQL returns a read-only query whose result is a squill-harvest/1
// stream (see ParseHarvest): one tab-separated row per column, plus a format
// header and a dialect header. The query is printed, never executed by squill,
// so no driver or DSN is involved.
//
// PostgreSQL is implemented in 0.3.3; the other dialects follow in 0.3.5.
func HarvestSQL(dialect string, schemas []string) (string, error) {
	switch dialect {
	case "postgresql":
		return pgHarvestSQL(schemas)
	case "mysql", "sqlite", "oracle12", "oracle11":
		return "", fmt.Errorf("harvest for dialect %q is not implemented (planned for 0.3.5)", dialect)
	default:
		return "", fmt.Errorf("unknown dialect %q", dialect)
	}
}

func pgHarvestSQL(schemas []string) (string, error) {
	if len(schemas) == 0 {
		schemas = []string{"public"}
	}
	var (
		all  bool
		lits []string
	)
	for _, s := range schemas {
		if s == "*" {
			all = true
			continue
		}
		if s == "" {
			return "", fmt.Errorf("empty schema name")
		}
		if strings.ContainsRune(s, 0) {
			return "", fmt.Errorf("schema name %q contains NUL", s)
		}
		lits = append(lits, "'"+strings.ReplaceAll(s, "'", "''")+"'")
	}
	var filter, desc string
	switch {
	case all && len(lits) > 0:
		filter = "AND n.nspname NOT IN ('pg_catalog', 'information_schema')\n    AND n.nspname NOT LIKE 'pg\\_%'\n    AND n.nspname NOT IN (" + strings.Join(lits, ", ") + ")"
		desc = "all user schemas except " + strings.Join(schemasWithoutStar(schemas), ", ")
	case all:
		filter = "AND n.nspname NOT IN ('pg_catalog', 'information_schema')\n    AND n.nspname NOT LIKE 'pg\\_%'"
		desc = "all user schemas"
	default:
		filter = "AND n.nspname IN (" + strings.Join(lits, ", ") + ")"
		desc = "schemas " + strings.Join(schemas, ", ")
	}

	return fmt.Sprintf(`-- squill-gen harvest (dialect=postgresql, %s)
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
) x;`, desc, HarvestFormat, filter), nil
}

func schemasWithoutStar(schemas []string) []string {
	out := make([]string, 0, len(schemas))
	for _, s := range schemas {
		if s != "*" {
			out = append(out, s)
		}
	}
	return out
}
