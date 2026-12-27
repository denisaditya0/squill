package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var (
		inputSchema   = flag.String("input", "", "Path to input schema (.sql/.ddl, squill-schema/1 JSON, or squill-harvest/1 TSV)")
		ddlText       = flag.String("ddl", "", "Inline DDL text to parse instead of -input")
		outputDir     = flag.String("output", "", "Path to output directory for migration files")
		sourceDialect = flag.String("source", "postgresql", "Source dialect (postgresql, mysql, sqlite, oracle12, oracle11)")
		targetDialect = flag.String("target", "mysql", "Target dialect (postgresql, mysql, sqlite, oracle12, oracle11)")
		dryRun        = flag.Bool("dry-run", false, "Generate migrations but don't apply them")
		validateOnly  = flag.Bool("validate", false, "Only validate the generated migrations")
	)

	flag.Parse()

	if (*inputSchema == "" && *ddlText == "") || *outputDir == "" {
		fmt.Println("Error: --input (or --ddl) and --output are required")
		flag.Usage()
		os.Exit(1)
	}

	fmt.Printf("Starting schema migration from %s to %s\n", *sourceDialect, *targetDialect)
	if *inputSchema != "" {
		fmt.Printf("Input: %s\n", *inputSchema)
	} else {
		fmt.Println("Input: inline DDL")
	}
	fmt.Printf("Output: %s\n", *outputDir)

	// Initialize migration tool
	migrationTool, err := NewSchemaMigrationTool(*sourceDialect, *targetDialect, *outputDir)
	if err != nil {
		fmt.Printf("Error initializing migration tool: %v\n", err)
		os.Exit(1)
	}

	// Parse input schema through the shared codegen parsers
	schema, err := loadSchema(*inputSchema, *sourceDialect, *ddlText)
	if err != nil {
		fmt.Printf("Error parsing schema: %v\n", err)
		os.Exit(1)
	}

	tableCount := 0
	for _, ns := range schema.Names {
		tableCount += len(ns.Tables)
	}
	fmt.Printf("Parsed schema with %d tables\n", tableCount)

	// Generate DDL using the target core dialect
	ddlGenerator := NewDDLGenerator(migrationTool.targetDialect)
	migrations, err := ddlGenerator.GenerateDDL(schema)
	if err != nil {
		fmt.Printf("Error generating migrations: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Generated %d migrations\n", len(migrations))

	// Validate migrations
	manager := NewMigrationManager(*outputDir)
	if err := manager.ValidateMigrations(migrations); err != nil {
		fmt.Printf("Error validating migrations: %v\n", err)
		os.Exit(1)
	}

	if err := manager.CheckMigrations(migrations); err != nil {
		fmt.Printf("Error checking migrations: %v\n", err)
		os.Exit(1)
	}

	// Write migrations (unless validate-only or dry-run)
	if !*validateOnly && !*dryRun {
		if err := migrationTool.WriteMigrations(migrations); err != nil {
			fmt.Printf("Error writing migrations: %v\n", err)
			os.Exit(1)
		}

		// Create migration manifest
		if err := manager.CreateMigrationManifest(*sourceDialect, *targetDialect, migrations); err != nil {
			fmt.Printf("Error creating migration manifest: %v\n", err)
			os.Exit(1)
		}

		// Generate migration report
		if err := manager.GenerateMigrationReport(*sourceDialect, *targetDialect, migrations); err != nil {
			fmt.Printf("Error generating migration report: %v\n", err)
			os.Exit(1)
		}
	}

	if *validateOnly {
		fmt.Println("Validation complete. Migrations not written (--validate flag set).")
		return
	}

	if *dryRun {
		fmt.Println("Dry run complete. Migrations generated but not written (--dry-run flag set).")
		return
	}

	fmt.Println("Migration generation complete!")
}
