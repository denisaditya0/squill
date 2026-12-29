// Package schema is the shared, dialect-neutral schema model and offline
// parsers used by codegen (squill/gen) and migration tooling.
//
// It parses DDL text, squill-schema/1 JSON documents and squill-harvest/1 TSV
// streams into the same Schema model, with fail-closed diagnostics. The package
// is stdlib-only and does not depend on a database driver; live introspection
// lives in squill/gen and requires the caller to link one (see docs/codegen.md).
package schema

import (
	"fmt"
	"path"
	"strings"
)

// nameOK rejects names that cannot survive round-tripping to generated Go:
// empty names and names containing NUL.
func nameOK(kind, name string) error {
	if name == "" {
		return fmt.Errorf("schema: %s with empty name", kind)
	}
	if strings.ContainsRune(name, 0) {
		return fmt.Errorf("schema: %s %q contains NUL", kind, name)
	}
	return nil
}

// Schema is a dialect-neutral description of the objects to generate.
type Schema struct {
	Dialect string
	Names   []Namespace
}

// Namespace is a schema/database namespace and its tables.
type Namespace struct {
	Name   string
	Tables []Table
}

// Table describes one table. Column order is significant: it is the order in
// which fields are emitted.
type Table struct {
	Name        string
	Columns     []Column
	PrimaryKey  []string
	Unique      [][]string
	ForeignKeys []ForeignKey
	Checks      []string // CHECK constraint expressions (dialect-verbatim text)
}

// Column describes one column. SQLType is the verbatim source type text
// ("numeric(12,2)", "text[]"); type mapping normalizes it.
type Column struct {
	Name     string
	SQLType  string
	Nullable bool
	Default  string
	Identity bool
}

// ForeignKey is recorded for future migration/advisor work; 0.3.0 ignores it.
type ForeignKey struct {
	Columns    []string
	RefTable   string
	RefColumns []string
	OnDelete   string
}

// Filter selects namespaces and tables. Patterns use path.Match syntax
// ("*", "user_*"); a table pattern may be qualified ("public.users").
type Filter struct {
	Schemas []string
	Tables  []string
	Exclude []string
}

// KeepNamespace reports whether a namespace passes the schema filter.
func (f Filter) KeepNamespace(name string) bool {
	return len(f.Schemas) == 0 || matches(f.Schemas, name)
}

// KeepTable reports whether a table in schema passes the table filters.
func (f Filter) KeepTable(schema, name string) bool {
	if len(f.Tables) > 0 && !matches(f.Tables, name) && !matches(f.Tables, schema+"."+name) {
		return false
	}
	return !matches(f.Exclude, name) && !matches(f.Exclude, schema+"."+name)
}

func matches(patterns []string, s string) bool {
	for _, p := range patterns {
		if p == s {
			return true
		}
		if ok, err := path.Match(p, s); err == nil && ok {
			return true
		}
	}
	return false
}

// Validate checks structural invariants that every source must satisfy.
func (s Schema) Validate() error {
	if s.Dialect == "" {
		return fmt.Errorf("schema: missing dialect")
	}
	if len(s.Names) == 0 {
		return fmt.Errorf("schema: no namespaces")
	}
	seenNS := make(map[string]bool, len(s.Names))
	for _, ns := range s.Names {
		if err := nameOK("namespace", ns.Name); err != nil {
			return err
		}
		if seenNS[ns.Name] {
			return fmt.Errorf("schema: duplicate namespace %q", ns.Name)
		}
		seenNS[ns.Name] = true
		seenTable := make(map[string]bool, len(ns.Tables))
		for _, t := range ns.Tables {
			if err := nameOK("table", t.Name); err != nil {
				return err
			}
			if seenTable[t.Name] {
				return fmt.Errorf("schema: %q: duplicate table %q", ns.Name, t.Name)
			}
			seenTable[t.Name] = true
			if len(t.Columns) == 0 {
				return fmt.Errorf("schema: %q.%q: table has no columns", ns.Name, t.Name)
			}
			cols := make(map[string]bool, len(t.Columns))
			for _, c := range t.Columns {
				if err := nameOK("column", c.Name); err != nil {
					return fmt.Errorf("%s: %s.%s: %w", "schema", ns.Name, t.Name, err)
				}
				if cols[c.Name] {
					return fmt.Errorf("schema: %q.%q: duplicate column %q", ns.Name, t.Name, c.Name)
				}
				cols[c.Name] = true
				if c.SQLType == "" {
					return fmt.Errorf("schema: %s.%s.%s: missing type", ns.Name, t.Name, c.Name)
				}
			}
			for _, ref := range [][]string{t.PrimaryKey} {
				for _, name := range ref {
					if !cols[name] {
						return fmt.Errorf("schema: %q.%q: primary key references unknown column %q", ns.Name, t.Name, name)
					}
				}
			}
			for _, group := range t.Unique {
				for _, name := range group {
					if !cols[name] {
						return fmt.Errorf("schema: %q.%q: unique key references unknown column %q", ns.Name, t.Name, name)
					}
				}
			}
			for _, fk := range t.ForeignKeys {
				if fk.RefTable == "" {
					return fmt.Errorf("schema: %q.%q: foreign key with empty ref_table", ns.Name, t.Name)
				}
				for _, name := range fk.Columns {
					if !cols[name] {
						return fmt.Errorf("schema: %q.%q: foreign key references unknown column %q", ns.Name, t.Name, name)
					}
				}
			}
		}
	}
	return nil
}
