package schema_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/denisaditya0/squill/schema"
)

// ddlTable builds a minimal valid table for MergeSchemas tests.
func ddlTable(name string) schema.Table {
	return schema.Table{Name: name, Columns: []schema.Column{{Name: "id", SQLType: "bigint", Nullable: false}}}
}

func TestMergeSchemas(t *testing.T) {
	pg := func(name string, tables ...schema.Table) schema.Schema {
		return schema.Schema{Dialect: "postgresql", Names: []schema.Namespace{{Name: name, Tables: tables}}}
	}
	users := pg("public", ddlTable("users"))

	// Same namespace: tables are appended in order; new namespaces are added.
	add := pg("public", ddlTable("orgs"))
	add.Names = append(add.Names, schema.Namespace{Name: "sales", Tables: []schema.Table{ddlTable("orders")}})
	merged, err := schema.MergeSchemas(users, add)
	if err != nil {
		t.Fatalf("MergeSchemas: %v", err)
	}
	if merged.Dialect != "postgresql" {
		t.Fatalf("dialect = %q", merged.Dialect)
	}
	if len(merged.Names) != 2 {
		t.Fatalf("namespaces = %+v", merged.Names)
	}
	if got := tableNames(merged.Names[0].Tables); !reflect.DeepEqual(got, []string{"users", "orgs"}) {
		t.Errorf("public tables = %v", got)
	}
	if got := tableNames(merged.Names[1].Tables); !reflect.DeepEqual(got, []string{"orders"}) {
		t.Errorf("sales tables = %v", got)
	}

	// Base without a dialect inherits the added schema's dialect.
	empty := schema.Schema{}
	merged, err = schema.MergeSchemas(empty, users)
	if err != nil {
		t.Fatalf("MergeSchemas empty base: %v", err)
	}
	if merged.Dialect != "postgresql" || len(merged.Names) != 1 {
		t.Fatalf("merged = %+v", merged)
	}

	// Adding an empty schema is a no-op.
	merged, err = schema.MergeSchemas(users, schema.Schema{})
	if err != nil {
		t.Fatalf("MergeSchemas empty add: %v", err)
	}
	if got := tableNames(merged.Names[0].Tables); !reflect.DeepEqual(got, []string{"users"}) {
		t.Errorf("tables = %v", got)
	}

	// Dialect mismatch fails closed.
	if _, err := schema.MergeSchemas(users, schema.Schema{Dialect: "mysql", Names: []schema.Namespace{{Name: "app", Tables: []schema.Table{ddlTable("t")}}}}); err == nil {
		t.Error("expected dialect mismatch error")
	}

	// Duplicate tables fail closed.
	if _, err := schema.MergeSchemas(users, pg("public", ddlTable("users"))); err == nil || !strings.Contains(err.Error(), "duplicate table") {
		t.Errorf("duplicate table error = %v", err)
	}
}

func tableNames(ts []schema.Table) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.Name
	}
	return out
}

func TestParseDDLPostgreSQLAdvanced(t *testing.T) {
	ddl := `
CREATE SCHEMA IF NOT EXISTS sales;

CREATE TABLE public.orgs (id bigint PRIMARY KEY, name text NOT NULL);

CREATE TABLE public.users (
	id bigint GENERATED ALWAYS AS IDENTITY,
	email text NOT NULL COLLATE "C" UNIQUE DEFERRABLE INITIALLY DEFERRED,
	nick text DEFAULT NULL,
	joined timestamptz DEFAULT (now() - interval '7 days'),
	org_id bigint REFERENCES public.orgs(id) ON DELETE SET NULL ON UPDATE RESTRICT MATCH FULL,
	score numeric CHECK (score >= 0),
	CONSTRAINT pk_users PRIMARY KEY (id),
	UNIQUE (email, nick),
	CHECK (joined > '2000-01-01')
);

CREATE TABLE public.members (
	first text NOT NULL,
	last text NOT NULL,
	PRIMARY KEY (first, last)
);

CREATE UNIQUE INDEX idx_users_nick ON public.users (nick);
CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE SEQUENCE seq_org START WITH 1;
COMMENT ON TABLE public.users IS 'core users';
GRANT SELECT ON public.users TO reader;
REVOKE ALL ON public.users FROM guest;
SET search_path = public, sales;

ALTER TABLE public.users ADD COLUMN note text NOT NULL DEFAULT 'x';
ALTER TABLE public.users ALTER COLUMN note TYPE varchar(200);
ALTER TABLE public.users ALTER COLUMN note SET DEFAULT 'none';
ALTER TABLE public.users ALTER COLUMN note DROP DEFAULT;
ALTER TABLE public.users ALTER COLUMN note SET NOT NULL;
ALTER TABLE public.users ALTER COLUMN note DROP NOT NULL;
ALTER TABLE public.users RENAME COLUMN note TO memo;
ALTER TABLE public.users DROP COLUMN memo CASCADE;
ALTER TABLE public.users RENAME TO people;
DROP TABLE IF EXISTS public.orgs, sales.missing CASCADE;
`
	s, err := schema.ParseDDL([]byte(ddl), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if s.Dialect != "postgresql" {
		t.Fatalf("dialect = %q", s.Dialect)
	}
	public := s.Names[0]
	if public.Name != "public" {
		t.Fatalf("ns = %q", public.Name)
	}
	byName := map[string]schema.Table{}
	for _, tb := range public.Tables {
		byName[tb.Name] = tb
	}
	users, ok := byName["people"] // renamed from users
	if !ok {
		t.Fatalf("renamed table people missing, tables = %v", tableNames(public.Tables))
	}
	byCol := map[string]schema.Column{}
	for _, c := range users.Columns {
		byCol[c.Name] = c
	}
	id := byCol["id"]
	if !id.Identity {
		t.Errorf("id identity = false, want true (GENERATED ALWAYS AS IDENTITY)")
	}
	if id.Nullable {
		t.Errorf("id nullable = true, want false")
	}
	if id.SQLType != "bigint" {
		t.Errorf("id type = %q", id.SQLType)
	}
	email := byCol["email"]
	if !hasUniqueCol(users.Unique, "email") {
		t.Errorf("email not unique: %+v", users.Unique)
	}
	if email.Nullable {
		t.Errorf("email nullable = true")
	}
	if got := byCol["nick"].Default; got != "NULL" {
		t.Errorf("nick default = %q, want NULL", got)
	}
	if got := byCol["joined"].Default; got != "(now() - interval '7 days')" {
		t.Errorf("joined default = %q", got)
	}
	var orgFK *schema.ForeignKey
	for i := range users.ForeignKeys {
		if users.ForeignKeys[i].RefTable == "orgs" {
			orgFK = &users.ForeignKeys[i]
		}
	}
	if orgFK == nil {
		t.Fatalf("orgs FK missing: %+v", users.ForeignKeys)
	}
	if orgFK.OnDelete != "set null" {
		t.Errorf("OnDelete = %q, want set null", orgFK.OnDelete)
	}
	if !reflect.DeepEqual(orgFK.RefColumns, []string{"id"}) {
		t.Errorf("RefColumns = %v", orgFK.RefColumns)
	}
	// ALTER COLUMN TYPE / SET / DROP round-trip ended with the added column gone again.
	if len(users.Columns) != 6 {
		t.Errorf("columns = %+v", users.Columns)
	}
	if _, ok := byCol["memo"]; ok {
		t.Errorf("memo still present after DROP COLUMN")
	}
	members := byName["members"]
	if !reflect.DeepEqual(members.PrimaryKey, []string{"first", "last"}) {
		t.Errorf("members PK = %v", members.PrimaryKey)
	}
	if len(users.Unique) == 0 || !reflect.DeepEqual(users.Unique[len(users.Unique)-1], []string{"email", "nick"}) {
		t.Errorf("users unique groups = %+v", users.Unique)
	}
}

func hasUniqueCol(groups [][]string, name string) bool {
	for _, g := range groups {
		for _, c := range g {
			if c == name {
				return true
			}
		}
	}
	return false
}

// TestParseDDLCheckCapture pins that CHECK constraint expressions are captured
// into Table.Checks (previously they were parsed and discarded).
func TestParseDDLCheckCapture(t *testing.T) {
	// Table-level CHECK (named and unnamed) in PostgreSQL.
	s, err := schema.ParseDDL([]byte(`
CREATE TABLE public.users (
	id bigint NOT NULL,
	email text,
	age integer,
	CONSTRAINT users_age_check CHECK (age >= 0),
	CHECK (email LIKE '%@%')
);
`), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	want := []string{"(age >= 0)", "(email LIKE '%@%')"}
	if !reflect.DeepEqual(s.Names[0].Tables[0].Checks, want) {
		t.Fatalf("Checks = %v, want %v", s.Names[0].Tables[0].Checks, want)
	}

	// Column-level CHECK in MySQL.
	s2, err := schema.ParseDDL([]byte("CREATE TABLE `app`.`t` (`a` int, `b` int CHECK (`b` > 0));"), "mysql")
	if err != nil {
		t.Fatalf("ParseDDL mysql: %v", err)
	}
	if len(s2.Names[0].Tables[0].Checks) != 1 || !strings.Contains(s2.Names[0].Tables[0].Checks[0], "`b` > 0") {
		t.Fatalf("mysql Checks = %v, want one CHECK on `b`", s2.Names[0].Tables[0].Checks)
	}

	// Oracle table-level CHECK.
	s3, err := schema.ParseDDL([]byte("CREATE TABLE APP.T (ID number(19), CONSTRAINT t_chk CHECK (ID > 0));"), "oracle12")
	if err != nil {
		t.Fatalf("ParseDDL oracle: %v", err)
	}
	if !reflect.DeepEqual(s3.Names[0].Tables[0].Checks, []string{"(ID > 0)"}) {
		t.Fatalf("oracle Checks = %v", s3.Names[0].Tables[0].Checks)
	}

	// Unbalanced CHECK must fail closed.
	if _, err := schema.ParseDDL([]byte("CREATE TABLE public.t (a int, CHECK (a > 0);"), "postgresql"); err == nil {
		t.Error("unbalanced CHECK: expected error")
	}
}

// TestParseDDLRenameTableIndexSync pins that ALTER TABLE ... RENAME TO keeps
// the parser's table index in sync: later statements using the new name must
// resolve, and both the old and new names must behave like freed/occupied
// slots for subsequent CREATE TABLE statements.
func TestParseDDLRenameTableIndexSync(t *testing.T) {
	// ALTER by the new name after a rename (regression: "unknown table").
	s, err := schema.ParseDDL([]byte(`
CREATE TABLE public.users (id bigint NOT NULL);
ALTER TABLE public.users RENAME TO people;
ALTER TABLE public.people ADD COLUMN age integer;
`), "postgresql")
	if err != nil {
		t.Fatalf("rename then alter by new name: %v", err)
	}
	var people *schema.Table
	for i := range s.Names[0].Tables {
		if s.Names[0].Tables[i].Name == "people" {
			people = &s.Names[0].Tables[i]
		}
	}
	if people == nil || len(people.Columns) != 2 {
		t.Fatalf("people table not renamed/extended: %+v", s.Names[0].Tables)
	}

	// Renaming again works, and the freed old name can be re-created.
	s, err = schema.ParseDDL([]byte(`
CREATE TABLE public.users (id bigint NOT NULL);
ALTER TABLE public.users RENAME TO people;
ALTER TABLE public.people RENAME TO users;
`), "postgresql")
	if err != nil {
		t.Fatalf("chained renames: %v", err)
	}
	if s.Names[0].Tables[0].Name != "users" {
		t.Fatalf("final table = %q, want users", s.Names[0].Tables[0].Name)
	}

	// Creating a table with the occupied new name must still be a duplicate.
	_, err = schema.ParseDDL([]byte(`
CREATE TABLE public.users (id bigint NOT NULL);
ALTER TABLE public.users RENAME TO people;
CREATE TABLE public.people (id bigint NOT NULL);
`), "postgresql")
	if err == nil || !strings.Contains(err.Error(), `duplicate table "people"`) {
		t.Errorf("create after rename to occupied name: err = %v", err)
	}
}

func TestParseDDLMySQLAdvanced(t *testing.T) {
	ddl := "USE app;\n" +
		"CREATE TABLE users (\n" +
		"  id bigint NOT NULL AUTO_INCREMENT,\n" +
		"  email varchar(255) NOT NULL,\n" +
		"  name text,\n" +
		"  modified timestamp ON UPDATE CURRENT_TIMESTAMP,\n" +
		"  org_id bigint,\n" +
		"  score decimal(10,2),\n" +
		"  PRIMARY KEY (id),\n" +
		"  UNIQUE KEY uq_email (email),\n" +
		"  UNIQUE KEY uq_multi (name(10), (score + 0)),\n" +
		"  KEY idx_org USING BTREE (org_id DESC),\n" +
		"  INDEX idx_email (email(10)),\n" +
		"  FULLTEXT KEY ft_name (name),\n" +
		"  SPATIAL INDEX sp_area (score),\n" +
		"  CONSTRAINT fk_org FOREIGN KEY (org_id) REFERENCES orgs(id) ON DELETE SET DEFAULT ON UPDATE NO ACTION MATCH SIMPLE\n" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin COMMENT='users' AUTO_INCREMENT=100 ROW_FORMAT=DYNAMIC;\n" +
		"CREATE TABLE orgs (id bigint NOT NULL, KEY k_id (id));\n" +
		"DROP TABLE IF EXISTS old_log;\n"
	s, err := schema.ParseDDL([]byte(ddl), "mysql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if len(s.Names) != 1 || s.Names[0].Name != "app" {
		t.Fatalf("namespaces = %+v, want [app]", s.Names)
	}
	users := s.Names[0].Tables[0]
	if users.Name != "users" {
		t.Fatalf("table = %q", users.Name)
	}
	id := users.Columns[0]
	if !id.Identity {
		t.Errorf("id identity = false, want true (AUTO_INCREMENT)")
	}
	mod := users.Columns[3]
	if mod.Name != "modified" || mod.SQLType != "timestamp" {
		t.Errorf("modified = %+v", mod)
	}
	// ON UPDATE CURRENT_TIMESTAMP is parsed and discarded (no schema field models it).
	var orgFK *schema.ForeignKey
	for i := range users.ForeignKeys {
		if users.ForeignKeys[i].RefTable == "orgs" {
			orgFK = &users.ForeignKeys[i]
		}
	}
	if orgFK == nil {
		t.Fatalf("orgs FK missing: %+v", users.ForeignKeys)
	}
	if orgFK.OnDelete != "set default" {
		t.Errorf("OnDelete = %q, want set default", orgFK.OnDelete)
	}
}

func TestParseDDLSQLiteOptions(t *testing.T) {
	ddl := `
CREATE TABLE users (
	id integer PRIMARY KEY AUTOINCREMENT,
	email text NOT NULL UNIQUE,
	note text
) STRICT;

CREATE TABLE events (
	id integer NOT NULL,
	kind text NOT NULL,
	PRIMARY KEY (id)
) WITHOUT ROWID;
`
	s, err := schema.ParseDDL([]byte(ddl), "sqlite")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if len(s.Names) != 1 || s.Names[0].Name != "main" {
		t.Fatalf("namespaces = %+v, want [main]", s.Names)
	}
	if len(s.Names[0].Tables) != 2 {
		t.Fatalf("tables = %+v", s.Names[0].Tables)
	}
	users := s.Names[0].Tables[0]
	id := users.Columns[0]
	// PRIMARY KEY forces NOT NULL; AUTOINCREMENT after PRIMARY KEY is consumed
	// as a constraint modifier (the PK already makes the column the rowid alias).
	if id.Nullable {
		t.Errorf("id nullable = true, want false (PRIMARY KEY)")
	}
	if !reflect.DeepEqual(users.PrimaryKey, []string{"id"}) {
		t.Errorf("PK = %v", users.PrimaryKey)
	}
}

func TestParseDDLOracleAdvanced(t *testing.T) {
	ddl := `
CREATE TABLE APP.USERS (
	ID number(19) NOT NULL ENABLE,
	EMAIL varchar2(255) NOT NULL,
	ORG_ID number(19) UNIQUE USING INDEX users_org_idx,
	STATUS varchar2(20) NOT NULL DEFERRABLE DEFAULT 'ACTIVE',
	AUDIT_TS timestamp NOT NULL INITIALLY IMMEDIATE,
	CONSTRAINT pk_users PRIMARY KEY (ID) USING INDEX TABLESPACE app_idx ENABLE,
	CONSTRAINT fk_org FOREIGN KEY (ORG_ID) REFERENCES APP.ORGS(ID) ON DELETE CASCADE
) SEGMENT CREATION IMMEDIATE PCTFREE 10 PCTUSED 40 INITRANS 1 LOGGING NOCOMPRESS
  TABLESPACE app_data STORAGE (INITIAL 65536) ENABLE ROW MOVEMENT;

CREATE TABLE APP.ORGS (ID number(19) NOT NULL, NAME varchar2(100) NOT NULL);
`
	s, err := schema.ParseDDL([]byte(ddl), "oracle12")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if len(s.Names) != 1 || s.Names[0].Name != "APP" || len(s.Names[0].Tables) != 2 {
		t.Fatalf("schema = %+v", s)
	}
	users := s.Names[0].Tables[0]
	if got := users.Columns[0].SQLType; got != "number(19)" {
		t.Errorf("ID type = %q", got)
	}
	status := users.Columns[3]
	if got := status.Default; got != "'ACTIVE'" {
		t.Errorf("STATUS default = %q", got)
	}
	if status.Nullable {
		t.Errorf("STATUS nullable = true, want false")
	}
	if !reflect.DeepEqual(users.PrimaryKey, []string{"ID"}) {
		t.Errorf("PK = %v", users.PrimaryKey)
	}
	if len(users.ForeignKeys) != 1 || users.ForeignKeys[0].RefTable != "ORGS" || users.ForeignKeys[0].OnDelete != "cascade" {
		t.Errorf("FKs = %+v", users.ForeignKeys)
	}
}

func TestParseDDLErrors(t *testing.T) {
	base := "CREATE TABLE public.t (id bigint NOT NULL);"
	cases := []struct {
		name    string
		ddl     string
		dialect string
		want    string
	}{
		{"unknown dialect", base, "bogus", "unknown dialect"},
		{"empty input", "   ", "postgresql", "no CREATE TABLE statements found"},
		{"no tables", "SET search_path = public;", "postgresql", "no CREATE TABLE statements found"},
		{"create table as", "CREATE TABLE public.t AS SELECT 1;", "postgresql", "CREATE TABLE ... AS is not supported"},
		{"partition of", "CREATE TABLE public.t PARTITION OF public.p;", "postgresql", "CREATE TABLE PARTITION is not supported"},
		{"create type", "CREATE TYPE mood AS ENUM ('sad');", "postgresql", "unsupported DDL statement CREATE TYPE"},
		{"create view", "CREATE VIEW v AS SELECT 1;", "postgresql", "unsupported DDL statement CREATE VIEW"},
		{"create temp", "CREATE TEMP TABLE t (id int);", "postgresql", "unsupported DDL statement CREATE TEMP"},
		{"create bogus", "CREATE bogus;", "postgresql", "unsupported DDL statement"},
		{"or replace typo", "CREATE OR BOGUS;", "postgresql", "expected \"replace\""},
		{"use on postgres", "USE app;\n" + base, "postgresql", "USE is only supported for mysql"},
		{"mysql unqualified", "CREATE TABLE users (id bigint);", "mysql", "needs a namespace prefix"},
		{"exclude constraint", "CREATE TABLE public.t (a int, EXCLUDE USING gist (a WITH =));", "postgresql", "EXCLUDE constraints are not supported"},
		{"duplicate primary key column", "CREATE TABLE public.t (id bigint PRIMARY KEY, other int PRIMARY KEY);", "postgresql", "duplicate primary key"},
		{"duplicate primary key table", "CREATE TABLE public.t (id bigint PRIMARY KEY, CONSTRAINT pk PRIMARY KEY (id));", "postgresql", "duplicate primary key"},
		{"alter unknown table", "ALTER TABLE public.nope ADD COLUMN x int;", "postgresql", "unknown table"},
		{"alter unknown action", base + "\nALTER TABLE public.t BOGUS;", "postgresql", "unsupported ALTER TABLE"},
		{"alter unknown column", base + "\nALTER TABLE public.t ALTER COLUMN nope SET NOT NULL;", "postgresql", "unknown column"},
		{"alter set bogus", base + "\nALTER TABLE public.t ALTER COLUMN id SET BOGUS;", "postgresql", "unsupported ALTER COLUMN SET"},
		{"alter drop bogus", base + "\nALTER TABLE public.t ALTER COLUMN id DROP BOGUS;", "postgresql", "unsupported ALTER COLUMN DROP"},
		{"alter column bogus", base + "\nALTER TABLE public.t ALTER COLUMN id BOGUS;", "postgresql", "unsupported ALTER COLUMN"},
		{"alter rename column missing to", base + "\nALTER TABLE public.t RENAME COLUMN id nope;", "postgresql", "expected TO after RENAME COLUMN"},
		{"alter rename missing target", base + "\nALTER TABLE public.t RENAME nope;", "postgresql", "expected COLUMN or TO after RENAME"},
		{"alter index", "ALTER INDEX idx RENAME TO other;", "postgresql", "only ALTER TABLE is supported"},
		{"alter unknown ns", "ALTER TABLE nope.t ADD COLUMN x int;", "postgresql", "unknown table"},
		{"drop index", "DROP INDEX idx;", "postgresql", "only DROP TABLE is ignored"},
		{"generated as expr", "CREATE TABLE public.t (id int GENERATED ALWAYS AS (1 + 1));", "postgresql", "generated columns are not supported"},
		{"generated missing as", "CREATE TABLE public.t (id int GENERATED ALWAYS IDENTITY);", "postgresql", "expected \"as\""},
		{"ref action bogus", "CREATE TABLE public.t (a int REFERENCES public.p(id) ON DELETE BOGUS);", "postgresql", "unsupported referential action"},
		{"ref set bogus", "CREATE TABLE public.t (a int REFERENCES public.p(id) ON DELETE SET BOGUS);", "postgresql", "expected NULL or DEFAULT after SET"},
		{"ref on bogus", "CREATE TABLE public.t (a int REFERENCES public.p(id) ON BOGUS);", "postgresql", "expected DELETE or UPDATE after ON"},
		{"missing parent table", "CREATE TABLE public.t (a int REFERENCES public.p(id));", "postgresql", ""},
		{"unbalanced check", "CREATE TABLE public.t (a int CHECK (a > 0;", "postgresql", "unbalanced parentheses"},
		{"no columns", "CREATE TABLE public.t ();", "postgresql", "has no columns"},
		{"missing type", "CREATE TABLE public.t (a NOT NULL);", "postgresql", "missing type"},
		{"missing default expr", "CREATE TABLE public.t (a int DEFAULT);", "postgresql", "missing DEFAULT expression"},
		{"statement end", "DROP TABLE public.t RESTRICT BOGUS;", "postgresql", "expected ';' or end of input"},
		{"mysql option missing equals", "CREATE TABLE app.t (id bigint) ENGINE InnoDB;", "mysql", "expected '=' after table option"},
		{"mysql option bogus", "CREATE TABLE app.t (id bigint) BOGUS=1;", "mysql", "unsupported table option"},
		{"mysql default bogus", "CREATE TABLE app.t (id bigint) DEFAULT BOGUS=1;", "mysql", "unsupported table option DEFAULT"},
		{"mysql character set missing equals", "CREATE TABLE app.t (id bigint) CHARACTER SET utf8;", "mysql", "expected '=' after CHARACTER SET"},
		{"mysql default missing equals", "CREATE TABLE app.t (id bigint) DEFAULT CHARSET utf8;", "mysql", "expected '=' after table option"},
		{"sqlite option bogus", "CREATE TABLE t (id integer) BOGUS;", "sqlite", "unsupported table option"},
		{"oracle option bogus", "CREATE TABLE APP.T (ID number(19)) BOGUS;", "oracle12", "unsupported table option"},
		{"oracle segment bogus", "CREATE TABLE APP.T (ID number(19)) SEGMENT CREATION BOGUS;", "oracle12", "expected IMMEDIATE or DEFERRED"},
		{"oracle organization bogus", "CREATE TABLE APP.T (ID number(19)) ORGANIZATION BOGUS;", "oracle12", "expected INDEX or HEAP after ORGANIZATION"},
		{"oracle organization external", "CREATE TABLE APP.T (ID number(19)) ORGANIZATION EXTERNAL;", "oracle12", "ORGANIZATION EXTERNAL is not supported"},
		{"oracle parallel", "CREATE TABLE APP.T (ID number(19)) PARALLEL 4;", "oracle12", ""},
		{"postgres option bogus", "CREATE TABLE public.t (id bigint NOT NULL) BOGUS=1;", "postgresql", "unsupported table option"},
		{"mysql missing equals after option", "CREATE TABLE app.t (id bigint) CHARSET;", "mysql", "expected '=' after table option"},
		{"unsupported statement", "TRUNCATE TABLE public.t;", "postgresql", "unsupported DDL statement"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := schema.ParseDDL([]byte(tc.ddl), tc.dialect)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("ParseDDL: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("ParseDDL succeeded, want error %q (schema %+v)", tc.want, s)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestParseDDLStatementEndVariants(t *testing.T) {
	// Multiple semicolons between statements and no trailing semicolon.
	ddl := ";;CREATE TABLE public.t (id bigint NOT NULL);;\n" +
		"CREATE TABLE public.u (id bigint)"
	s, err := schema.ParseDDL([]byte(ddl), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if len(s.Names) != 1 || len(s.Names[0].Tables) != 2 {
		t.Fatalf("schema = %+v", s)
	}
}
