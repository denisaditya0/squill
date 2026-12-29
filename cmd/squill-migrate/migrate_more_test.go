package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	schemaModel "github.com/denisaditya0/squill/schema"
)

func migTable(name string, cols ...schemaModel.Column) schemaModel.Table {
	return schemaModel.Table{Name: name, PrimaryKey: []string{cols[0].Name}, Columns: cols}
}

func migSchema(dialect string, tables ...schemaModel.Table) schemaModel.Schema {
	return schemaModel.Schema{Dialect: dialect, Names: []schemaModel.Namespace{{Name: "public", Tables: tables}}}
}

func TestGenerateDDLValidationErrors(t *testing.T) {
	gen := NewDDLGenerator(squill.Postgres)

	// Invalid schema (missing dialect) fails closed.
	if _, err := gen.GenerateDDL(migSchema("")); err == nil || !strings.Contains(err.Error(), "invalid schema") {
		t.Errorf("GenerateDDL invalid schema error = %v", err)
	}

	// Unknown source type fails closed.
	s := migSchema("postgresql", migTable("t", schemaModel.Column{Name: "id", SQLType: "WEIRDTYPE"}))
	if _, err := gen.GenerateDDL(s); err == nil || !strings.Contains(err.Error(), "cannot map source type") {
		t.Errorf("GenerateDDL unknown type error = %v", err)
	}
}

func TestGenerateDDLTypeCoverage(t *testing.T) {
	gen := NewDDLGenerator(squill.Postgres)
	s := migSchema("postgresql", migTable("types",
		schemaModel.Column{Name: "a", SQLType: "SMALLINT"},
		schemaModel.Column{Name: "b", SQLType: "CHAR(10)"},
		schemaModel.Column{Name: "c", SQLType: "DECIMAL"},
		schemaModel.Column{Name: "d", SQLType: "DATE"},
		schemaModel.Column{Name: "e", SQLType: "FLOAT"},
		schemaModel.Column{Name: "f", SQLType: "BYTEA"},
	))
	migs, err := gen.GenerateDDL(s)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if len(migs) != 1 || !strings.Contains(migs[0].Up, "SMALLINT") {
		t.Errorf("unexpected migrations: %+v", migs)
	}
}

func TestGenerateDDLForeignKeyActions(t *testing.T) {
	gen := NewDDLGenerator(squill.Postgres)
	table := migTable("child",
		schemaModel.Column{Name: "id", SQLType: "bigint"},
		schemaModel.Column{Name: "a", SQLType: "bigint"},
		schemaModel.Column{Name: "b", SQLType: "bigint"},
		schemaModel.Column{Name: "c", SQLType: "bigint"},
		schemaModel.Column{Name: "d", SQLType: "bigint"},
		schemaModel.Column{Name: "e", SQLType: "bigint"},
	)
	table.ForeignKeys = []schemaModel.ForeignKey{
		{Columns: []string{"a"}, RefTable: "p", OnDelete: "cascade"},
		{Columns: []string{"b"}, RefTable: "p", OnDelete: "restrict"},
		{Columns: []string{"c"}, RefTable: "p", OnDelete: "no action"},
		{Columns: []string{"d"}, RefTable: "p", OnDelete: "set null"},
		{Columns: []string{"e"}, RefTable: "p", OnDelete: "set default"},
	}
	migs, err := gen.GenerateDDL(migSchema("postgresql", table))
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	for _, want := range []string{"ON DELETE CASCADE", "ON DELETE RESTRICT", "ON DELETE NO ACTION", "ON DELETE SET NULL", "ON DELETE SET DEFAULT"} {
		if !strings.Contains(migs[0].Up, want) {
			t.Errorf("up missing %q:\n%s", want, migs[0].Up)
		}
	}

	// A non-standard action fails closed (values come from schema documents).
	table.ForeignKeys = []schemaModel.ForeignKey{{Columns: []string{"a"}, RefTable: "p", OnDelete: "BOGUS"}}
	if _, err := gen.GenerateDDL(migSchema("postgresql", table)); err == nil || !strings.Contains(err.Error(), "unsupported ON DELETE action") {
		t.Errorf("GenerateDDL bogus action error = %v", err)
	}
}

func TestGenerateDDLSQLiteIdentityWithDefault(t *testing.T) {
	gen := NewDDLGenerator(squill.SQLite)
	s := migSchema("sqlite", migTable("t",
		schemaModel.Column{Name: "id", SQLType: "integer", Identity: true, Default: "0"},
	))
	if _, err := gen.GenerateDDL(s); err == nil || !strings.Contains(err.Error(), "cannot also have a DEFAULT") {
		t.Errorf("GenerateDDL identity+default error = %v", err)
	}
}

func TestCreateMigrationManifestPreservesApplied(t *testing.T) {
	mgr := NewMigrationManager(t.TempDir())
	migs := []Migration{
		{Version: 2, Name: "add_posts", Up: "CREATE TABLE posts ...", Down: "DROP TABLE posts"},
		{Version: 1, Name: "create_users", Up: "CREATE TABLE users ...", Down: "DROP TABLE users"},
	}
	if err := mgr.ValidateMigrations(migs); err != nil {
		t.Fatalf("ValidateMigrations: %v", err)
	}
	if err := mgr.MarkMigrationApplied(MigrationManifestEntry{Name: "create_users", Version: 1}); err != nil {
		t.Fatalf("MarkMigrationApplied: %v", err)
	}

	// Regenerating the manifest must keep version 1 applied.
	if err := mgr.CreateMigrationManifest("postgresql", "mysql", migs); err != nil {
		t.Fatalf("CreateMigrationManifest: %v", err)
	}
	hist, err := mgr.GetMigrationHistory("mysql")
	if err != nil {
		t.Fatalf("GetMigrationHistory: %v", err)
	}
	if len(hist) != 1 || hist[0].Name != "create_users" || !hist[0].Applied {
		t.Fatalf("history = %+v, want only create_users applied", hist)
	}
}

func TestCorruptManifestFailsClosed(t *testing.T) {
	dir := t.TempDir()
	mgr := NewMigrationManager(dir)
	if err := os.WriteFile(filepath.Join(dir, "migrations.json"), []byte("{not json"), 0644); err != nil {
		t.Fatalf("write corrupt manifest: %v", err)
	}
	if _, err := mgr.GetMigrationHistory("mysql"); err == nil {
		t.Error("GetMigrationHistory: expected error for corrupt manifest")
	}
	// Regenerating over a corrupt manifest must fail too: proceeding would
	// silently reset every applied flag and re-run executed migrations.
	err := mgr.CreateMigrationManifest("postgresql", "mysql", []Migration{
		{Version: 1, Name: "create_users", Up: "u", Down: "d", Engine: "mysql"},
	})
	if err == nil || !strings.Contains(err.Error(), "read existing manifest") {
		t.Errorf("CreateMigrationManifest corrupt manifest error = %v", err)
	}
	if err := mgr.MarkMigrationApplied(MigrationManifestEntry{Name: "x", Version: 1}); err == nil {
		t.Error("MarkMigrationApplied: expected error for corrupt manifest")
	}
}

func TestCreateMigrationManifestKeepsCallerOrder(t *testing.T) {
	dir := t.TempDir()
	mgr := NewMigrationManager(dir)
	migs := []Migration{
		{Version: 2, Name: "add_posts", Up: "u2", Down: "d2", Engine: "mysql"},
		{Version: 1, Name: "create_users", Up: "u1", Down: "d1", Engine: "mysql"},
	}
	if err := mgr.CreateMigrationManifest("postgresql", "mysql", migs); err != nil {
		t.Fatalf("CreateMigrationManifest: %v", err)
	}
	// The caller's slice must not be reordered as a side effect.
	if migs[0].Name != "add_posts" || migs[1].Name != "create_users" {
		t.Errorf("caller slice reordered: %+v", migs)
	}
	// The manifest itself is version-ordered; applied state survives.
	if err := mgr.MarkMigrationApplied(MigrationManifestEntry{Name: "create_users", Version: 1}); err != nil {
		t.Fatalf("MarkMigrationApplied: %v", err)
	}
	hist, err := mgr.GetMigrationHistory("mysql")
	if err != nil {
		t.Fatalf("GetMigrationHistory: %v", err)
	}
	if len(hist) != 1 || hist[0].Version != 1 || hist[0].Name != "create_users" {
		t.Fatalf("history = %+v, want only version 1 applied", hist)
	}
}

func TestMarkMigrationAppliedUnknown(t *testing.T) {
	mgr := NewMigrationManager(t.TempDir())
	if err := mgr.ValidateMigrations([]Migration{{Version: 1, Name: "create_users", Up: "u", Down: "d"}}); err != nil {
		t.Fatalf("ValidateMigrations: %v", err)
	}
	err := mgr.MarkMigrationApplied(MigrationManifestEntry{Name: "nope", Version: 9})
	if err == nil || !strings.Contains(err.Error(), "not found in manifest") {
		t.Errorf("MarkMigrationApplied unknown error = %v", err)
	}
}

func TestValidateMigrationsRejects(t *testing.T) {
	cases := []struct {
		name  string
		migs  []Migration
		error string // substring; empty means success
	}{
		{"duplicate name", []Migration{{Version: 1, Name: "a", Up: "u", Down: "d"}, {Version: 2, Name: "a", Up: "u", Down: "d"}}, "duplicate migration name"},
		{"duplicate version", []Migration{{Version: 1, Name: "a", Up: "u", Down: "d"}, {Version: 1, Name: "b", Up: "u", Down: "d"}}, "duplicate migration version"},
		{"missing up", []Migration{{Version: 1, Name: "a", Down: "d"}}, "missing up script"},
		{"missing down", []Migration{{Version: 1, Name: "a", Up: "u"}}, "missing down script"},
		{"valid", []Migration{{Version: 1, Name: "a", Up: "u", Down: "d"}}, ""},
	}
	for _, tc := range cases {
		t.Run("validate/"+tc.name, func(t *testing.T) {
			mgr := NewMigrationManager(t.TempDir())
			err := mgr.ValidateMigrations(tc.migs)
			checkWant(t, err, tc.error)
		})
		t.Run("check/"+tc.name, func(t *testing.T) {
			mgr := NewMigrationManager(t.TempDir())
			err := mgr.CheckMigrations(tc.migs, false)
			checkWant(t, err, tc.error)
		})
	}
}

func checkWant(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want substring %q", err, want)
	}
}

func TestCheckMigrationsAllowRisky(t *testing.T) {
	mgr := NewMigrationManager(t.TempDir())
	migs := []Migration{{Version: 1, Name: "a", Up: "u", Down: "d"}}
	if err := mgr.CheckMigrations(migs, true); err != nil {
		t.Fatalf("CheckMigrations allowRisky: %v", err)
	}
	if err := mgr.CheckMigrations(migs, false); err != nil {
		t.Fatalf("CheckMigrations strict: %v", err)
	}
}

func TestChangeTypeName(t *testing.T) {
	cases := map[schemaModel.ChangeType]string{
		schemaModel.AddTable:          "AddTable",
		schemaModel.DropTable:         "DropTable",
		schemaModel.AddColumn:         "AddColumn",
		schemaModel.DropColumn:        "DropColumn",
		schemaModel.RenameColumn:      "RenameColumn",
		schemaModel.AlterColumnType:   "AlterColumnType",
		schemaModel.ModifyNullability: "ModifyNullability",
		schemaModel.AddConstraint:     "AddConstraint",
		schemaModel.DropConstraint:    "DropConstraint",
		schemaModel.ChangeType(99):    "ChangeType(99)",
	}
	for ct, want := range cases {
		if got := changeTypeName(ct); got != want {
			t.Errorf("changeTypeName(%d) = %q, want %q", int(ct), got, want)
		}
	}
}

func TestMigrationReportOracleNotes(t *testing.T) {
	dir := t.TempDir()
	mgr := NewMigrationManager(dir)
	migs := []Migration{{Version: 1, Name: "create_users", Up: "CREATE TABLE ...", Down: "DROP TABLE ..."}}
	if err := mgr.GenerateMigrationReport("postgresql", "oracle12", migs); err != nil {
		t.Fatalf("GenerateMigrationReport: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "migration-report.txt"))
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	if !strings.Contains(string(data), "Oracle Schema Notes") {
		t.Errorf("report missing Oracle notes:\n%s", data)
	}
}

func TestLoadSchemaErrors(t *testing.T) {
	if _, err := loadSchema(filepath.Join(t.TempDir(), "missing.sql"), "postgresql", ""); err == nil || !strings.Contains(err.Error(), "failed to read DDL file") {
		t.Errorf("loadSchema missing .sql error = %v", err)
	}
	if _, err := loadSchema(filepath.Join(t.TempDir(), "missing.json"), "postgresql", ""); err == nil || !strings.Contains(err.Error(), "failed to read schema file") {
		t.Errorf("loadSchema missing .json error = %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{nope"), 0644); err != nil {
		t.Fatalf("write bad.json: %v", err)
	}
	if _, err := loadSchema(bad, "postgresql", ""); err == nil || !strings.Contains(err.Error(), "parse schema document") {
		t.Errorf("loadSchema bad json error = %v", err)
	}
}

func TestWriteMigrationsOutputDirIsFile(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	tool, err := NewSchemaMigrationTool("postgresql", "mysql", blocker)
	if err != nil {
		t.Fatalf("NewSchemaMigrationTool: %v", err)
	}
	err = tool.WriteMigrations([]Migration{{Version: 1, Name: "a", Up: "u", Down: "d", Engine: "mysql"}})
	if err == nil || !strings.Contains(err.Error(), "failed to create output directory") {
		t.Errorf("WriteMigrations error = %v", err)
	}
}

func TestGenerateDDLMultiTableVersions(t *testing.T) {
	gen := NewDDLGenerator(squill.Postgres)
	s := migSchema("postgresql",
		migTable("a", schemaModel.Column{Name: "id", SQLType: "bigint"}),
		migTable("b", schemaModel.Column{Name: "id", SQLType: "bigint"}),
	)
	migs, err := gen.GenerateDDL(s)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if len(migs) != 2 || migs[0].Version != 1 || migs[1].Version != 2 {
		t.Fatalf("versions = %+v", migs)
	}
	if !reflect.DeepEqual([]string{migs[0].Name, migs[1].Name}, []string{"create_a", "create_b"}) {
		t.Errorf("names = %q %q", migs[0].Name, migs[1].Name)
	}
}
