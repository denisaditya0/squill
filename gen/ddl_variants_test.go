package gen

import (
	"strings"
	"testing"
)

// tables flattens every namespace so a fixture can assert counts without caring
// how the parser grouped them.
func tables(s Schema) []Table {
	var out []Table
	for _, ns := range s.Names {
		out = append(out, ns.Tables...)
	}
	return out
}

// TestParseDDLVariants walks DDL forms that real dumps contain but the golden
// fixtures do not: referential actions, MySQL table options, Oracle USING INDEX,
// SQLite table options. MySQL and Oracle require a namespace prefix, which the
// fixtures below use.
func TestParseDDLVariants(t *testing.T) {
	cases := []struct {
		name    string
		dialect string
		ddl     string
		want    int
	}{
		{
			name:    "pg referential actions",
			dialect: "postgresql",
			ddl: `CREATE TABLE child (
				id bigint PRIMARY KEY,
				parent_id bigint REFERENCES parent(id) ON DELETE CASCADE ON UPDATE SET NULL,
				other bigint REFERENCES parent(id) ON DELETE SET DEFAULT,
				third bigint REFERENCES parent(id) ON DELETE NO ACTION
			);`,
			want: 1,
		},
		{
			name:    "mysql table options",
			dialect: "mysql",
			ddl: "CREATE TABLE app.t (\n" +
				"  id bigint NOT NULL AUTO_INCREMENT,\n" +
				"  name varchar(64) NOT NULL,\n" +
				"  PRIMARY KEY (id)\n" +
				") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin AUTO_INCREMENT=42 ROW_FORMAT=DYNAMIC COMMENT='x';",
			want: 1,
		},
		{
			name:    "oracle using index and enable",
			dialect: "oracle12",
			ddl: `CREATE TABLE app.t (
				id NUMBER(10) CONSTRAINT pk_t PRIMARY KEY USING INDEX (CREATE INDEX app.ix_t ON app.t(id)) ENABLE,
				name VARCHAR2(50) NOT NULL
			);`,
			want: 1,
		},
		{
			name:    "oracle table options",
			dialect: "oracle12",
			ddl:     `CREATE TABLE app.t (id NUMBER(10)) TABLESPACE users PCTFREE 10 INITRANS 2;`,
			want:    1,
		},
		{
			name:    "sqlite without rowid",
			dialect: "sqlite",
			ddl:     `CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT NOT NULL) WITHOUT ROWID;`,
			want:    1,
		},
		{
			name:    "sqlite strict",
			dialect: "sqlite",
			ddl:     `CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT NOT NULL) STRICT;`,
			want:    1,
		},
		{
			name:    "create schema and comment noise",
			dialect: "postgresql",
			ddl: "CREATE SCHEMA IF NOT EXISTS app;\n" +
				"-- a dump comment\n" +
				"CREATE TABLE app.t (id bigint);\n" +
				"COMMENT ON TABLE app.t IS 'x';",
			want: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ParseDDL([]byte(tc.ddl), tc.dialect)
			if err != nil {
				t.Fatalf("ParseDDL: %v", err)
			}
			if got := len(tables(s)); got != tc.want {
				t.Fatalf("tables = %d, want %d", got, tc.want)
			}
		})
	}
}

// TestParseDDLRejectsUnsupported keeps the fail-closed contract honest: a form
// the parser does not model is an error naming the reason, never a silent drop.
func TestParseDDLRejectsUnsupported(t *testing.T) {
	cases := []struct {
		name    string
		dialect string
		ddl     string
		want    string
	}{
		{"mysql unknown option", "mysql", "CREATE TABLE app.t (id int) ENGINE=InnoDB WAT=1;", "wat"},
		{"pg unknown ref action", "postgresql", "CREATE TABLE t (id bigint REFERENCES p(id) ON DELETE EXPLODE);", "explode"},
		{"oracle unknown using", "oracle12", "CREATE TABLE app.t (id NUMBER(10) PRIMARY KEY USING NOPE);", "using"},
		{"generated column", "postgresql", "CREATE TABLE t (a int, b int GENERATED ALWAYS AS (a * 2) STORED);", "generated columns"},
		{"mysql needs namespace", "mysql", "CREATE TABLE t (id int);", "namespace prefix"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseDDL([]byte(tc.ddl), tc.dialect)
			if err == nil {
				t.Fatalf("ParseDDL accepted %q", tc.ddl)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.want)) {
				t.Fatalf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}
