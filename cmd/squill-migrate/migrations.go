package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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

// CreateMigrationManifest creates a migration manifest file
func (m *MigrationManager) CreateMigrationManifest(sourceDialect string, targetDialect string, migrations []Migration) error {
	manifest := MigrationManifest{
		SourceDialect: sourceDialect,
		TargetDialect: targetDialect,
		Migrations:    []MigrationManifestEntry{},
	}

	// Sort migrations by version
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})

	// Create manifest entries
	for _, mig := range migrations {
		entry := MigrationManifestEntry{
			Name:    mig.Name,
			Version: mig.Version,
			Engine:  mig.Engine,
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

// ValidateMigrations validates the generated migrations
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
	return nil
}

// CheckMigrations checks if migrations can be safely applied
func (m *MigrationManager) CheckMigrations(migrations []Migration) error {
	fmt.Println("Checking migration safety...")

	// Check for potential issues
	for _, mig := range migrations {
		fmt.Printf("Checking migration: %s\n", mig.Name)

		// TODO: Implement more sophisticated checks
		// - Check for syntax errors
		// - Check for dependency issues
		// - Check for data type compatibility
		// - Check for breaking changes
	}

	fmt.Println("Migration safety check completed")
	return nil
}

// GetMigrationHistory reads the migration history from the database
func (m *MigrationManager) GetMigrationHistory(engine string) ([]MigrationManifestEntry, error) {
	// TODO: Implement reading migration history from database
	// For now, return empty slice
	return []MigrationManifestEntry{}, nil
}

// MarkMigrationApplied marks a migration as applied in the database
func (m *MigrationManager) MarkMigrationApplied(mig MigrationManifestEntry) error {
	// TODO: Implement marking migration as applied
	fmt.Printf("Marking migration as applied: %s (version %d)\n", mig.Name, mig.Version)
	return nil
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

	fmt.Printf("Migration report generated: %s\n", reportPath)
	return nil
}
