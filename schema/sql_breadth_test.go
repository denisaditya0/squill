package schema

import (
	"strings"
	"testing"
)

// TestParseSQLBreadth drives every parser branch with real statements so the
// safe subset is pinned by behavior, not by coverage numbers alone.
func TestParseSQLBreadth(t *testing.T) {
	good := []string{
		// SELECT shapes
		"SELECT DISTINCT id FROM t",
		"SELECT DISTINCT ON (x) id FROM t",
		"SELECT a, b AS bb FROM s.t AS tt WHERE a > 1 AND b < 2 OR c = 3",
		"SELECT a FROM t JOIN u ON t.id = u.id LEFT JOIN v ON v.id = u.id RIGHT JOIN w ON w.id = u.id FULL JOIN x ON x.id = u.id CROSS JOIN y",
		"SELECT * FROM t NATURAL JOIN u",
		"SELECT a FROM (SELECT id FROM t) AS sub",
		"SELECT a FROM t GROUP BY a HAVING COUNT(*) > 1",
		"SELECT a FROM t ORDER BY a DESC NULLS FIRST, b ASC NULLS LAST",
		"SELECT a FROM t LIMIT 5 OFFSET 10",
		"SELECT a FROM t FOR UPDATE OF t SKIP LOCKED",
		"SELECT a FROM t FOR SHARE NOWAIT",
		// expressions
		"SELECT a + 1, b - 2, c * 3, d / 4, e % 5 FROM t",
		"SELECT -a, +b FROM t",
		"SELECT a FROM t WHERE b LIKE 'x%' AND c ILIKE 'y%'",
		"SELECT a FROM t WHERE b IN (1, 2)",
		"SELECT a FROM t WHERE b NOT IN (1)",
		"SELECT a FROM t WHERE b BETWEEN 1 AND 5",
		"SELECT a FROM t WHERE b NOT BETWEEN 1 AND 5",
		"SELECT a FROM t WHERE b IS NULL AND c IS NOT NULL",
		"SELECT a FROM t WHERE NOT (a = 1)",
		"SELECT CAST(a AS numeric(10,2)) FROM t",
		"SELECT CASE WHEN a THEN 1 WHEN b THEN 2 ELSE 3 END FROM t",
		"SELECT a::text FROM t",
		"SELECT arr[1] FROM t",
		"SELECT t.a, u.b FROM t, u",
		"SELECT f(a, b, 1, 'x') FROM t",
		"SELECT COUNT(*) FILTER (WHERE a) FROM t",
		"SELECT (SELECT id FROM u) FROM t",
		// DML
		"INSERT INTO t (a, b) VALUES (1, 'x'), (2, 'y')",
		"INSERT INTO t SELECT * FROM u",
		"INSERT INTO t (a) VALUES (1) RETURNING a",
		"UPDATE t SET a = 1, b = 'x' WHERE id = 2",
		"DELETE FROM t WHERE id = 1",
		"VALUES (1, 2), (3, 4)",
		"WITH a AS (SELECT 1), b AS (SELECT 2) SELECT * FROM a, b",
		"WITH RECURSIVE r AS (SELECT 1 UNION ALL SELECT 2) SELECT * FROM r",
		"INSERT OR IGNORE INTO t (a) VALUES (1)",
		"INSERT OR REPLACE INTO t (a) VALUES (1)",
		"REPLACE INTO t (a) VALUES (1)",
		"INSERT INTO t (a) VALUES (1) ON DUPLICATE KEY UPDATE a = 2",
	}
	for _, q := range good {
		if _, err := ParseSQL([]byte(q)); err != nil {
			t.Errorf("parse %q: %v", q, err)
		}
	}

	bad := []string{
		"",                           // empty
		"GRANT ALL ON t",             // unsupported statement
		"SELECT * FROM",              // truncated
		"SELECT 1; DROP TABLE t",     // multiple statements rejected
		"CREATE TABLE t (a int)",     // DDL is the other parser's job
		"SELECT a FROM t WHERE",      // dangling predicate
		"WITH c AS (SELECT",          // truncated CTE
		"INSERT INTO t (a) OUTPUT 1", // unsupported tail
		"UPDATE t SET",               // truncated SET
		"SELECT * FROM t INNER",      // truncated join
		"INSERT INTO t (a) VALUES (1) ON CONFLICT (a) DO FROB", // bad action
	}
	for _, q := range bad {
		if _, err := ParseSQL([]byte(q)); err == nil {
			t.Errorf("expected failure for %q", q)
		}
	}
}

func TestParseSQLPositions(t *testing.T) {
	_, err := ParseSQL([]byte("SELECT a\nFROM t\nWHERE"))
	if err == nil || !strings.Contains(err.Error(), "3:") {
		t.Errorf("expected positioned error mentioning line 3, got %v", err)
	}
}
