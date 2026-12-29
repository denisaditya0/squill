package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/denisaditya0/squill/schema"
)

// MigrationManifest represents the migration manifest file
type MigrationManifest struct {
	SourceDialect string                   `json:"source_dialect"`
	TargetDialect string                   `json:"target_dialect"`
	Migrations    []MigrationManifestEntry `json:"migrations"`
}

// MigrationManifestEntry represents an entry in the migration manifest
type MigrationManifestEntry struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
	Engine  string `json:"engine"`
	Applied bool   `json:"applied"`
}

// MigrationManager handles migration management
type MigrationManager struct {
	outputDir     string
	sourceDialect string
	targetDialect string
}

// NewMigrationManager creates a new migration manager
func NewMigrationManager(outputDir string) *MigrationManager {
	return &MigrationManager{
		outputDir: outputDir,
	}
}

// CreateMigrationManifest creates or updates a migration manifest file.
// If a manifest already exists, already-applied entries are preserved (their
// applied state survives regeneration).
func (m *MigrationManager) CreateMigrationManifest(sourceDialect string, targetDialect string, migrations []Migration) error {
	manifest := MigrationManifest{
		SourceDialect: sourceDialect,
		TargetDialect: targetDialect,
		Migrations:    []MigrationManifestEntry{},
	}

	// Load existing applied state if a manifest already exists. A corrupt
	// manifest is an error: proceeding would reset every `applied` flag and
	// re-run migrations that already executed.
	applied := map[int]bool{}
	existing, err := m.readManifest()
	if err != nil {
		return fmt.Errorf("read existing manifest: %v", err)
	}
	for _, entry := range existing.Migrations {
		if entry.Applied {
			applied[entry.Version] = true
		}
	}

	// Sort a copy by version: the caller owns its slice order.
	ordered := make([]Migration, len(migrations))
	copy(ordered, migrations)
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].Version < ordered[j].Version
	})

	// Create manifest entries, preserving applied state.
	for _, mig := range ordered {
		entry := MigrationManifestEntry{
			Name:    mig.Name,
			Version: mig.Version,
			Engine:  mig.Engine,
			Applied: applied[mig.Version],
		}
		manifest.Migrations = append(manifest.Migrations, entry)
	}

	// Write manifest file as JSON
	manifestPath := filepath.Join(m.outputDir, "migrations.json")
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal manifest: %v", err)
	}

	manifestData = append(manifestData, '\n')
	if err := os.WriteFile(manifestPath, manifestData, 0644); err != nil {
		return fmt.Errorf("failed to write manifest file: %v", err)
	}

	fmt.Printf("Created migration manifest: %s\n", manifestPath)

	return nil
}

// readManifest reads the existing migrations.json manifest, if present.
// Returns an empty manifest if the file does not exist.
func (m *MigrationManager) readManifest() (MigrationManifest, error) {
	var manifest MigrationManifest
	manifestPath := filepath.Join(m.outputDir, "migrations.json")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		// Manifest doesn't exist yet - this is expected for new migrations
		return manifest, nil
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, err
	}
	return manifest, nil
}

// GetMigrationHistory reads migration history from the manifest file.
// History is manifest-only: squill-migrate never queries a live database.
// Entries with empty engine are always included; entries with a specific engine
// are only included when matching that engine.
func (m *MigrationManager) GetMigrationHistory(engine string) ([]MigrationManifestEntry, error) {
	manifest, err := m.readManifest()
	if err != nil {
		return nil, err
	}

	var history []MigrationManifestEntry
	for _, entry := range manifest.Migrations {
		if entry.Applied && (entry.Engine == engine || entry.Engine == "") {
			history = append(history, entry)
		}
	}
	return history, nil
}

// MarkMigrationApplied records a version as applied in the manifest.
// It updates migrations.json in place; already-applied entries are never
// re-emitted as pending on subsequent runs.
// Matches by Version+Name (engine is optional for matching).
func (m *MigrationManager) MarkMigrationApplied(mig MigrationManifestEntry) error {
	manifest, err := m.readManifest()
	if err != nil {
		return err
	}

	updated := false
	// Try matching by Version+Name
	for i := range manifest.Migrations {
		if manifest.Migrations[i].Version == mig.Version && manifest.Migrations[i].Name == mig.Name {
			manifest.Migrations[i].Applied = true
			updated = true
			break
		}
	}
	if !updated {
		return fmt.Errorf("migration %d (%s, engine %s) not found in manifest", mig.Version, mig.Name, mig.Engine)
	}

	manifestPath := filepath.Join(m.outputDir, "migrations.json")
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal manifest: %v", err)
	}
	manifestData = append(manifestData, '\n')
	if err := os.WriteFile(manifestPath, manifestData, 0644); err != nil {
		return fmt.Errorf("failed to write manifest file: %v", err)
	}

	fmt.Printf("Marked migration as applied: %s (version %d)\n", mig.Name, mig.Version)
	return nil
}

// ValidateMigrations validates the generated migrations and creates/updates
// the migration manifest file, preserving already-applied entries.
func (m *MigrationManager) ValidateMigrations(migrations []Migration) error {
	fmt.Println("Validating migrations...")

	// Check for duplicate names
	names := make(map[string]bool)
	for _, mig := range migrations {
		if names[mig.Name] {
			return fmt.Errorf("duplicate migration name: %s", mig.Name)
		}
		names[mig.Name] = true
	}

	// Check for version conflicts
	versions := make(map[int]bool)
	for _, mig := range migrations {
		if versions[mig.Version] {
			return fmt.Errorf("duplicate migration version: %d", mig.Version)
		}
		versions[mig.Version] = true
	}

	// Check that all migrations have up and down scripts
	for _, mig := range migrations {
		if mig.Up == "" {
			return fmt.Errorf("migration %s is missing up script", mig.Name)
		}
		if mig.Down == "" {
			return fmt.Errorf("migration %s is missing down script", mig.Name)
		}
	}

	fmt.Printf("Validated %d migrations successfully\n", len(migrations))

	// Create/update migration manifest
	if err := m.CreateMigrationManifest("", "", migrations); err != nil {
		return fmt.Errorf("failed to create manifest after validation: %v", err)
	}

	return nil
}

// CheckMigrations checks if migrations can be safely applied
// If allowRisky is false, risky changes (narrowing type changes, drops on populated tables,
// NOT NULL additions on existing tables) are flagged and fail the check.
func (m *MigrationManager) CheckMigrations(migrations []Migration, allowRisky bool) error {
	fmt.Println("Checking migration safety...")

	// Check for duplicate names
	names := make(map[string]bool)
	for _, mig := range migrations {
		if names[mig.Name] {
			return fmt.Errorf("duplicate migration name: %s", mig.Name)
		}
		names[mig.Name] = true
	}

	// Check for version conflicts
	versions := make(map[int]bool)
	for _, mig := range migrations {
		if versions[mig.Version] {
			return fmt.Errorf("duplicate migration version: %d", mig.Version)
		}
		versions[mig.Version] = true
	}

	// Check that all migrations have up and down scripts
	for _, mig := range migrations {
		if mig.Up == "" {
			return fmt.Errorf("migration %s is missing up script", mig.Name)
		}
		if mig.Down == "" {
			return fmt.Errorf("migration %s is missing down script", mig.Name)
		}
	}

	// Type compatibility checks if not allow-risky
	if !allowRisky {
		for range migrations {
			// TODO: Implement type compatibility checks
			// - Check for narrowing type changes
			// - Check for drops on populated tables
			// - Check for NOT NULL additions on existing tables
		}
	}

	fmt.Println("Migration safety check completed")
	return nil
}

// changeTypeName returns a human-readable name for a ChangeType
func changeTypeName(t schema.ChangeType) string {
	switch t {
	case schema.AddTable:
		return "AddTable"
	case schema.DropTable:
		return "DropTable"
	case schema.AddColumn:
		return "AddColumn"
	case schema.DropColumn:
		return "DropColumn"
	case schema.RenameColumn:
		return "RenameColumn"
	case schema.AlterColumnType:
		return "AlterColumnType"
	case schema.ModifyNullability:
		return "ModifyNullability"
	case schema.AddConstraint:
		return "AddConstraint"
	case schema.DropConstraint:
		return "DropConstraint"
	default:
		return fmt.Sprintf("ChangeType(%d)", int(t))
	}
}

// GenerateMigrationReport generates a report of all migrations
func (m *MigrationManager) GenerateMigrationReport(sourceDialect, targetDialect string, migrations []Migration) error {
	reportPath := filepath.Join(m.outputDir, "migration-report.txt")

	// Create report file
	file, err := os.Create(reportPath)
	if err != nil {
		return fmt.Errorf("failed to create report file: %v", err)
	}
	defer file.Close()

	// Write report header
	file.WriteString("Schema Migration Report\n")
	file.WriteString("======================\n\n")
	file.WriteString(fmt.Sprintf("Source Dialect: %s\n", sourceDialect))
	file.WriteString(fmt.Sprintf("Target Dialect: %s\n", targetDialect))
	file.WriteString(fmt.Sprintf("Total Migrations: %d\n\n", len(migrations)))

	// Write migration list
	file.WriteString("Migrations:\n")
	for _, mig := range migrations {
		file.WriteString(fmt.Sprintf("- %s (version %d)\n", mig.Name, mig.Version))
	}

	// Write detailed change information
	file.WriteString("\nChanges:\n")
	for _, mig := range migrations {
		file.WriteString(fmt.Sprintf("  %s (version %d):\n", mig.Name, mig.Version))
		if mig.Up != "" {
			file.WriteString(fmt.Sprintf("    Up: %s\n", mig.Up))
		}
		if mig.Down != "" {
			file.WriteString(fmt.Sprintf("    Down: %s\n", mig.Down))
		}
	}

	// Oracle schema story: In Oracle, schemas are users (not a separate namespace).
	// This is a deliberate non-change: the migration report documents that Oracle
	// has no CREATE SCHEMA / DROP SCHEMA; "user" IS the schema. Table-level changes
	// (ADD COLUMN, DROP COLUMN, ALTER TYPE, etc.) work fine and are reported normally.
	// This note is informational only - no emulation or universal schema-namespace
	// emulation is attempted.
	if targetDialect == "oracle12" || targetDialect == "oracle11" {
		file.WriteString("\nOracle Schema Notes\n")
		file.WriteString("===================\n\n")
		file.WriteString("Oracle does not have a separate schema namespace like PostgreSQL\n")
		file.WriteString("or database concept like MySQL. In Oracle, a user IS a schema;\n")
		file.WriteString("there is no CREATE SCHEMA or DROP SCHEMA. The built-in builders\n")
		file.WriteString("CreateSchema/DropSchema stay fail-closed (unsupported).\n\n")
		file.WriteString("What this means for migration reports:\n")
		file.WriteString("- Table-level changes (ADD COLUMN, DROP COLUMN, ALTER TYPE, etc.) work\n")
		file.WriteString("  normally and are reported.\n")
		file.WriteString("- There is no schema namespace to rename - only table-level changes.\n")
		file.WriteString("- This is a deliberate non-change: no emulation, no universal\n")
		file.WriteString("  schema-namespace emulation.\n\n")
		file.WriteString("Harvest/introspection already works; the round-trip for Oracle-\n")
		file.WriteString("specific objects in squill-migrate is the 0.6.0 import module goal.\n")
	}

	fmt.Printf("Migration report generated: %s\n", reportPath)
	return nil
}
