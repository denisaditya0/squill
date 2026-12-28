package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/denisaditya0/squill/schema"
)

func main() {
	var (
		inputSchema   = flag.String("input", "", "Path to input schema (.sql/.ddl, squill-schema/1 JSON, or squill-harvest/1 TSV)")
		ddlText       = flag.String("ddl", "", "Inline DDL text to parse instead of -input")
		fromSchema    = flag.String("from", "", "Path to current schema for diff mode (.sql/.ddl, squill-schema/1 JSON, or squill-harvest/1 TSV)")
		toSchema      = flag.String("to", "", "Path to desired schema for diff mode (.sql/.ddl, squill-schema/1 JSON, or squill-harvest/1 TSV)")
		outputDir     = flag.String("output", "", "Path to output directory for migration files")
		sourceDialect = flag.String("source", "postgresql", "Source dialect (postgresql, mysql, sqlite, oracle12, oracle11)")
		targetDialect = flag.String("target", "mysql", "Target dialect (postgresql, mysql, sqlite, oracle12, oracle11)")
		dryRun        = flag.Bool("dry-run", false, "Generate migrations but don't apply them")
		validateOnly  = flag.Bool("validate", false, "Only validate the generated migrations")
		allowRisky    = flag.Bool("allow-risky", false, "Allow risky changes (narrowing, drops on populated tables)")
	)

	flag.Parse()

	// Either -input/-ddl (single schema) or -from/-to (diff mode)
	diffMode := *fromSchema != "" && *toSchema != ""
	if !diffMode && (*inputSchema == "" && *ddlText == "") || *outputDir == "" {
		fmt.Println("Error: --input (or --ddl) and --output are required (or use --from/--to for diff mode)")
		flag.Usage()
		os.Exit(1)
	}

	modeStr := "greenfield"
	if diffMode {
		modeStr = "diff"
	}
	fmt.Printf("Starting schema migration from %s to %s (%s mode)\n", *sourceDialect, *targetDialect, modeStr)

	// Parse input schema(s)
	var schemaModel schema.Schema
	if diffMode {
		fromSchemaModel, err := loadSchema(*fromSchema, *sourceDialect, "")
		if err != nil {
			fmt.Printf("Error parsing from-schema: %v\n", err)
			os.Exit(1)
		}
		toSchemaModel, err := loadSchema(*toSchema, *sourceDialect, "")
		if err != nil {
			fmt.Printf("Error parsing to-schema: %v\n", err)
			os.Exit(1)
		}
		diff, err := fromSchemaModel.Diff(toSchemaModel)
		if err != nil {
			fmt.Printf("Error computing schema diff: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Schema diff computed: %d changes\n", len(diff))
		for _, change := range diff {
			fmt.Printf("  - %s %s.%s\n", changeTypeName(change.Type), change.NS, change.Table)
		}
		schemaModel = toSchemaModel
	} else {
		if *inputSchema != "" {
			fmt.Printf("Input: %s\n", *inputSchema)
		} else {
			fmt.Println("Input: inline DDL")
		}
		var err error
		schemaModel, err = loadSchema(*inputSchema, *sourceDialect, *ddlText)
		if err != nil {
			fmt.Printf("Error parsing schema: %v\n", err)
			os.Exit(1)
		}
	}

	tableCount := 0
	for _, ns := range schemaModel.Names {
		tableCount += len(ns.Tables)
	}
	fmt.Printf("Parsed schema with %d tables\n", tableCount)

	// Generate DDL using the target core dialect
	migrationTool, err := NewSchemaMigrationTool(*sourceDialect, *targetDialect, *outputDir)
	if err != nil {
		fmt.Printf("Error initializing migration tool: %v\n", err)
		os.Exit(1)
	}
	ddlGenerator := NewDDLGenerator(migrationTool.targetDialect)
	migrations, err := ddlGenerator.GenerateDDL(schemaModel)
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

	if err := manager.CheckMigrations(migrations, *allowRisky); err != nil {
		fmt.Printf("Error checking migrations: %v\n", err)
		os.Exit(1)
	}

	// Write migrations (unless validate-only or dry-run)
	if !*validateOnly && !*dryRun {
		if err := migrationTool.WriteMigrations(migrations); err != nil {
			fmt.Printf("Error writing migrations: %v\n", err)
			os.Exit(1)
		}

		// Create migration manifest (preserves existing applied state)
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
