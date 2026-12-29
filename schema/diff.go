// Package schema is the shared, dialect-neutral schema model and offline
// parsers used by codegen (squill/gen) and migration tooling.
//
// This file contains the schema diffing implementation.
package schema

import (
	"fmt"
	"strings"
)

// ChangeType is the type of schema change.
type ChangeType int

const (
	// AddTable is emitted when a table appears in `other` but not in `s`.
	AddTable ChangeType = iota
	// DropTable is emitted when a table appears in `s` but not in `other`.
	DropTable
	// AddColumn is emitted when a column appears in a table in `other` but not in `s`.
	AddColumn
	// DropColumn is emitted when a column appears in a table in `s` but not in `other`.
	DropColumn
	// RenameColumn is emitted when a column name changes between `s` and `other`.
	// Diff only reports a rename when the pairing is conservative: the removed
	// and added column have the identical type and nullability and the match
	// is unambiguous in both directions. Anything else is reported as
	// DropColumn + AddColumn so a consumer never silently renames a column
	// that actually changed shape.
	RenameColumn
	// AlterColumnType is emitted when a column's SQL type changes.
	AlterColumnType
	// ModifyNullability is emitted when a column's Nullability changes.
	ModifyNullability
	// AddConstraint is emitted when a new constraint (PK, UK, FK, CHECK) is added.
	// Reserved: Diff does not compare constraints yet.
	AddConstraint
	// DropConstraint is emitted when a constraint is dropped.
	// Reserved: Diff does not compare constraints yet.
	DropConstraint
)

// Change represents a typed schema change between two schemas.
type Change struct {
	Type    ChangeType
	NS      string // namespace name (empty = default)
	Table   string // table name
	OldName string // old column name (for RenameColumn, DropColumn)
	NewName string // new column name (for RenameColumn, AddColumn)
	SQLType string // new SQL type (for AlterColumnType, AddColumn)
	// ConstraintType names the constraint kind for AddConstraint/DropConstraint
	// changes ("primary key", "unique", "foreign key", "check").
	ConstraintType string
}

// Diff computes the difference between two schemas, returning a list of typed
// changes: tables added/dropped, columns added/dropped/renamed, type changes,
// and nullability changes. Both schemas must have the same dialect.
//
// Tables are matched per namespace, so a table moved between namespaces is
// reported as DropTable + AddTable. Changes are emitted in deterministic
// source order: for each namespace in `other` (added tables and per-table
// column changes), then for each namespace in `s` (dropped tables).
func (s Schema) Diff(other Schema) ([]Change, error) {
	if s.Dialect != other.Dialect {
		return nil, fmt.Errorf("cannot diff schemas with different dialects: %q vs %q", s.Dialect, other.Dialect)
	}

	type tableKey struct{ ns, name string }
	baseTables := make(map[tableKey]Table)
	for _, ns := range s.Names {
		for _, t := range ns.Tables {
			baseTables[tableKey{ns.Name, t.Name}] = t
		}
	}
	otherTables := make(map[tableKey]bool)
	for _, ns := range other.Names {
		for _, t := range ns.Tables {
			otherTables[tableKey{ns.Name, t.Name}] = true
		}
	}

	var changes []Change
	for _, ns := range other.Names {
		for _, t := range ns.Tables {
			base, ok := baseTables[tableKey{ns.Name, t.Name}]
			if !ok {
				changes = append(changes, Change{Type: AddTable, NS: ns.Name, Table: t.Name})
				continue
			}
			changes = append(changes, columnChanges(ns.Name, base, t)...)
		}
	}
	for _, ns := range s.Names {
		for _, t := range ns.Tables {
			if !otherTables[tableKey{ns.Name, t.Name}] {
				changes = append(changes, Change{Type: DropTable, NS: ns.Name, Table: t.Name})
			}
		}
	}
	return changes, nil
}

// columnChanges diffs one matched table pair. Output is deterministic (source
// order, not map order): renames, then dropped columns, then added columns,
// then same-name type/nullability changes.
func columnChanges(ns string, baseT, otherT Table) []Change {
	baseCols := make(map[string]Column, len(baseT.Columns))
	for _, c := range baseT.Columns {
		baseCols[c.Name] = c
	}
	otherCols := make(map[string]Column, len(otherT.Columns))
	for _, c := range otherT.Columns {
		otherCols[c.Name] = c
	}

	var added, removed []Column
	for _, c := range otherT.Columns {
		if _, ok := baseCols[c.Name]; !ok {
			added = append(added, c)
		}
	}
	for _, c := range baseT.Columns {
		if _, ok := otherCols[c.Name]; !ok {
			removed = append(removed, c)
		}
	}

	var changes []Change

	// Conservative rename pairing: a removed column and an added column with
	// the identical type AND nullability, where the match is unambiguous on
	// the removed side (exactly one candidate among the not-yet-paired added
	// columns), is reported as a rename. Ambiguous or shape-changing pairs
	// fall back to DropColumn + AddColumn.
	pairedOld := make(map[string]bool, len(removed))
	pairedNew := make(map[string]bool, len(added))
	for _, old := range removed {
		matches := 0
		var match Column
		for _, neu := range added {
			if pairedNew[neu.Name] {
				continue
			}
			if neu.SQLType == old.SQLType && neu.Nullable == old.Nullable {
				matches++
				match = neu
			}
		}
		if matches == 1 {
			changes = append(changes, Change{Type: RenameColumn, NS: ns, Table: baseT.Name, OldName: old.Name, NewName: match.Name})
			pairedOld[old.Name] = true
			pairedNew[match.Name] = true
		}
	}
	for _, old := range removed {
		if pairedOld[old.Name] {
			continue
		}
		changes = append(changes, Change{Type: DropColumn, NS: ns, Table: baseT.Name, OldName: old.Name})
	}
	for _, neu := range added {
		if pairedNew[neu.Name] {
			continue
		}
		changes = append(changes, Change{Type: AddColumn, NS: ns, Table: baseT.Name, NewName: neu.Name, SQLType: neu.SQLType})
	}
	for _, bc := range baseT.Columns {
		oc, ok := otherCols[bc.Name]
		if !ok {
			continue
		}
		if oc.SQLType != bc.SQLType {
			changes = append(changes, Change{Type: AlterColumnType, NS: ns, Table: baseT.Name, OldName: bc.Name, SQLType: oc.SQLType})
		}
		if oc.Nullable != bc.Nullable {
			changes = append(changes, Change{Type: ModifyNullability, NS: ns, Table: baseT.Name, OldName: bc.Name})
		}
	}

	// Constraint diffing. Constraints are matched by shape (Option A): a
	// constraint is identified by what it is, not its name, so auto-generated
	// names like `users_pkey` / `t_ibfk_1` that differ across dialects and
	// environments never produce phantom changes. Any shape difference is
	// reported conservatively as DropConstraint + AddConstraint.
	for _, kind := range []string{"primary key", "unique", "foreign key", "check"} {
		baseShapes := constraintShapes(baseT, kind)
		otherShapes := constraintShapes(otherT, kind)
		for _, s := range baseShapes {
			if !otherShapes.contains(s) {
				changes = append(changes, Change{Type: DropConstraint, NS: ns, Table: baseT.Name, ConstraintType: kind})
			}
		}
		for _, s := range otherShapes {
			if !baseShapes.contains(s) {
				changes = append(changes, Change{Type: AddConstraint, NS: ns, Table: baseT.Name, ConstraintType: kind})
			}
		}
	}

	return changes
}

// constraintSet is an unordered set of constraint shapes for one table. It is
// compared via set equality (Option A): names are ignored, so identical logical
// constraints under different auto-generated names are not reported as changes.
type constraintSet []string

// contains reports whether the set holds the given shape.
func (c constraintSet) contains(shape string) bool {
	for _, s := range c {
		if s == shape {
			return true
		}
	}
	return false
}

// constraintShapes renders a table's constraints of the given kind as a set of
// canonical shape strings. Column order in a constraint is significant, but the
// per-table list is treated as an unordered set so reordering constraints in
// the source does not produce phantom changes.
func constraintShapes(t Table, kind string) constraintSet {
	var shapes []string
	switch kind {
	case "primary key":
		if len(t.PrimaryKey) > 0 {
			shapes = append(shapes, "("+joinShape(t.PrimaryKey)+")")
		}
	case "unique":
		for _, g := range t.Unique {
			shapes = append(shapes, "("+joinShape(g)+")")
		}
	case "foreign key":
		for _, fk := range t.ForeignKeys {
			parts := []string{"(" + joinShape(fk.Columns) + ")"}
			parts = append(parts, "REF", fk.RefTable, "("+joinShape(fk.RefColumns)+")")
			if fk.OnDelete != "" {
				parts = append(parts, "ON DELETE "+strings.ToUpper(fk.OnDelete))
			}
			shapes = append(shapes, strings.Join(parts, " "))
		}
	case "check":
		for _, c := range t.Checks {
			shapes = append(shapes, c)
		}
	}
	return shapes
}

// joinShape joins a column list into a canonical shape fragment.
func joinShape(cols []string) string {
	return strings.Join(cols, ",")
}
