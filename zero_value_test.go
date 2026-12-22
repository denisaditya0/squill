package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
)

// Every builder renders through renderWith, so a value that was never attached
// to a DB (a struct literal or zero value) reports the missing dialect instead
// of dereferencing a nil *DB.
func TestZeroValueBuilderToSQLReturnsError(t *testing.T) {
	cases := []struct {
		name string
		q    query
	}{
		{"select", &squill.SelectBuilder{}},
		{"insert", &squill.InsertBuilder{}},
		{"update", &squill.UpdateBuilder{}},
		{"delete", &squill.DeleteBuilder{}},
		{"union", &squill.UnionBuilder{}},
		{"values", &squill.ValuesBuilder{}},
		{"create table", &squill.CreateTableBuilder{}},
		{"create table as", &squill.CreateTableAsBuilder{}},
		{"alter table", &squill.AlterTableBuilder{}},
		{"drop table", &squill.DropTableBuilder{}},
		{"truncate", &squill.TruncateBuilder{}},
		{"create index", &squill.CreateIndexBuilder{}},
		{"drop index", &squill.DropIndexBuilder{}},
		{"create view", &squill.CreateViewBuilder{}},
		{"drop view", &squill.DropViewBuilder{}},
		{"create sequence", &squill.CreateSequenceBuilder{}},
		{"drop sequence", &squill.DropSequenceBuilder{}},
		{"create schema", &squill.CreateSchemaBuilder{}},
		{"drop schema", &squill.DropSchemaBuilder{}},
	}
	for _, tc := range cases {
		sql, args, err := tc.q.ToSQL()
		if err == nil {
			t.Errorf("%s: zero value rendered %q, want an error", tc.name, sql)
			continue
		}
		if !strings.Contains(err.Error(), "no dialect") {
			t.Errorf("%s: error = %v, want the missing-dialect message", tc.name, err)
		}
		if sql != "" || args != nil {
			t.Errorf("%s: zero value returned sql %q args %#v with the error", tc.name, sql, args)
		}
	}
}

// DB.Supports is the factory-level form of Dialect.Supports and must agree with
// it for every feature on every built-in dialect.
func TestDBSupportsMatchesDialect(t *testing.T) {
	for _, f := range factories() {
		for _, feat := range squill.AllFeatures {
			if got, want := f.db.Supports(feat), f.db.Dialect().Supports(feat); got != want {
				t.Errorf("%s: DB.Supports(%s) = %v, Dialect().Supports = %v", f.name, feat, got, want)
			}
		}
	}
}
