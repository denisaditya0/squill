package schema_test

import (
	"reflect"
	"testing"

	"github.com/denisaditya0/squill/schema"
)

var fuzzDialects = []string{"postgresql", "mysql", "sqlite", "oracle12", "oracle11"}

func fuzzDialect(d string) string {
	for _, ok := range fuzzDialects {
		if d == ok {
			return d
		}
	}
	return "postgresql"
}

// FuzzParseDDL: arbitrary text must never panic; a successful parse must be
// valid and deterministic.
func FuzzParseDDL(f *testing.F) {
	for _, src := range []string{
		`CREATE TABLE t (c int);`,
		`CREATE TABLE app.users (id bigint PRIMARY KEY, email text NOT NULL);`,
		`USE app; CREATE TABLE x (id int AUTO_INCREMENT PRIMARY KEY) ENGINE=InnoDB;`,
		"CREATE TABLE \"T\" (\"C\" NUMBER(10,0));",
		`CREATE TABLE APP.USERS (ID NUMBER(10,0) PRIMARY KEY) TABLESPACE USERS;`,
		`CREATE TABLE t (c int) PARTITION BY LIST (c);`,
		`CREATE TABLE t (`,
		`/* unterminated`,
		`CREATE TYPE mood AS ENUM ('a');`,
		`ALTER TABLE t ADD COLUMN c int;`,
	} {
		for _, d := range fuzzDialects {
			f.Add(src, d)
		}
	}
	f.Fuzz(func(t *testing.T, src, dialect string) {
		if len(src) > 64<<10 {
			t.Skip()
		}
		d := fuzzDialect(dialect)
		s, err := schema.ParseDDL([]byte(src), d)
		if err != nil {
			return
		}
		if err := s.Validate(); err != nil {
			t.Fatalf("ParseDDL succeeded but schema is invalid: %v", err)
		}
		again, err := schema.ParseDDL([]byte(src), d)
		if err != nil {
			t.Fatalf("second parse failed: %v", err)
		}
		if !reflect.DeepEqual(s, again) {
			t.Fatalf("non-deterministic parse")
		}
	})
}

