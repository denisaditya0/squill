package codegen

import (
	"os"
	"strings"
	"testing"
)

func TestParseSchemaJSONFixture(t *testing.T) {
	data, err := os.ReadFile("../../testdata/codegen/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseSchemaJSON(data)
	if err != nil {
		t.Fatalf("ParseSchemaJSON: %v", err)
	}
	if s.Dialect != "postgresql" {
		t.Fatalf("dialect = %q", s.Dialect)
	}
	if len(s.Names) != 1 || s.Names[0].Name != "public" {
		t.Fatalf("namespaces = %+v", s.Names)
	}
	users := s.Names[0].Tables[0]
	if users.Name != "users" || len(users.Columns) != 6 {
		t.Fatalf("users = %+v", users)
	}
	if !users.Columns[2].Nullable || users.Columns[2].SQLType != "varchar(120)" {
		t.Errorf("display_name = %+v", users.Columns[2])
	}
	if !users.Columns[0].Identity {
		t.Errorf("id identity = false, want true")
	}
	if len(users.PrimaryKey) != 1 || users.PrimaryKey[0] != "id" {
		t.Errorf("primary key = %v", users.PrimaryKey)
	}
	events := s.Names[0].Tables[1]
	if len(events.ForeignKeys) != 1 || events.ForeignKeys[0].RefTable != "users" {
		t.Errorf("foreign keys = %+v", events.ForeignKeys)
	}
	if events.ForeignKeys[0].OnDelete != "cascade" {
		t.Errorf("on_delete = %q, want cascade", events.ForeignKeys[0].OnDelete)
	}
}

func TestParseSchemaJSONErrors(t *testing.T) {
	cases := map[string]string{
		"bad format":       `{"format":"squill-schema/2","dialect":"postgresql","namespaces":[]}`,
		"no namespaces":    `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[]}`,
		"missing nullable": `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t","columns":[{"name":"c","type":"int"}]}]}]}`,
		"missing type":     `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t","columns":[{"name":"c","type":"","nullable":false}]}]}]}`,
		"unknown field":    `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t","columns":[{"name":"c","type":"int","nullable":false,"bogus":1}]}]}]}`,
		"duplicate table":  `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t","columns":[{"name":"c","type":"int","nullable":false}]},{"name":"t","columns":[{"name":"c","type":"int","nullable":false}]}]}]}`,
		"pk unknown col":   `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t","columns":[{"name":"c","type":"int","nullable":false}],"primary_key":["id"]}]}]}`,
		"fk unknown col":   `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t","columns":[{"name":"c","type":"int","nullable":false}],"foreign_keys":[{"columns":["nope"],"ref_table":"u"}]}]}]}`,
		"nul in name":      `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[{"name":"t\u0000","columns":[{"name":"c","type":"int","nullable":false}]}]}]}`,
		"trailing data":    `{"format":"squill-schema/1","dialect":"postgresql","namespaces":[{"name":"public","tables":[]}]} {}`,
	}
	for name, src := range cases {
		if _, err := ParseSchemaJSON([]byte(src)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestSchemaValidateReportsContext(t *testing.T) {
	s := Schema{
		Dialect: "postgresql",
		Names: []Namespace{{
			Name: "public",
			Tables: []Table{{
				Name:    "t",
				Columns: []Column{{Name: "c", SQLType: "int"}},
				Unique:  [][]string{{"missing"}},
			}},
		}},
	}
	err := s.Validate()
	if err == nil || !strings.Contains(err.Error(), "unique key references unknown column") {
		t.Fatalf("Validate() = %v", err)
	}
}
