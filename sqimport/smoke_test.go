package sqimport

import (
	"testing"

	"github.com/denisaditya0/squill/schema"
)

// more covers the remaining Import paths: joins, IN/BETWEEN/IS NULL/NOT,
// LIMIT/OFFSET, DISTINCT, locking, RETURNING, ON CONFLICT, upserts, CTEs and
// every expression helper, so the package earns its coverage floor with real
// round-trip smoke tests rather than number bumps.
func TestImportPaths(t *testing.T) {
	cases := []string{
		// joins + USING
		"SELECT u.id, o.total FROM users u JOIN orders o ON u.id = o.user_id",
		"SELECT * FROM users LEFT JOIN orders ON users.id = orders.user_id",
		"SELECT * FROM users RIGHT JOIN orders ON users.id = orders.user_id",
		"SELECT * FROM users CROSS JOIN orders",
		"SELECT * FROM users JOIN orders USING (id)",
		// IN lists, NOT IN, BETWEEN, IS NULL, NOT
		"SELECT id FROM users WHERE id IN (1, 2, 3)",
		"SELECT id FROM users WHERE id NOT IN (1, 2)",
		"SELECT id FROM users WHERE created_at BETWEEN '2020-01-01' AND '2021-01-01'",
		"SELECT id FROM users WHERE name IS NULL",
		"SELECT id FROM users WHERE name IS NOT NULL",
		"SELECT id FROM users WHERE NOT active = true",
		// comparison operators on the typed path
		"SELECT id FROM users WHERE id <> 5",
		"SELECT id FROM users WHERE id > 5",
		"SELECT id FROM users WHERE id >= 5",
		"SELECT id FROM users WHERE id < 5",
		"SELECT id FROM users WHERE id <= 5",
		// DISTINCT / ORDER / LIMIT / OFFSET / locking
		"SELECT DISTINCT id FROM users",
		"SELECT id FROM users ORDER BY id DESC",
		"SELECT id FROM users ORDER BY id ASC NULLS LAST",
		"SELECT id FROM users LIMIT 10",
		"SELECT id FROM users LIMIT 10 OFFSET 5",
		"SELECT id FROM users FOR UPDATE",
		// aggregates + CASE + cast + extract
		"SELECT SUM(amount), MIN(amount), MAX(amount), AVG(amount) FROM orders",
		"SELECT COUNT(DISTINCT user_id) FROM orders",
		"SELECT CASE WHEN active THEN 1 ELSE 0 END FROM users",
		"SELECT CAST(id AS text) FROM users",
		"SELECT EXTRACT(year FROM created_at) FROM users",
		// DML: RETURNING, upserts, ignore
		"INSERT INTO users (id) VALUES (1) RETURNING id",
		"INSERT INTO users (id, name) VALUES (1, 'a') ON CONFLICT (id) DO NOTHING",
		"INSERT INTO users (id, name) VALUES (1, 'a') ON CONFLICT (id) DO UPDATE SET name = 'b'",
		"UPDATE users SET name = 'b' RETURNING id",
		"DELETE FROM users WHERE id = 1 RETURNING id",
		// CTE + subquery expressions
		"SELECT id FROM users WHERE id IN (SELECT user_id FROM orders)",
		"WITH c AS (SELECT id FROM users) SELECT * FROM c",
	}
	for _, c := range cases {
		stmt, err := schema.ParseSQL([]byte(c))
		if err != nil {
			t.Errorf("parse %q: %v", c, err)
			continue
		}
		q, err := Import(PostgreSQL, stmt)
		if err != nil {
			t.Errorf("import %q: %v", c, err)
			continue
		}
		sql, _, err := q.ToSQL()
		if err != nil {
			t.Errorf("tosql %q: %v", c, err)
			continue
		}
		if sql == "" {
			t.Errorf("empty SQL for %q", c)
		}
	}
}

func TestImportDialects(t *testing.T) {
	stmt, err := schema.ParseSQL([]byte("SELECT id FROM users WHERE id = 1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []SQLDialect{PostgreSQL, MySQL, SQLite, Oracle12, Oracle11} {
		q, err := Import(d, stmt)
		if err != nil {
			t.Fatalf("dialect %d: %v", d, err)
		}
		if _, _, err := q.ToSQL(); err != nil {
			t.Errorf("dialect %d tosql: %v", d, err)
		}
	}
	// INSERT IGNORE is MySQL-only: parse + import there.
	mi, err := schema.ParseSQL([]byte("INSERT IGNORE INTO users (id, name) VALUES (1, 'a')"))
	if err != nil {
		t.Fatal(err)
	}
	mq, err := Import(MySQL, mi)
	if err != nil {
		t.Fatal(err)
	}
	if sql, _, err := mq.ToSQL(); err != nil || sql == "" {
		t.Errorf("mysql insert ignore: %v (%q)", err, sql)
	}
}

func TestImportErrors(t *testing.T) {
	if _, err := Import(PostgreSQL, &schema.ValuesStmt{}); err == nil {
		t.Error("standalone VALUES should error")
	}
}

func TestEmitAndExprHelpers(t *testing.T) {
	out, err := Emit(PostgreSQL, []byte("SELECT id FROM users WHERE id = 1"))
	if err != nil {
		t.Fatalf("emit: %v", err)
	}
	if out == "" || !contains(out, "package") {
		t.Errorf("emit produced unexpected output: %q", out)
	}
	if RenderBuilder(struct{ A int }{1}) == "" {
		t.Error("RenderBuilder empty")
	}

	// Expression helpers not exercised above: NOT IN, BETWEEN ... NOT, IS TRUE,
	// unary minus, number literal detection, NOT IN via subquery.
	cases := []string{
		"SELECT id FROM users WHERE id NOT IN (SELECT user_id FROM orders)",
		"SELECT id FROM users WHERE created_at NOT BETWEEN '2020-01-01' AND '2021-01-01'",
		"SELECT id FROM users WHERE active IS TRUE",
		"SELECT id FROM users WHERE balance = -5",
	}
	for _, c := range cases {
		stmt, err := schema.ParseSQL([]byte(c))
		if err != nil {
			t.Errorf("parse %q: %v", c, err)
			continue
		}
		q, err := Import(PostgreSQL, stmt)
		if err != nil {
			t.Errorf("import %q: %v", c, err)
			continue
		}
		if _, _, err := q.ToSQL(); err != nil {
			t.Errorf("tosql %q: %v", c, err)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
