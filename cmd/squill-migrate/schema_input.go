package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/denisaditya0/squill/schema"
)

// loadSchema reads a schema source into the shared codegen schema model.
//
// .sql / .ddl files are parsed with schema.ParseDDL (same DDL subset as
// cmd/squill-gen -ddl, with 1-based line:column errors and fail-closed
// handling of unsupported statements). Everything else is handled by
// schema.ParseSchemaDocument, which accepts squill-schema/1 JSON and
// squill-harvest/1 TSV (the formats produced by cmd/squill-gen).
func loadSchema(path, sourceDialect, ddlText string) (schema.Schema, error) {
	if ddlText != "" && path != "" {
		return schema.Schema{}, fmt.Errorf("use either -input or -ddl, not both")
	}

	var (
		src   []byte
		byDDL bool
		err   error
	)
	switch {
	case ddlText != "":
		src = []byte(ddlText)
		byDDL = true
	case strings.HasSuffix(strings.ToLower(path), ".sql") || strings.HasSuffix(strings.ToLower(path), ".ddl"):
		src, err = os.ReadFile(path)
		if err != nil {
			return schema.Schema{}, fmt.Errorf("failed to read DDL file: %w", err)
		}
		byDDL = true
	default:
		src, err = os.ReadFile(path)
		if err != nil {
			return schema.Schema{}, fmt.Errorf("failed to read schema file: %w", err)
		}
	}

	if byDDL {
		s, err := schema.ParseDDL(src, sourceDialect)
		if err != nil {
			return schema.Schema{}, fmt.Errorf("parse DDL: %w", err)
		}
		return s, nil
	}

	s, err := schema.ParseSchemaDocument(src, sourceDialect)
	if err != nil {
		return schema.Schema{}, fmt.Errorf("parse schema document: %w", err)
	}
	return s, nil
}
