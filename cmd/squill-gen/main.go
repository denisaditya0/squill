// Command squill-gen generates squill Table/Field schema constants from a
// schema description: DDL text, a squill-schema/1 JSON document, or a live
// database (later slice, needs a caller-linked driver).
//
// Specification: docs/codegen.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/denisaditya0/squill/gen"
)

const version = "0.3.4"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

// runHarvest prints the introspection SQL for a dialect. The query is never
// executed by squill: the user runs it with their own client and feeds the
// result back through -json.
func runHarvest(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("squill-gen harvest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dialect := fs.String("dialect", "", "dialect id: postgresql (mysql, sqlite, oracle12, oracle11 in 0.3.5)")
	var schemas stringList
	fs.Var(&schemas, "schema", "namespace to include (repeatable; * = all user namespaces)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: squill-gen harvest -dialect ID [-schema NAME]... > introspect.sql")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "squill-gen: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if *dialect == "" {
		fmt.Fprintln(stderr, "squill-gen: harvest requires -dialect")
		return 2
	}
	query, err := gen.HarvestSQL(*dialect, schemas)
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, query)
	return 0
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "harvest" {
		return runHarvest(args[1:], stdout, stderr)
	}
	fs := flag.NewFlagSet("squill-gen", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		ddl       stringList
		schemas   stringList
		tables    stringList
		exclude   stringList
		jsonPath  = fs.String("json", "", "schema source: squill-schema/1 JSON or squill-harvest/1 TSV")
		dsn       = fs.String("dsn", "", "live introspection DSN: env:NAME or file:PATH (literal DSNs rejected)")
		driver    = fs.String("driver", "", "database/sql driver name for -dsn")
		dialect   = fs.String("dialect", "", "dialect id: postgresql, mysql, sqlite, oracle12, oracle11")
		pkg       = fs.String("pkg", "", "generated package name")
		out       = fs.String("out", "", "output directory")
		types     = fs.String("types", "", "type map file (default catalog/codegen/<dialect>.json)")
		nullStyle = fs.String("null-style", gen.NullStylePointer, "nullable rendering: pointer or sql")
		rowSuffix = fs.String("row-suffix", "Row", "suffix for row struct names when -rows is set")
		rows      = fs.Bool("rows", false, "also emit row structs with db tags")
		strict    = fs.Bool("strict", false, "unknown SQL types are errors")
		timeout   = fs.Duration("timeout", gen.DefaultTimeout, "live introspection timeout (-dsn)")
		showVer   = fs.Bool("version", false, "print version and exit")
	)
	fs.Var(&ddl, "ddl", "DDL file (repeatable)")
	fs.Var(&schemas, "schema", "namespace to include (repeatable; path.Match pattern)")
	fs.Var(&tables, "table", "table to include (repeatable; path.Match pattern)")
	fs.Var(&exclude, "exclude", "table to exclude (repeatable; path.Match pattern)")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: squill-gen -json FILE|-ddl FILE...|-dsn DSN -dialect ID -pkg NAME -out DIR")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *showVer {
		fmt.Fprintln(stdout, "squill-gen", version)
		return 0
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "squill-gen: unexpected argument %q\n", fs.Arg(0))
		return 2
	}

	sources := 0
	if *jsonPath != "" {
		sources++
	}
	if len(ddl) > 0 {
		sources++
	}
	if *dsn != "" {
		sources++
	}
	switch {
	case sources == 0:
		fmt.Fprintln(stderr, "squill-gen: exactly one source is required: -json, -ddl or -dsn")
		return 2
	case sources > 1:
		fmt.Fprintln(stderr, "squill-gen: exactly one source may be given: -json, -ddl or -dsn")
		return 2
	}
	if *pkg == "" || *out == "" {
		fmt.Fprintln(stderr, "squill-gen: -pkg and -out are required")
		return 2
	}

	if *dsn != "" {
		if *dialect == "" {
			fmt.Fprintln(stderr, "squill-gen: -dialect is required with -dsn")
			return 2
		}
		if *driver == "" {
			fmt.Fprintln(stderr, "squill-gen: -driver is required with -dsn")
			return 2
		}
		if err := gen.ValidateDSN(*dsn); err != nil {
			return fail(stderr, err)
		}
		tm, err := loadTypeMap(*types, *dialect)
		if err != nil {
			return fail(stderr, err)
		}
		cfg := gen.Config{
			Dialect:   *dialect,
			Package:   *pkg,
			Out:       *out,
			Schema:    schemas,
			Tables:    tables,
			Exclude:   exclude,
			Rows:      *rows,
			RowSuffix: *rowSuffix,
			NullStyle: *nullStyle,
			Strict:    *strict,
			TypeMap:   tm,
			Driver:    *driver,
			DSN:       *dsn,
			Timeout:   *timeout,
			Warnf: func(format string, args ...any) {
				fmt.Fprintf(stderr, "squill-gen: warning: "+format+"\n", args...)
			},
		}
		if err := gen.Run(context.Background(), cfg); err != nil {
			return fail(stderr, err)
		}
		return 0
	}

	var schema gen.Schema
	switch {
	case *jsonPath != "":
		data, err := os.ReadFile(*jsonPath)
		if err != nil {
			return fail(stderr, err)
		}
		schema, err = gen.ParseSchemaDocument(data, *dialect)
		if err != nil {
			return fail(stderr, fmt.Errorf("%s: %w", *jsonPath, err))
		}
		if *dialect != "" && *dialect != schema.Dialect {
			return fail(stderr, fmt.Errorf("-dialect %q does not match the document dialect %q", *dialect, schema.Dialect))
		}
	case len(ddl) > 0:
		if *dialect == "" {
			fmt.Fprintln(stderr, "squill-gen: -dialect is required with -ddl")
			return 2
		}
		for _, path := range ddl {
			data, err := os.ReadFile(path)
			if err != nil {
				return fail(stderr, err)
			}
			s, err := gen.ParseDDL(data, *dialect)
			if err != nil {
				return fail(stderr, fmt.Errorf("%s: %w", path, err))
			}
			schema, err = gen.MergeSchemas(schema, s)
			if err != nil {
				return fail(stderr, err)
			}
		}
	}

	tm, err := loadTypeMap(*types, schema.Dialect)
	if err != nil {
		return fail(stderr, err)
	}

	files, warnings, err := gen.Generate(schema, gen.Config{
		Dialect:   schema.Dialect,
		Package:   *pkg,
		Out:       *out,
		Schema:    schemas,
		Tables:    tables,
		Exclude:   exclude,
		Rows:      *rows,
		RowSuffix: *rowSuffix,
		NullStyle: *nullStyle,
		Strict:    *strict,
		TypeMap:   tm,
	})
	if err != nil {
		return fail(stderr, err)
	}
	for _, w := range warnings {
		fmt.Fprintf(stderr, "squill-gen: warning: %s\n", w)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return fail(stderr, err)
	}
	for name, content := range files {
		path := filepath.Join(*out, name)
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return fail(stderr, err)
		}
	}
	return 0
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "squill-gen: %v\n", err)
	return 1
}

func loadTypeMap(path, dialect string) (*gen.TypeMap, error) {
	if path == "" {
		path = filepath.Join("catalog", "codegen", dialect+".json")
	}
	tm, err := gen.LoadTypeMap(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no type map for dialect %q at %s (use -types)", dialect, path)
		}
		return nil, err
	}
	return tm, nil
}
