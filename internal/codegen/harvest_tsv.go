package codegen

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// HarvestFormat is the version header of the tab-separated harvest stream.
const HarvestFormat = "squill-harvest/1"

// harvestFields is the number of tab-separated fields per row:
// namespace, table, column, type, nullable, primary_key, position.
const harvestFields = 7

// ParseSchemaDocument accepts either a squill-schema/1 JSON document or a
// squill-harvest/1 TSV stream. dialect is the CLI's -dialect (may be empty for
// JSON); for TSV it is the fallback when there is no #dialect header and is
// checked against the header when there is one.
func ParseSchemaDocument(src []byte, dialect string) (Schema, error) {
	trimmed := bytes.TrimLeft(src, " \t\r\n")
	if len(trimmed) > 0 && trimmed[0] == '{' {
		s, err := ParseSchemaJSON(src)
		if err != nil {
			return Schema{}, err
		}
		if dialect != "" && dialect != s.Dialect {
			return Schema{}, fmt.Errorf("schema.json: dialect %q does not match -dialect %q", s.Dialect, dialect)
		}
		return s, nil
	}
	return ParseHarvest(src, dialect)
}

type harvestColumn struct {
	col Column
	pos int
}

// ParseHarvest parses the squill-harvest/1 stream produced by
// `squill-gen harvest` run through psql/mysql/sqlite3/sqlplus. One row per
// column, tab-separated:
//
//	namespace  table  column  type  nullable  primary_key  position
//
// `#` lines are metadata: `#squill-harvest/1` and `#dialect<TAB><id>`.
// Columns are ordered by position, not by output order. Harvest carries
// columns and primary keys only; unique/FK metadata requires `-ddl` or a
// hand-written JSON document.
func ParseHarvest(src []byte, dialect string) (Schema, error) {
	type tableKey struct{ ns, name string }

	var (
		nsOrder  []string
		nsSeen   = map[string]bool{}
		nsTables = map[string][]*Table{}
		tableIdx = map[tableKey]*Table{}
		columns  = map[*Table][]harvestColumn{}
		posSeen  = map[*Table]map[int]bool{}
		pkPos    = map[*Table][]int{}
		header   bool
		rows     int
	)

	lines := strings.Split(string(src), "\n")
	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			switch {
			case line == "#"+HarvestFormat:
				header = true
			case strings.HasPrefix(line, "#dialect\t"):
				got := strings.TrimSpace(strings.TrimPrefix(line, "#dialect\t"))
				if got == "" {
					return Schema{}, fmt.Errorf("harvest:%d: empty #dialect header", i+1)
				}
				if dialect != "" && got != dialect {
					return Schema{}, fmt.Errorf("harvest:%d: dialect %q does not match -dialect %q", i+1, got, dialect)
				}
				dialect = got
			}
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != harvestFields {
			return Schema{}, fmt.Errorf("harvest:%d: expected %d tab-separated fields, got %d (tab or newline in an identifier?)", i+1, harvestFields, len(fields))
		}
		ns, table, column, sqlType := fields[0], fields[1], fields[2], fields[3]
		for _, name := range []string{ns, table, column} {
			if name == "" {
				return Schema{}, fmt.Errorf("harvest:%d: empty namespace, table or column name", i+1)
			}
			if strings.ContainsRune(name, 0) {
				return Schema{}, fmt.Errorf("harvest:%d: identifier %q contains NUL", i+1, name)
			}
		}
		if sqlType == "" {
			return Schema{}, fmt.Errorf("harvest:%d: %s.%s.%s: missing type", i+1, ns, table, column)
		}
		nullable, err := parseHarvestBool(fields[4])
		if err != nil {
			return Schema{}, fmt.Errorf("harvest:%d: nullable: %w", i+1, err)
		}
		isPK, err := parseHarvestBool(fields[5])
		if err != nil {
			return Schema{}, fmt.Errorf("harvest:%d: primary_key: %w", i+1, err)
		}
		position, err := parseHarvestPosition(fields[6])
		if err != nil {
			return Schema{}, fmt.Errorf("harvest:%d: position: %w", i+1, err)
		}

		key := tableKey{ns: ns, name: table}
		t, ok := tableIdx[key]
		if !ok {
			t = &Table{Name: table}
			tableIdx[key] = t
			if !nsSeen[ns] {
				nsSeen[ns] = true
				nsOrder = append(nsOrder, ns)
			}
			nsTables[ns] = append(nsTables[ns], t)
			posSeen[t] = map[int]bool{}
		}
		if posSeen[t][position] {
			return Schema{}, fmt.Errorf("harvest:%d: %s.%s: duplicate position %d", i+1, ns, table, position)
		}
		posSeen[t][position] = true
		for _, have := range columns[t] {
			if have.col.Name == column {
				return Schema{}, fmt.Errorf("harvest:%d: %s.%s: duplicate column %q", i+1, ns, table, column)
			}
		}
		columns[t] = append(columns[t], harvestColumn{
			col: Column{Name: column, SQLType: sqlType, Nullable: nullable},
			pos: position,
		})
		if isPK {
			pkPos[t] = append(pkPos[t], position)
		}
		rows++
	}
	if rows == 0 {
		return Schema{}, fmt.Errorf("harvest: no rows (expected squill-harvest/1 output from `squill-gen harvest`)")
	}
	if dialect == "" {
		if header {
			return Schema{}, fmt.Errorf("harvest: %s without a #dialect header; pass -dialect", HarvestFormat)
		}
		return Schema{}, fmt.Errorf("harvest: no #dialect header; pass -dialect")
	}

	s := Schema{Dialect: dialect}
	for _, ns := range nsOrder {
		namespace := Namespace{Name: ns}
		for _, t := range nsTables[ns] {
			cols := columns[t]
			sort.SliceStable(cols, func(i, j int) bool { return cols[i].pos < cols[j].pos })
			pkSet := make(map[int]bool, len(pkPos[t]))
			for _, p := range pkPos[t] {
				pkSet[p] = true
			}
			t.Columns = make([]Column, 0, len(cols))
			var keys []string
			for _, hc := range cols {
				t.Columns = append(t.Columns, hc.col)
				if pkSet[hc.pos] {
					keys = append(keys, hc.col.Name)
				}
			}
			t.PrimaryKey = keys
			namespace.Tables = append(namespace.Tables, *t)
		}
		s.Names = append(s.Names, namespace)
	}
	if err := s.Validate(); err != nil {
		return Schema{}, fmt.Errorf("harvest: %w", err)
	}
	return s, nil
}

func parseHarvestBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "t", "true":
		return true, nil
	case "0", "f", "false":
		return false, nil
	}
	return false, fmt.Errorf("expected 0/1 or t/f, got %q", s)
}

func parseHarvestPosition(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("expected a positive integer, got %q", s)
	}
	return n, nil
}
