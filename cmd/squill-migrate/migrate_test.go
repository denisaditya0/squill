package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	schemaModel "github.com/denisaditya0/squill/schema"
)

func TestGenerateValidateAndWriteMigrations(t *testing.T) {
	tool, err := NewSchemaMigrationTool("postgresql", "mysql", t.TempDir())
	if err != nil {
		t.Fatalf("NewSchemaMigrationTool: %v", err)
	}

	s := schemaModel.Schema{
		Dialect: "postgresql",
		Names: []schemaModel.Namespace{{
			Name: "public",
			Tables: []schemaModel.Table{
				{
					Name:       "users",
					PrimaryKey: []string{"id"},
					Columns: []schemaModel.Column{
						{Name: "id", SQLType: "bigint", Nullable: false, Identity: true},
						{Name: "email", SQLType: "text", Nullable: false},
						{Name: "age", SQLType: "integer", Nullable: true, Default: "0"},
					},
				},
				{
					Name:       "posts",
					PrimaryKey: []string{"id"},
					Columns: []schemaModel.Column{
						{Name: "id", SQLType: "bigint", Nullable: false, Identity: true},
						{Name: "user_id", SQLType: "bigint", Nullable: false},
					},
					ForeignKeys: []schemaModel.ForeignKey{{Columns: []string{"user_id"}, RefTable: "users", RefColumns: []string{"id"}, OnDelete: "cascade"}},
				},
			},
		}},
	}

	gen := NewDDLGenerator(tool.targetDialect)
	migrations, err := gen.GenerateDDL(s)
	if err != nil {
		t.Fatalf("GenerateDDL: %v", err)
	}
	if len(migrations) != 2 {
		t.Fatalf("expected 2 migrations, got %d", len(migrations))
	}
	if !strings.Contains(migrations[0].Up, "CREATE TABLE") || !strings.Contains(migrations[0].Down, "DROP TABLE") {
		t.Fatalf("unexpected migration: %+v", migrations[0])
	}

	mgr := NewMigrationManager(tool.outputDir)
	if err := mgr.ValidateMigrations(migrations); err != nil {
		t.Fatalf("ValidateMigrations: %v", err)
	}
	if err := tool.WriteMigrations(migrations); err != nil {
		t.Fatalf("WriteMigrations: %v", err)
	}
	up := filepath.Join(tool.outputDir, "mysql", "001_create_users.up.sql")
	if _, err := os.Stat(up); err != nil {
		t.Fatalf("expected migration file: %v", err)
	}
	if err := mgr.CreateMigrationManifest("postgresql", "mysql", migrations); err != nil {
		t.Fatalf("CreateMigrationManifest: %v", err)
	}
	if err := mgr.GenerateMigrationReport("postgresql", "mysql", migrations); err != nil {
		t.Fatalf("GenerateMigrationReport: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tool.outputDir, "migrations.json")); err != nil {
		t.Fatalf("expected manifest: %v", err)
	}
}

func TestManagementHooks(t *testing.T) {
	mgr := NewMigrationManager(t.TempDir())

	// Test 1: GetMigrationHistory on empty manifest should return empty
	hist, err := mgr.GetMigrationHistory("mysql")
	if err != nil || len(hist) != 0 {
		t.Fatalf("expected empty history for new manifest, got: %v %v", hist, err)
	}

	// Test 2: Create migration manifest with one migration
	if err := mgr.ValidateMigrations([]Migration{{Version: 1, Name: "create_users", Up: "CREATE TABLE users ...", Down: "DROP TABLE users"}}); err != nil {
		t.Fatalf("ValidateMigrations: %v", err)
	}

	// Test 3: GetMigrationHistory should still be empty (no applied entries yet)
	hist, err = mgr.GetMigrationHistory("mysql")
	if err != nil || len(hist) != 0 {
		t.Fatalf("expected empty history after validation, got: %v %v", hist, err)
	}

	// Test 4: MarkMigrationApplied should work
	if err := mgr.MarkMigrationApplied(MigrationManifestEntry{Name: "create_users", Version: 1}); err != nil {
		t.Fatalf("MarkMigrationApplied: %v", err)
	}

	// Test 5: GetMigrationHistory should now find the applied entry
	hist, err = mgr.GetMigrationHistory("mysql")
	if err != nil || len(hist) != 1 || hist[0].Name != "create_users" {
		t.Fatalf("expected applied migration in history, got: %v %v", hist, err)
	}

	// Test 6: Marking the same migration again should not fail
	if err := mgr.MarkMigrationApplied(MigrationManifestEntry{Name: "create_users", Version: 1}); err != nil {
		t.Fatalf("MarkMigrationApplied (re-apply): %v", err)
	}

	// Test 7: GetMigrationHistory should still find the entry
	hist, err = mgr.GetMigrationHistory("mysql")
	if err != nil || len(hist) != 1 || hist[0].Name != "create_users" {
		t.Fatalf("expected still applied after re-apply, got: %v %v", hist, err)
	}
}

func TestParseDialectAll(t *testing.T) {
	for _, name := range []string{"postgresql", "mysql", "sqlite", "oracle12", "oracle11"} {
		if _, err := parseDialect(name); err != nil {
			t.Fatalf("parseDialect(%s): %v", name, err)
		}
	}
	if _, err := NewSchemaMigrationTool("bad", "mysql", t.TempDir()); err == nil {
		t.Fatal("expected source dialect error")
	}
	if _, err := NewSchemaMigrationTool("postgresql", "bad", t.TempDir()); err == nil {
		t.Fatal("expected target dialect error")
	}
}

func TestGenerateDDLMultiDialect(t *testing.T) {
	s := schemaModel.Schema{Dialect: "postgresql", Names: []schemaModel.Namespace{{Name: "public", Tables: []schemaModel.Table{{
		Name: "things", PrimaryKey: []string{"id"},
		Columns: []schemaModel.Column{
			{Name: "id", SQLType: "bigint", Nullable: false, Identity: true},
			{Name: "name", SQLType: "text", Nullable: false},
			{Name: "amount", SQLType: "integer", Nullable: true},
			{Name: "flag", SQLType: "boolean", Nullable: false, Default: "false"},
		},
	}}}}}
	for _, dialect := range []string{"postgresql", "mysql", "sqlite", "oracle12"} {
		tool, err := NewSchemaMigrationTool("postgresql", dialect, t.TempDir())
		if err != nil {
			t.Fatalf("tool %s: %v", dialect, err)
		}
		gen := NewDDLGenerator(tool.targetDialect)
		migs, err := gen.GenerateDDL(s)
		if err != nil {
			t.Fatalf("generate %s: %v", dialect, err)
		}
		if len(migs) != 1 {
			t.Fatalf("expected 1 migration for %s", dialect)
		}
	}
}
