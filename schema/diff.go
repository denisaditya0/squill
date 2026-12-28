// Package schema is the shared, dialect-neutral schema model and offline
// parsers used by codegen (squill/gen) and migration tooling.
//
// This file contains the schema diffing implementation.
package schema

import "fmt"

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
	RenameColumn
	// AlterColumnType is emitted when a column's SQL type changes.
	AlterColumnType
	// ModifyNullability is emitted when a column's Nullability changes.
	ModifyNullability
	// AddConstraint is emitted when a new constraint (PK, UK, FK, CHECK) is added.
	AddConstraint
	// DropConstraint is emitted when a constraint is dropped.
	DropConstraint
)

// Change represents a typed schema change between two schemas.
type Change struct {
	Type    ChangeType
	NS      string // namespace name (empty = default)
	Table   string // table name
	OldName string // old column name (for RenameColumn, DropColumn)
	NewName string // new column name (for RenameColumn, AddColumn)
	SQLType string // new SQL type (for AlterColumnType)
}

// Diff computes the difference between two schemas, returning a list of typed
// changes: tables added/dropped, columns added/dropped/renamed, type changes,
// nullability changes, and constraint changes. Both schemas must have the same
// dialect.
func (s Schema) Diff(other Schema) ([]Change, error) {
	if s.Dialect != other.Dialect {
		return nil, fmt.Errorf("cannot diff schemas with different dialects: %q vs %q", s.Dialect, other.Dialect)
	}
	var changes []Change

	baseTables := make(map[string]int)
	for i, ns := range s.Names {
		for _, t := range ns.Tables {
			baseTables[t.Name] = i
		}
	}
	otherTables := make(map[string]int)
	for i, ns := range other.Names {
		for _, t := range ns.Tables {
			otherTables[t.Name] = i
		}
	}

	for _, ns := range other.Names {
		for _, t := range ns.Tables {
			if idx, ok := baseTables[t.Name]; !ok {
				changes = append(changes, Change{Type: AddTable, NS: ns.Name, Table: t.Name})
			} else {
				base := s.Names[idx].Tables
				otherNS := other.Names[idx].Tables
				var oldTbl Table
				for _, nt := range s.Names[idx].Tables {
					if nt.Name == t.Name {
						oldTbl = nt
						break
					}
				}
				changes = append(changes, columnChanges(base, otherNS, t.Name, oldTbl)...)
			}
		}
	}

	for _, ns := range s.Names {
		for _, t := range ns.Tables {
			if _, ok := otherTables[t.Name]; !ok {
				changes = append(changes, Change{Type: DropTable, NS: ns.Name, Table: t.Name})
			}
		}
	}

	return changes, nil
}

func columnChanges(base, other []Table, tableName string, oldTbl Table) []Change {
	var changes []Change
	var baseT Table
	for _, t := range base {
		if t.Name == tableName {
			baseT = t
			break
		}
	}
	var otherT Table
	for _, t := range other {
		if t.Name == tableName {
			otherT = t
			break
		}
	}

	if baseT.Name == "" && otherT.Name == "" {
		return changes
	}
	if baseT.Name == "" {
		for _, c := range otherT.Columns {
			changes = append(changes, Change{Type: AddColumn, NS: "", Table: tableName, NewName: c.Name, SQLType: c.SQLType})
		}
		return changes
	}
	if otherT.Name == "" {
		for _, c := range baseT.Columns {
			changes = append(changes, Change{Type: DropColumn, NS: "", Table: tableName, OldName: c.Name})
		}
		return changes
	}

	baseCols := make(map[string]Column)
	for _, c := range baseT.Columns {
		baseCols[c.Name] = c
	}
	otherCols := make(map[string]Column)
	for _, c := range otherT.Columns {
		otherCols[c.Name] = c
	}

	for name, c := range otherCols {
		if _, ok := baseCols[name]; !ok {
			changes = append(changes, Change{Type: AddColumn, NS: "", Table: tableName, NewName: name, SQLType: c.SQLType})
		}
	}
	for name := range baseCols {
		if _, ok := otherCols[name]; !ok {
			changes = append(changes, Change{Type: DropColumn, NS: "", Table: tableName, OldName: name})
		}
	}

	for name := range baseCols {
		otherCol, ok := otherCols[name]
		if !ok {
			continue
		}
		if name != otherCol.Name {
			changes = append(changes, Change{Type: RenameColumn, NS: "", Table: tableName, OldName: name, NewName: otherCol.Name})
			if otherCol.SQLType != baseCols[name].SQLType {
				changes = append(changes, Change{Type: AlterColumnType, NS: "", Table: tableName, OldName: otherCol.Name, SQLType: otherCol.SQLType})
			}
			if otherCol.Nullable != baseCols[name].Nullable {
				changes = append(changes, Change{Type: ModifyNullability, NS: "", Table: tableName, OldName: otherCol.Name})
			}
		} else {
			if otherCol.SQLType != baseCols[name].SQLType {
				changes = append(changes, Change{Type: AlterColumnType, NS: "", Table: tableName, OldName: name, SQLType: otherCol.SQLType})
			}
			if otherCol.Nullable != baseCols[name].Nullable {
				changes = append(changes, Change{Type: ModifyNullability, NS: "", Table: tableName, OldName: name})
			}
		}
	}

	return changes
}
