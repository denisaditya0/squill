package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/denisaditya0/squill"
)

// Migration represents a single migration file
type Migration struct {
	Name    string
	Up      string
	Down    string
	Engine  string
	Version int
}

// SchemaMigrationTool handles the migration generation process
type SchemaMigrationTool struct {
	sourceDialect squill.Dialect
	targetDialect squill.Dialect
	outputDir     string
}

// NewSchemaMigrationTool creates a new migration tool instance
func NewSchemaMigrationTool(source, target, outputDir string) (*SchemaMigrationTool, error) {
	sourceDialect, err := parseDialect(source)
	if err != nil {
		return nil, fmt.Errorf("invalid source dialect: %v", err)
	}

	targetDialect, err := parseDialect(target)
	if err != nil {
		return nil, fmt.Errorf("invalid target dialect: %v", err)
	}

	return &SchemaMigrationTool{
		sourceDialect: sourceDialect,
		targetDialect: targetDialect,
		outputDir:     outputDir,
	}, nil
}

// parseDialect converts a string to a squill.Dialect
func parseDialect(name string) (squill.Dialect, error) {
	switch name {
	case "postgresql":
		return squill.Postgres, nil
	case "mysql":
		return squill.MySQL, nil
	case "sqlite":
		return squill.SQLite, nil
	case "oracle12":
		return squill.Oracle12, nil
	case "oracle11":
		return squill.Oracle11, nil
	default:
		return nil, fmt.Errorf("unsupported dialect: %s", name)
	}
}

// WriteMigrations writes the migration files to disk
func (t *SchemaMigrationTool) WriteMigrations(migrations []Migration) error {
	// Create output directory if it doesn't exist
	if err := os.MkdirAll(t.outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %v", err)
	}

	// Create subdirectories for each engine
	engineDirs := map[string]bool{
		"postgresql": false,
		"mysql":      false,
		"sqlite":     false,
		"oracle12":   false,
		"oracle11":   false,
	}

	for _, mig := range migrations {
		if !engineDirs[mig.Engine] {
			engineDir := filepath.Join(t.outputDir, mig.Engine)
			if err := os.MkdirAll(engineDir, 0755); err != nil {
				return fmt.Errorf("failed to create engine directory: %v", err)
			}
			engineDirs[mig.Engine] = true
		}
	}

	// Write each migration file
	for _, mig := range migrations {
		engineDir := filepath.Join(t.outputDir, mig.Engine)
		filename := fmt.Sprintf("%03d_%s.up.sql", mig.Version, mig.Name)
		downFilename := fmt.Sprintf("%03d_%s.down.sql", mig.Version, mig.Name)

		upPath := filepath.Join(engineDir, filename)
		downPath := filepath.Join(engineDir, downFilename)

		// Write up migration
		if err := os.WriteFile(upPath, []byte(mig.Up), 0644); err != nil {
			return fmt.Errorf("failed to write up migration: %v", err)
		}

		// Write down migration (reverse)
		if err := os.WriteFile(downPath, []byte(mig.Down), 0644); err != nil {
			return fmt.Errorf("failed to write down migration: %v", err)
		}

		fmt.Printf("Created migration: %s\n", filename)
	}

	return nil
}
