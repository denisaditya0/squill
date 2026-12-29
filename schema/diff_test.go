package schema

import (
	"reflect"
	"testing"
)

func TestDiffBasic(t *testing.T) {
	usersCols := []Column{
		{Name: "id", SQLType: "bigint", Nullable: false},
		{Name: "email", SQLType: "text", Nullable: false},
	}
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{{Name: "users", Columns: usersCols}}}}

	otherUsersCols := []Column{
		{Name: "id", SQLType: "bigint", Nullable: false},
		{Name: "email", SQLType: "text", Nullable: true},
		{Name: "name", SQLType: "text", Nullable: true},
	}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "users", Columns: otherUsersCols},
		{Name: "orgs", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}

	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) == 0 {
		t.Fatal("expected changes")
	}
	hasAddTable := false
	hasAddCol := false
	hasModify := false
	for _, c := range changes {
		if c.Type == AddTable && c.Table == "orgs" {
			hasAddTable = true
		}
		if c.Type == AddColumn && c.NewName == "name" {
			hasAddCol = true
		}
		if c.Type == ModifyNullability {
			hasModify = true
		}
	}
	if !hasAddTable || !hasAddCol || !hasModify {
		t.Fatalf("missing changes: %+v", changes)
	}
}

func TestDiffDropTableAndColumn(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "users", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "email", SQLType: "text", Nullable: false}}},
		{Name: "old", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "users", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	hasDropTable := false
	hasDropCol := false
	for _, c := range changes {
		if c.Type == DropTable && c.Table == "old" {
			hasDropTable = true
		}
		if c.Type == DropColumn && c.OldName == "email" {
			hasDropCol = true
		}
	}
	if !hasDropTable || !hasDropCol {
		t.Fatalf("missing: %+v", changes)
	}
}

func TestDiffTypeChange(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "int", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	changes, _ := base.Diff(other)
	found := false
	for _, c := range changes {
		if c.Type == AlterColumnType && c.SQLType == "bigint" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected alter type: %+v", changes)
	}
}

func TestDiffDialectMismatch(t *testing.T) {
	a := Schema{Dialect: "postgresql"}
	b := Schema{Dialect: "mysql"}
	if _, err := a.Diff(b); err == nil {
		t.Fatal("expected error")
	}
}

func TestDiffAddColumnOnly(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "newcol", SQLType: "text", Nullable: true}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	hasAddCol := false
	for _, c := range changes {
		if c.Type == AddColumn && c.NewName == "newcol" {
			hasAddCol = true
		}
	}
	if !hasAddCol {
		t.Fatalf("expected add column: %+v", changes)
	}
}

func TestDiffDropColumnOnly(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "oldcol", SQLType: "text", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	hasDropCol := false
	for _, c := range changes {
		if c.Type == DropColumn && c.OldName == "oldcol" {
			hasDropCol = true
		}
	}
	if !hasDropCol {
		t.Fatalf("expected drop column: %+v", changes)
	}
}

func TestDiffAddAndDropSameTable(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "a", SQLType: "int", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "b", SQLType: "text", Nullable: true}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	hasAddCol := false
	hasDropCol := false
	for _, c := range changes {
		if c.Type == AddColumn && c.NewName == "b" {
			hasAddCol = true
		}
		if c.Type == DropColumn && c.OldName == "a" {
			hasDropCol = true
		}
	}
	if !hasAddCol || !hasDropCol {
		t.Fatalf("missing: %+v", changes)
	}
}

func TestDiffMultipleColumnChanges(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{
			{Name: "id", SQLType: "bigint", Nullable: false},
			{Name: "a", SQLType: "int", Nullable: false},
			{Name: "b", SQLType: "text", Nullable: true},
		}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{
			{Name: "id", SQLType: "bigint", Nullable: false},
			{Name: "a", SQLType: "bigint", Nullable: true},
			{Name: "c", SQLType: "boolean", Nullable: false},
		}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	hasAlterType := false
	hasModifyNull := false
	hasAddCol := false
	for _, c := range changes {
		if c.Type == AlterColumnType && c.SQLType == "bigint" {
			hasAlterType = true
		}
		if c.Type == ModifyNullability {
			hasModifyNull = true
		}
		if c.Type == AddColumn && c.NewName == "c" {
			hasAddCol = true
		}
	}
	if !hasAlterType || !hasModifyNull || !hasAddCol {
		t.Fatalf("missing: %+v", changes)
	}
}

func TestDiffEmptyTables(t *testing.T) {
	// Both tables have no columns
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("expected no changes: %+v", changes)
	}
}

func TestDiffBaseTableEmpty(t *testing.T) {
	// base table has no columns, other table has columns
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{{Name: "t"}}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{{Name: "t", Columns: []Column{{Name: "c", SQLType: "int", Nullable: false}}}}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	hasAddCol := false
	for _, c := range changes {
		if c.Type == AddColumn && c.NewName == "c" {
			hasAddCol = true
		}
	}
	if !hasAddCol {
		t.Fatalf("expected add column: %+v", changes)
	}
}

func TestDiffOtherTableEmpty(t *testing.T) {
	// base table has columns, other table has no columns
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{{Name: "t", Columns: []Column{{Name: "c", SQLType: "int", Nullable: false}}}}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{{Name: "t"}}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	hasDropCol := false
	for _, c := range changes {
		if c.Type == DropColumn && c.OldName == "c" {
			hasDropCol = true
		}
	}
	if !hasDropCol {
		t.Fatalf("expected drop column: %+v", changes)
	}
}

func TestDiffRenames(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{
			{Name: "id", SQLType: "bigint", Nullable: false},
			{Name: "a", SQLType: "int", Nullable: false},
		}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{
			{Name: "id", SQLType: "bigint", Nullable: false},
			{Name: "b", SQLType: "int", Nullable: false},
			{Name: "c", SQLType: "text", Nullable: true},
		}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	// a -> b is an unambiguous same-shape rename; c is a plain addition.
	want := []Change{
		{Type: RenameColumn, NS: "public", Table: "t", OldName: "a", NewName: "b"},
		{Type: AddColumn, NS: "public", Table: "t", NewName: "c", SQLType: "text"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

func TestDiffRenameRequiresSameShape(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "a", SQLType: "int", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "b", SQLType: "bigint", Nullable: false}}},
	}}}
	changes, _ := base.Diff(other)
	for _, c := range changes {
		if c.Type == RenameColumn {
			t.Fatalf("type change must not be reported as rename: %+v", changes)
		}
	}
	if len(changes) != 2 {
		t.Fatalf("want DropColumn+AddColumn, got %+v", changes)
	}
}

func TestDiffAmbiguousRenameFallsBack(t *testing.T) {
	// Two removed and two added columns of identical shape: the pairing is
	// ambiguous, so nothing may be reported as a rename.
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{
			{Name: "a", SQLType: "int", Nullable: false},
			{Name: "b", SQLType: "int", Nullable: false},
		}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{
			{Name: "x", SQLType: "int", Nullable: false},
			{Name: "y", SQLType: "int", Nullable: false},
		}},
	}}}
	changes, _ := base.Diff(other)
	for _, c := range changes {
		if c.Type == RenameColumn {
			t.Fatalf("ambiguous pairing must not be reported as rename: %+v", changes)
		}
	}
	if len(changes) != 4 {
		t.Fatalf("want 2 DropColumn + 2 AddColumn, got %+v", changes)
	}
}

func TestDiffNamespaceQualified(t *testing.T) {
	// Reordered namespaces with identical content produce no changes.
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{
		{Name: "public", Tables: []Table{{Name: "t1", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
		{Name: "sales", Tables: []Table{{Name: "t2", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
	}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{
		{Name: "sales", Tables: []Table{{Name: "t2", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
		{Name: "public", Tables: []Table{{Name: "t1", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
	}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 0 {
		t.Fatalf("reordered namespaces must diff clean, got %+v", changes)
	}

	// The same table name in two namespaces: only the changed one reports.
	same := Schema{Dialect: "postgresql"}
	same.Names = []Namespace{
		{Name: "public", Tables: []Table{{Name: "users", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
		{Name: "sales", Tables: []Table{{Name: "users", Columns: []Column{{Name: "name", SQLType: "text", Nullable: true}}}}},
	}
	grown := Schema{Dialect: "postgresql"}
	grown.Names = []Namespace{
		{Name: "public", Tables: []Table{{Name: "users", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "email", SQLType: "text", Nullable: true}}}}},
		{Name: "sales", Tables: []Table{{Name: "users", Columns: []Column{{Name: "name", SQLType: "text", Nullable: true}}}}},
	}
	changes, err = same.Diff(grown)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{Type: AddColumn, NS: "public", Table: "users", NewName: "email", SQLType: "text"}}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}

	// A table moved between namespaces is DropTable + AddTable, not a no-op.
	singleNS := Schema{Dialect: "postgresql"}
	singleNS.Names = []Namespace{{Name: "public", Tables: []Table{{Name: "t1", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}}}
	moved := Schema{Dialect: "postgresql"}
	moved.Names = []Namespace{{Name: "sales", Tables: []Table{{Name: "t1", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}}}
	changes, err = singleNS.Diff(moved)
	if err != nil {
		t.Fatal(err)
	}
	want = []Change{
		{Type: AddTable, NS: "sales", Table: "t1"},
		{Type: DropTable, NS: "public", Table: "t1"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

func TestDiffShorterOtherNoPanic(t *testing.T) {
	// Regression: a base namespace missing from `other` used to panic with an
	// index-out-of-range; its tables must be reported as dropped instead.
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{
		{Name: "public", Tables: []Table{{Name: "t1", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
		{Name: "sales", Tables: []Table{{Name: "t2", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
	}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{
		{Name: "sales", Tables: []Table{{Name: "t2", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}}}},
	}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{{Type: DropTable, NS: "public", Table: "t1"}}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

func TestDiffPrimaryKeyChange(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", PrimaryKey: []string{"id"}, Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Type: AddConstraint, NS: "public", Table: "t", ConstraintType: "primary key"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

func TestDiffUniqueConstraintChange(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Unique: [][]string{{"email"}}, Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Type: DropConstraint, NS: "public", Table: "t", ConstraintType: "unique"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

func TestDiffForeignKeyActionChange(t *testing.T) {
	baseFK := []ForeignKey{{Columns: []string{"user_id"}, RefTable: "users", RefColumns: []string{"id"}, OnDelete: "cascade"}}
	otherFK := []ForeignKey{{Columns: []string{"user_id"}, RefTable: "users", RefColumns: []string{"id"}, OnDelete: "set null"}}
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "orders", ForeignKeys: baseFK, Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "user_id", SQLType: "bigint", Nullable: false}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "orders", ForeignKeys: otherFK, Columns: []Column{{Name: "id", SQLType: "bigint", Nullable: false}, {Name: "user_id", SQLType: "bigint", Nullable: false}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Type: DropConstraint, NS: "public", Table: "orders", ConstraintType: "foreign key"},
		{Type: AddConstraint, NS: "public", Table: "orders", ConstraintType: "foreign key"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

func TestDiffCheckConstraintChange(t *testing.T) {
	base := Schema{Dialect: "postgresql"}
	base.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Columns: []Column{{Name: "age", SQLType: "integer", Nullable: true}}},
	}}}
	other := Schema{Dialect: "postgresql"}
	other.Names = []Namespace{{Name: "public", Tables: []Table{
		{Name: "t", Checks: []string{"(age >= 0)"}, Columns: []Column{{Name: "age", SQLType: "integer", Nullable: true}}},
	}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	want := []Change{
		{Type: AddConstraint, NS: "public", Table: "t", ConstraintType: "check"},
	}
	if !reflect.DeepEqual(changes, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

func TestDiffIdenticalConstraintsNoPhantom(t *testing.T) {
	// Identical logical constraints under different auto-generated names must
	// produce no constraint changes (Option A is name-insensitive).
	table := func() Table {
		return Table{
			Name:       "t",
			PrimaryKey: []string{"id"},
			Unique:     [][]string{{"email"}},
			Checks:     []string{"(age >= 0)"},
			ForeignKeys: []ForeignKey{
				{Columns: []string{"user_id"}, RefTable: "users", RefColumns: []string{"id"}, OnDelete: "cascade"},
			},
			Columns: []Column{
				{Name: "id", SQLType: "bigint", Nullable: false},
				{Name: "email", SQLType: "text", Nullable: false},
				{Name: "user_id", SQLType: "bigint", Nullable: false},
			},
		}
	}
	base := Schema{Dialect: "postgresql", Names: []Namespace{{Name: "public", Tables: []Table{table()}}}}
	other := Schema{Dialect: "postgresql", Names: []Namespace{{Name: "public", Tables: []Table{table()}}}}
	changes, err := base.Diff(other)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range changes {
		if c.Type == AddConstraint || c.Type == DropConstraint {
			t.Fatalf("identical constraints must not change: %+v", changes)
		}
	}
}
