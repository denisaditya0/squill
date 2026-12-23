package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
)

// externalStatement is a Statement implemented outside the package: it must be
// classified conservatively as KindUnknown.
type externalStatement struct{}

func (externalStatement) ToSQL() (string, []any, error) { return "SELECT 1", nil, nil }

func TestStatementKindOf(t *testing.T) {
	pg := squill.New(squill.Postgres)
	createTable := pg.CreateTable("t")
	createTable.Column("id", squill.Int32).PrimaryKey()
	cases := []struct {
		name string
		stmt squill.Statement
		want squill.StatementKind
	}{
		{"select", pg.Select(usersID).From(users), squill.KindSelect},
		{"select zero value", &squill.SelectBuilder{}, squill.KindSelect},
		{"insert", pg.InsertInto(users).Columns("id").Values(int64(1)), squill.KindInsert},
		{"update", pg.Update(users).Set("name", "x"), squill.KindUpdate},
		{"delete", pg.DeleteFrom(users), squill.KindDelete},
		{"union", pg.UnionAll(pg.Select(usersID).From(users), pg.Select(usersID).From(users)), squill.KindSelect},
		{"values", pg.Values([]any{int64(1)}), squill.KindSelect},
		{"create table", createTable, squill.KindDDL},
		{"create table as", pg.CreateTableAs("t", pg.Select(usersID).From(users)), squill.KindDDL},
		{"drop table", pg.DropTable("t"), squill.KindDDL},
		{"truncate", pg.Truncate("t"), squill.KindDDL},
		{"create index", pg.CreateIndex("i").On("t").Columns("id"), squill.KindDDL},
		{"drop index", pg.DropIndex("i"), squill.KindDDL},
		{"alter table", pg.AlterTable("t").AddColumn("c", squill.Int32), squill.KindDDL},
		{"create view", pg.CreateView("v", pg.Select(usersID).From(users)), squill.KindDDL},
		{"create sequence", pg.CreateSequence("s"), squill.KindDDL},
		{"create schema", pg.CreateSchema("x"), squill.KindDDL},
		{"raw sql", pg.RawSQL("SELECT 1"), squill.KindUnknown},
		{"external statement", externalStatement{}, squill.KindUnknown},
		{"nil", nil, squill.KindUnknown},
		{"select into", pg.Select(usersID).From(users).Into("copy"), squill.KindDDL},
		{"select for update", pg.Select(usersID).From(users).ForUpdate(), squill.KindUnknown},
		{"select for share", pg.Select(usersID).From(users).ForShare(), squill.KindUnknown},
	}
	for _, tc := range cases {
		if got := squill.StatementKindOf(tc.stmt); got != tc.want {
			t.Errorf("%s: kind = %v, want %v", tc.name, got, tc.want)
		}
		if tc.want != squill.KindSelect && squill.StatementKindOf(tc.stmt).ReadOnly() {
			t.Errorf("%s: non-select must not be ReadOnly", tc.name)
		}
	}
	if !squill.KindSelect.ReadOnly() {
		t.Error("KindSelect must be ReadOnly")
	}
	names := map[squill.StatementKind]string{
		squill.KindUnknown: "unknown",
		squill.KindSelect:  "select",
		squill.KindInsert:  "insert",
		squill.KindUpdate:  "update",
		squill.KindDelete:  "delete",
		squill.KindDDL:     "ddl",
	}
	for kind, want := range names {
		if got := kind.String(); got != want {
			t.Errorf("StatementKind(%d).String() = %q, want %q", kind, got, want)
		}
	}
}

// A WITH prefix must not hide a write behind a select.
func TestStatementKindOfCTEs(t *testing.T) {
	pg := squill.New(squill.Postgres)

	readCTE := pg.With("x", pg.Select(usersID).From(users))
	if got := squill.StatementKindOf(pg.Select(usersID).From(readCTE.Ref()).With(readCTE)); got != squill.KindSelect {
		t.Errorf("read CTE kind = %v, want select", got)
	}

	writeCTE := pg.With("x", pg.InsertInto(users).Columns("id").Values(int64(1)))
	if got := squill.StatementKindOf(pg.Select(usersID).From(writeCTE.Ref()).With(writeCTE)); got != squill.KindInsert {
		t.Errorf("data-modifying CTE kind = %v, want insert", got)
	}

	rawCTE := pg.With("x", squill.Raw("SELECT 1"))
	if got := squill.StatementKindOf(pg.Select(usersID).From(rawCTE.Ref()).With(rawCTE)); got != squill.KindUnknown {
		t.Errorf("unclassifiable CTE kind = %v, want unknown", got)
	}

	unionCTE := pg.With("x", pg.UnionAll(pg.Select(usersID).From(users), pg.Select(usersID).From(users)))
	if got := squill.StatementKindOf(pg.Select(usersID).From(unionCTE.Ref()).With(unionCTE)); got != squill.KindSelect {
		t.Errorf("union CTE kind = %v, want select", got)
	}
}

func TestStatementKindOfTypedNilAndDMLCTEs(t *testing.T) {
	pg := squill.New(squill.Postgres)

	var nilSel *squill.SelectBuilder
	var nilIns *squill.InsertBuilder
	var nilUpd *squill.UpdateBuilder
	var nilDel *squill.DeleteBuilder
	var nilUnion *squill.UnionBuilder
	var nilValues *squill.ValuesBuilder
	var nilCreate *squill.CreateTableBuilder
	for name, stmt := range map[string]squill.Statement{
		"typed nil select": nilSel,
		"typed nil insert": nilIns,
		"typed nil update": nilUpd,
		"typed nil delete": nilDel,
		"typed nil union":  nilUnion,
		"typed nil values": nilValues,
		"typed nil create": nilCreate,
	} {
		if got := squill.StatementKindOf(stmt); got != squill.KindUnknown {
			t.Errorf("%s: kind = %v, want unknown", name, got)
		}
	}

	writeCTE := pg.With("x", pg.Update(users).Set("name", "x"))
	if got := squill.StatementKindOf(pg.InsertInto(users).Columns("id").Values(int64(1)).With(writeCTE)); got == squill.KindSelect || got.ReadOnly() {
		t.Errorf("insert with write CTE kind = %v, want non-read", got)
	}
	rawCTE := pg.With("x", squill.Raw("DELETE FROM users"))
	if got := squill.StatementKindOf(pg.InsertInto(users).Columns("id").Values(int64(1)).With(rawCTE)); got != squill.KindUnknown {
		t.Errorf("insert with raw CTE kind = %v, want unknown", got)
	}
	readCTE := pg.With("x", pg.Select(usersID).From(users))
	if got := squill.StatementKindOf(pg.InsertInto(users).Columns("id").Values(int64(1)).With(readCTE)); got != squill.KindInsert {
		t.Errorf("insert with read CTE kind = %v, want insert", got)
	}
}
