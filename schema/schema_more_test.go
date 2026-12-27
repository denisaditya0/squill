package schema

import (
	"strings"
	"testing"
)

func TestParseSchemaDocumentJSON(t *testing.T) {
	src := []byte(`{
  "format": "squill-schema/1",
  "dialect": "postgresql",
  "namespaces": [
    {
      "name": "public",
      "tables": [
        {
          "name": "users",
          "primary_key": ["id"],
          "unique": [["email"]],
          "foreign_keys": [
            {"columns": ["org_id"], "ref_table": "orgs", "ref_columns": ["id"], "on_delete": "CASCADE"}
          ],
          "columns": [
            {"name": "id", "type": "bigint", "nullable": false, "identity": true},
            {"name": "org_id", "type": "bigint", "nullable": false},
            {"name": "email", "type": "text", "nullable": false},
            {"name": "name", "type": "text", "nullable": true, "default": "'anon'"}
          ]
        },
        {
          "name": "orgs",
          "columns": [
            {"name": "id", "type": "bigint", "nullable": false, "identity": true}
          ]
        }
      ]
    }
  ]
}`)
	s, err := ParseSchemaDocument(src, "postgresql")
	if err != nil {
		t.Fatalf("ParseSchemaDocument: %v", err)
	}
	if s.Dialect != "postgresql" || len(s.Names) != 1 || len(s.Names[0].Tables) != 2 {
		t.Fatalf("unexpected schema: %+v", s)
	}
	users := s.Names[0].Tables[0]
	if users.Name != "users" || len(users.Columns) != 4 || len(users.ForeignKeys) != 1 {
		t.Fatalf("unexpected users table: %+v", users)
	}
	if users.Columns[3].Default != "'anon'" || !users.Columns[0].Identity {
		t.Fatalf("unexpected column attrs: %+v", users.Columns)
	}
	if _, err := ParseSchemaDocument(src, "mysql"); err == nil {
		t.Fatal("expected dialect mismatch error")
	}
}

func TestParseSchemaJSONErrors(t *testing.T) {
	_, err := ParseSchemaJSON([]byte(`{"format":"nope","dialect":"postgresql","namespaces":[]}`))
	if err == nil || !strings.Contains(err.Error(), "unsupported format") {
		t.Fatalf("expected format error, got %v", err)
	}
	_, err = ParseSchemaJSON([]byte(`{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"p","tables":[{"name":"t","columns":[{"name":"id","type":"int"}]}]}]}`))
	if err == nil || !strings.Contains(err.Error(), "missing \"nullable\"") {
		t.Fatalf("expected nullable error, got %v", err)
	}
}

func TestParseHarvestDocument(t *testing.T) {
	tsv := "" +
		"#squill-harvest/1\n" +
		"#dialect\tpostgresql\n" +
		"public\tusers\tid\tbigint\t0\t1\t1\n" +
		"public\tusers\temail\ttext\t0\t0\t2\n" +
		"public\torders\tid\tbigint\t0\t1\t1\n" +
		"public\torders\tuser_id\tbigint\t0\t0\t2\n"
	s, err := ParseSchemaDocument([]byte(tsv), "")
	if err != nil {
		t.Fatalf("ParseSchemaDocument TSV: %v", err)
	}
	if s.Dialect != "postgresql" || len(s.Names) != 1 || len(s.Names[0].Tables) != 2 {
		t.Fatalf("unexpected schema: %+v", s)
	}
	if got := s.Names[0].Tables[0].PrimaryKey; len(got) != 1 || got[0] != "id" {
		t.Fatalf("unexpected pk: %v", got)
	}
	if _, err := ParseHarvest([]byte(tsv), "mysql"); err == nil {
		t.Fatal("expected dialect mismatch")
	}
}

func TestParseHarvestErrors(t *testing.T) {
	_, err := ParseHarvest([]byte("public\tusers\tid\tbigint\tnope\t0\t1\n"), "postgresql")
	if err == nil {
		t.Fatal("expected bool parse error")
	}
	_, err = ParseHarvest([]byte("public\tusers\tid\tbigint\t0\t0\t1\npublic\tusers\tid2\ttext\t0\t0\t1\n"), "postgresql")
	if err == nil || !strings.Contains(err.Error(), "duplicate position") {
		t.Fatalf("expected duplicate position error, got %v", err)
	}
}

func TestFilterAndValidate(t *testing.T) {
	f := Filter{Schemas: []string{"public"}, Tables: []string{"user*"}, Exclude: []string{"user_tmp"}}
	if !f.KeepNamespace("public") || f.KeepNamespace("other") {
		t.Fatal("namespace filter")
	}
	if !f.KeepTable("public", "users") {
		t.Fatal("users should be kept")
	}
	if f.KeepTable("public", "user_tmp") {
		t.Fatal("user_tmp should be excluded")
	}
	if f.KeepTable("public", "orders") {
		t.Fatal("orders should be filtered out")
	}

	s := Schema{Dialect: "postgresql", Names: []Namespace{{Name: "public", Tables: []Table{{Name: "users", Columns: []Column{{Name: "id", SQLType: "bigint"}}}}}}}
	if err := s.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	bad := s
	bad.Names[0].Tables[0].Columns = nil
	if err := bad.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestParseDDLBasic(t *testing.T) {
	ddl := `
CREATE TABLE public.users (
	id bigint PRIMARY KEY,
	email text NOT NULL UNIQUE,
	org_id bigint REFERENCES public.orgs(id) ON DELETE CASCADE,
	name text DEFAULT 'anon',
	created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE public.orgs (
	id bigint PRIMARY KEY,
	name text NOT NULL
);

CREATE INDEX idx_users_email ON public.users (email);
ALTER TABLE public.users ADD COLUMN age integer;
`
	s, err := ParseDDL([]byte(ddl), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if s.Dialect != "postgresql" || len(s.Names) != 1 {
		t.Fatalf("unexpected schema: %+v", s)
	}
	if len(s.Names[0].Tables) != 2 {
		t.Fatalf("tables: %+v", s.Names[0].Tables)
	}
}

func TestParseDDLMore(t *testing.T) {
	ddl := `
CREATE TABLE public.parent (id bigint PRIMARY KEY);
CREATE TABLE public.child (
	id bigint NOT NULL,
	parent_id bigint NOT NULL,
	name text,
	email text,
	CONSTRAINT pk_child PRIMARY KEY (id),
	CONSTRAINT fk_parent FOREIGN KEY (parent_id) REFERENCES public.parent(id) ON DELETE CASCADE ON UPDATE NO ACTION,
	CONSTRAINT uq_child_email UNIQUE (email)
);
ALTER TABLE public.child ADD COLUMN age integer NOT NULL DEFAULT 0;
DROP TABLE IF EXISTS public.old_table;
`
	s, err := ParseDDL([]byte(ddl), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if len(s.Names) != 1 || len(s.Names[0].Tables) < 2 {
		t.Fatalf("unexpected schema: %+v", s)
	}
	child := s.Names[0].Tables[1]
	if len(child.ForeignKeys) != 1 || child.ForeignKeys[0].RefTable != "parent" {
		t.Fatalf("unexpected fk: %+v", child.ForeignKeys)
	}
	if len(child.Unique) == 0 {
		t.Fatalf("expected unique constraint: %+v", child)
	}
}

func TestParseDDLMySQLAndSQLite(t *testing.T) {
	mysqlDDL := "CREATE TABLE `app`.`users` (\n" +
		"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
		"  `email` varchar(255) NOT NULL,\n" +
		"  `name` text DEFAULT NULL,\n" +
		"  PRIMARY KEY (`id`),\n" +
		"  UNIQUE KEY `uq_email` (`email`)\n" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;"
	s, err := ParseDDL([]byte(mysqlDDL), "mysql")
	if err != nil {
		t.Fatalf("ParseDDL mysql: %v", err)
	}
	if len(s.Names) != 1 || len(s.Names[0].Tables) != 1 {
		t.Fatalf("unexpected mysql schema: %+v", s)
	}
	sqliteDDL := `CREATE TABLE users (
  id integer PRIMARY KEY AUTOINCREMENT,
  email text NOT NULL UNIQUE,
  note text DEFAULT 'x'
);`
	s2, err := ParseDDL([]byte(sqliteDDL), "sqlite")
	if err != nil {
		t.Fatalf("ParseDDL sqlite: %v", err)
	}
	if len(s2.Names) != 1 || s2.Names[0].Tables[0].Name != "users" {
		t.Fatalf("unexpected sqlite schema: %+v", s2)
	}
}

func TestSchemaValidateAndHarvestMore(t *testing.T) {
	// duplicate namespace / table / column / missing type
	bad := Schema{Dialect: "postgresql", Names: []Namespace{{Name: "public", Tables: []Table{{Name: "t", Columns: []Column{{Name: "id", SQLType: ""}}}}}}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected missing type")
	}
	dup := Schema{Dialect: "postgresql", Names: []Namespace{
		{Name: "public", Tables: []Table{{Name: "t", Columns: []Column{{Name: "id", SQLType: "int"}}}}},
		{Name: "public", Tables: []Table{{Name: "t2", Columns: []Column{{Name: "id", SQLType: "int"}}}}},
	}}
	if err := dup.Validate(); err == nil {
		t.Fatal("expected duplicate ns")
	}

	// harvest with quoted/spacing and multiple tables
	tsv := "#squill-harvest/1\n#dialect\tmysql\napp\tusers\tid\tbigint\t0\t1\t1\napp\tusers\tname\ttext\t1\t0\t2\napp\tposts\tid\tbigint\t0\t1\t1\n"
	s, err := ParseHarvest([]byte(tsv), "mysql")
	if err != nil {
		t.Fatalf("ParseHarvest: %v", err)
	}
	if err := s.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(s.Names) != 1 || len(s.Names[0].Tables) != 2 {
		t.Fatalf("unexpected: %+v", s)
	}

	// ParseSchemaJSON copy helpers / defaults / foreign keys
	src := []byte(`{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t","primary_key":["id"],"columns":[{"name":"id","type":"bigint","nullable":false},{"name":"v","type":"text","nullable":true,"default":"x"}]}]}]}`)
	s2, err := ParseSchemaJSON(src)
	if err != nil {
		t.Fatalf("ParseSchemaJSON: %v", err)
	}
	if s2.Names[0].Tables[0].Columns[1].Default != "x" {
		t.Fatalf("default: %+v", s2)
	}
}
