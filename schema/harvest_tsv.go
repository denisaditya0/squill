package schema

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
//
// Parsing works on []byte to avoid copying the whole catalog (tens of
// thousands of rows) into intermediate strings; field strings are copied
// per field, so the input buffer is not retained by the returned Schema.
func ParseHarvest(src []byte, dialect string) (Schema, error) {
	type tableKey struct{ ns, name string }

	var (
		nsOrder  []string
		nsSeen   = map[string]bool{}
		nsTables = map[string][]*Table{}
		tableIdx = map[tableKey]*Table{}
		columns  = map[*Table][]harvestColumn{}
		colSeen  = map[*Table]map[string]bool{}
		posSeen  = map[*Table]map[int]bool{}
		pkPos    = map[*Table][]int{}
		header   bool
		rows     int
	)

	lines := bytes.Split(src, []byte("\n"))
	tabSep := []byte("\t")
	for i, raw := range lines {
		line := bytes.TrimSuffix(raw, []byte("\r"))
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if line[0] == '#' {
			text := string(line)
			switch {
			case text == "#"+HarvestFormat:
				header = true
			case strings.HasPrefix(text, "#dialect\t"):
				got := strings.TrimSpace(strings.TrimPrefix(text, "#dialect\t"))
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
		fields := bytes.Split(line, tabSep)
		if len(fields) != harvestFields {
			return Schema{}, fmt.Errorf("harvest:%d: expected %d tab-separated fields, got %d (tab or newline in an identifier?)", i+1, harvestFields, len(fields))
		}
		ns, table, column, sqlType := string(fields[0]), string(fields[1]), string(fields[2]), string(fields[3])
		for _, name := range []string{ns, table, column} {
			if name == "" {
				return Schema{}, fmt.Errorf("harvest:%d: empty namespace, table or column name", i+1)
			}
			if strings.ContainsRune(name, 0) {
				return Schema{}, fmt.Errorf("harvest:%d: identifier %q contains NUL", i+1, name)
			}
		}
		if sqlType == "" {
			return Schema{}, fmt.Errorf("harvest:%d: %q.%q.%q: missing type", i+1, ns, table, column)
		}
		nullable, err := parseHarvestBool(string(fields[4]))
		if err != nil {
			return Schema{}, fmt.Errorf("harvest:%d: nullable: %w", i+1, err)
		}
		isPK, err := parseHarvestBool(string(fields[5]))
		if err != nil {
			return Schema{}, fmt.Errorf("harvest:%d: primary_key: %w", i+1, err)
		}
		position, err := parseHarvestPosition(string(fields[6]))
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
			colSeen[t] = map[string]bool{}
		}
		if posSeen[t][position] {
			return Schema{}, fmt.Errorf("harvest:%d: %q.%q: duplicate position %d", i+1, ns, table, position)
		}
		posSeen[t][position] = true
		if colSeen[t][column] {
			return Schema{}, fmt.Errorf("harvest:%d: %q.%q: duplicate column %q", i+1, ns, table, column)
		}
		colSeen[t][column] = true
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
