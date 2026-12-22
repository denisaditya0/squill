// Package catalog loads the construct inventory (catalog/constructs.json),
// harvested function snapshots (catalog/functions/*.json) and computes
// implementation progress. It is shared by cmd/catalog (validation + summary)
// and cmd/site (generated GitHub Pages).
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/denisaditya0/squill/gen"
)

const (
	StatusImplemented = "implemented"
	StatusPlanned     = "planned"
)

// areaOrder controls display/backlog ordering. Unknown areas are appended
// alphabetically after these.
var areaOrder = []string{
	"select", "insert", "update", "delete", "set-ops", "cte", "predicates",
	"expressions", "functions", "aggregates", "window", "raw", "types", "ddl", "exec",
}

type Dialect struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Construct struct {
	ID       string
	Area     string
	Kind     string
	Node     string
	Status   string
	Dialects []string
}

type rawConstruct struct {
	ID       string          `json:"id"`
	Area     string          `json:"area"`
	Kind     string          `json:"kind"`
	Node     string          `json:"node"`
	Status   string          `json:"status"`
	Dialects json.RawMessage `json:"dialects"`
}

type rawCatalog struct {
	Version    int            `json:"version"`
	Note       string         `json:"note"`
	Dialects   []Dialect      `json:"dialects"`
	Constructs []rawConstruct `json:"constructs"`
}

type Catalog struct {
	Version    int
	Note       string
	Dialects   []Dialect
	Constructs []Construct
	dialectIDs map[string]bool
}

// HasDialect reports whether id is a declared dialect in the catalog.
func (c *Catalog) HasDialect(id string) bool { return c.dialectIDs[id] }

func parseDialects(raw json.RawMessage, dialects []Dialect) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("missing dialects")
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		if s != "all" {
			return nil, fmt.Errorf(`dialects string must be "all", got %q`, s)
		}
		out := make([]string, len(dialects))
		for i, d := range dialects {
			out[i] = d.ID
		}
		return out, nil
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return nil, fmt.Errorf(`dialects must be "all" or a list of dialect ids: %v`, err)
	}
	if len(list) == 0 {
		return nil, errors.New("dialects list is empty")
	}
	return list, nil
}

// Load reads and validates catalog/constructs.json under root.
func Load(root string) (*Catalog, error) {
	path := filepath.Join(root, "catalog", "constructs.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw rawCatalog
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("%s: unexpected trailing data after JSON object", path)
	}
	if raw.Version != 1 {
		return nil, fmt.Errorf("%s: unsupported version %d (want 1)", path, raw.Version)
	}
	if len(raw.Dialects) == 0 {
		return nil, fmt.Errorf("%s: no dialects declared", path)
	}
	c := &Catalog{
		Version:    raw.Version,
		Note:       raw.Note,
		Dialects:   raw.Dialects,
		dialectIDs: make(map[string]bool, len(raw.Dialects)),
	}
	for _, d := range raw.Dialects {
		if d.ID == "" || d.Name == "" {
			return nil, fmt.Errorf("%s: dialect with empty id/name", path)
		}
		if c.dialectIDs[d.ID] {
			return nil, fmt.Errorf("%s: duplicate dialect %q", path, d.ID)
		}
		c.dialectIDs[d.ID] = true
	}

	seen := make(map[string]bool, len(raw.Constructs))
	var problems []string
	for _, rc := range raw.Constructs {
		if rc.ID == "" {
			problems = append(problems, "construct with empty id")
			continue
		}
		if seen[rc.ID] {
			problems = append(problems, fmt.Sprintf("duplicate construct id %q", rc.ID))
		}
		seen[rc.ID] = true
		if rc.Area == "" {
			problems = append(problems, fmt.Sprintf("%s: empty area", rc.ID))
		}
		if rc.Kind == "" {
			problems = append(problems, fmt.Sprintf("%s: empty kind", rc.ID))
		}
		if rc.Node == "" {
			problems = append(problems, fmt.Sprintf("%s: empty node", rc.ID))
		}
		if rc.Status != StatusImplemented && rc.Status != StatusPlanned {
			problems = append(problems, fmt.Sprintf("%s: invalid status %q (want %q or %q)", rc.ID, rc.Status, StatusImplemented, StatusPlanned))
		}
		ds, err := parseDialects(rc.Dialects, raw.Dialects)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rc.ID, err))
			continue
		}
		for _, id := range ds {
			if !c.dialectIDs[id] {
				problems = append(problems, fmt.Sprintf("%s: unknown dialect %q", rc.ID, id))
			}
		}
		c.Constructs = append(c.Constructs, Construct{
			ID: rc.ID, Area: rc.Area, Kind: rc.Kind, Node: rc.Node, Status: rc.Status, Dialects: ds,
		})
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s: %d problem(s):\n  - %s", path, len(problems), strings.Join(problems, "\n  - "))
	}
	return c, nil
}

type rawFunctionSnapshot struct {
	Dialect       string          `json:"dialect"`
	Source        string          `json:"source"`
	HarvestedAt   string          `json:"harvested_at"`
	ServerVersion string          `json:"server_version"`
	Functions     json.RawMessage `json:"functions"`
}

// countArrayElements counts the top-level elements of a JSON array without
// building them, so validating a harvested snapshot costs one decode pass
// instead of one allocation per entry (Oracle snapshots carry thousands).
func countArrayElements(raw []byte) (int, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return 0, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	tok, err := dec.Token()
	if err != nil {
		return 0, fmt.Errorf("functions: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return 0, errors.New("functions: must be a JSON array")
	}
	count, depth := 0, 0
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return 0, errors.New("functions: unexpected end of array")
			}
			return 0, fmt.Errorf("functions: %w", err)
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{', '[':
				if depth == 0 {
					count++
				}
				depth++
			case '}', ']':
				if depth == 0 {
					return count, nil // outer array closed
				}
				depth--
			}
			continue
		}
		if depth == 0 {
			count++ // scalar element
		}
	}
}

// FunctionSummary describes one dialect's harvested function inventory.
type FunctionSummary struct {
	Dialect       string
	Harvested     bool
	Count         int
	Source        string
	HarvestedAt   string
	ServerVersion string
	File          string
}

// LoadFunctions reads optional harvested snapshots from catalog/functions/.
// Dialects without a snapshot get a row with Harvested=false.
func LoadFunctions(root string, c *Catalog) ([]FunctionSummary, error) {
	dir := filepath.Join(root, "catalog", "functions")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	found := make(map[string]FunctionSummary)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var snap rawFunctionSnapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		count, err := countArrayElements(snap.Functions)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !c.HasDialect(snap.Dialect) {
			return nil, fmt.Errorf("%s: unknown dialect %q", path, snap.Dialect)
		}
		if _, dup := found[snap.Dialect]; dup {
			return nil, fmt.Errorf("%s: duplicate function snapshot for dialect %q", path, snap.Dialect)
		}
		found[snap.Dialect] = FunctionSummary{
			Dialect:       snap.Dialect,
			Harvested:     true,
			Count:         count,
			Source:        snap.Source,
			HarvestedAt:   snap.HarvestedAt,
			ServerVersion: snap.ServerVersion,
			File:          e.Name(),
		}
	}
	out := make([]FunctionSummary, 0, len(c.Dialects))
	for _, d := range c.Dialects {
		if s, ok := found[d.ID]; ok {
			out = append(out, s)
		} else {
			out = append(out, FunctionSummary{Dialect: d.ID})
		}
	}
	return out, nil
}

type rawTypeSnapshot struct {
	Dialect       string          `json:"dialect"`
	Source        string          `json:"source"`
	HarvestedAt   string          `json:"harvested_at"`
	ServerVersion string          `json:"server_version"`
	Types         json.RawMessage `json:"types"`
}

// TypeSummary describes one dialect's harvested data-type inventory.
type TypeSummary struct {
	Dialect       string
	Harvested     bool
	Count         int
	Source        string
	HarvestedAt   string
	ServerVersion string
	File          string
}

// LoadTypes reads optional harvested snapshots from catalog/types/. Dialects
// without a snapshot get a row with Harvested=false (e.g. Oracle until its
// data dictionary type list is verified, or SQLite's static STRICT-type list
// when committed).
func LoadTypes(root string, c *Catalog) ([]TypeSummary, error) {
	dir := filepath.Join(root, "catalog", "types")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	found := make(map[string]TypeSummary)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var snap rawTypeSnapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		count, err := countArrayElements(snap.Types)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !c.HasDialect(snap.Dialect) {
			return nil, fmt.Errorf("%s: unknown dialect %q", path, snap.Dialect)
		}
		if _, dup := found[snap.Dialect]; dup {
			return nil, fmt.Errorf("%s: duplicate type snapshot for dialect %q", path, snap.Dialect)
		}
		found[snap.Dialect] = TypeSummary{
			Dialect:       snap.Dialect,
			Harvested:     true,
			Count:         count,
			Source:        snap.Source,
			HarvestedAt:   snap.HarvestedAt,
			ServerVersion: snap.ServerVersion,
			File:          e.Name(),
		}
	}
	out := make([]TypeSummary, 0, len(c.Dialects))
	for _, d := range c.Dialects {
		if s, ok := found[d.ID]; ok {
			out = append(out, s)
		} else {
			out = append(out, TypeSummary{Dialect: d.ID})
		}
	}
	return out, nil
}

type rawCodegenMap struct {
	Dialect string `json:"dialect"`
	Note    string `json:"note"`
	Default string `json:"default"`
	Types   []struct {
		SQL     string   `json:"sql"`
		Go      string   `json:"go"`
		Imports []string `json:"imports"`
	} `json:"types"`
}

// CodegenMapSummary describes one dialect's SQL -> Go type map
// (catalog/codegen/<dialect>.json), consumed by cmd/squill-gen.
type CodegenMapSummary struct {
	Dialect string
	Defined bool
	Count   int
	File    string
	Default string
}

// LoadCodegenMaps reads and validates codegen type maps from
// catalog/codegen/. Orthogonal to catalog/types/ snapshots, which describe
// server type inventories rather than Go mappings.
func LoadCodegenMaps(root string, c *Catalog) ([]CodegenMapSummary, error) {
	dir := filepath.Join(root, "catalog", "codegen")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	found := make(map[string]CodegenMapSummary)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		var m rawCodegenMap
		if err := dec.Decode(&m); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		var trailing any
		if err := dec.Decode(&trailing); err != io.EOF {
			return nil, fmt.Errorf("%s: unexpected trailing data after JSON object", path)
		}
		if !c.HasDialect(m.Dialect) {
			return nil, fmt.Errorf("%s: unknown dialect %q", path, m.Dialect)
		}
		if _, dup := found[m.Dialect]; dup {
			return nil, fmt.Errorf("%s: duplicate type map for dialect %q", path, m.Dialect)
		}
		// Validate with the same parser the generator uses, so catalog CI can
		// never accept a map that squill-gen rejects (normalization, Go type
		// syntax, import allowlist and defaults all live in one place).
		if _, err := gen.ParseTypeMap(data); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		found[m.Dialect] = CodegenMapSummary{
			Dialect: m.Dialect,
			Defined: true,
			Count:   len(m.Types),
			File:    e.Name(),
			Default: m.Default,
		}
	}
	out := make([]CodegenMapSummary, 0, len(c.Dialects))
	for _, d := range c.Dialects {
		if s, ok := found[d.ID]; ok {
			out = append(out, s)
		} else {
			out = append(out, CodegenMapSummary{Dialect: d.ID})
		}
	}
	return out, nil
}

type AreaStat struct {
	Area        string
	Total       int
	Implemented int
	Planned     int
	Percent     float64
}

type DialectStat struct {
	ID          string
	Name        string
	Total       int
	Implemented int
	Planned     int
	Percent     float64
}

type PlannedItem struct {
	ID       string
	Area     string
	Node     string
	Kind     string
	Dialects string
}

type Report struct {
	Total        int
	Implemented  int
	Planned      int
	Percent      float64
	DialectCount int
	Areas        []AreaStat
	Dialects     []DialectStat
	PlannedItems []PlannedItem
	Functions    []FunctionSummary
}

func pct(done, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(done) * 100 / float64(total)
}

// BuildReport aggregates catalog + function summary into the report shown by
// cmd/catalog and rendered on the Pages dashboard.
func BuildReport(c *Catalog, fns []FunctionSummary) Report {
	r := Report{
		Total:        len(c.Constructs),
		DialectCount: len(c.Dialects),
		Functions:    fns,
	}

	areaCounts := make(map[string]*AreaStat)
	areaRank := make(map[string]int, len(areaOrder))
	for i, a := range areaOrder {
		areaRank[a] = i
	}
	dialectIdx := make(map[string]int, len(c.Dialects))
	for i, d := range c.Dialects {
		dialectIdx[d.ID] = i
		r.Dialects = append(r.Dialects, DialectStat{ID: d.ID, Name: d.Name})
	}

	for _, ct := range c.Constructs {
		as := areaCounts[ct.Area]
		if as == nil {
			as = &AreaStat{Area: ct.Area}
			areaCounts[ct.Area] = as
		}
		as.Total++
		if ct.Status == StatusImplemented {
			r.Implemented++
			as.Implemented++
		} else {
			r.Planned++
			as.Planned++
		}
		for _, id := range ct.Dialects {
			i, ok := dialectIdx[id]
			if !ok {
				continue // validation catches unknown dialects; stay defensive
			}
			r.Dialects[i].Total++
			if ct.Status == StatusImplemented {
				r.Dialects[i].Implemented++
			} else {
				r.Dialects[i].Planned++
			}
		}
		if ct.Status == StatusPlanned {
			r.PlannedItems = append(r.PlannedItems, PlannedItem{
				ID: ct.ID, Area: ct.Area, Node: ct.Node, Kind: ct.Kind, Dialects: strings.Join(ct.Dialects, ", "),
			})
		}
	}
	r.Percent = pct(r.Implemented, r.Total)

	areas := make([]string, 0, len(areaCounts))
	for a := range areaCounts {
		areas = append(areas, a)
	}
	sort.Slice(areas, func(i, j int) bool {
		ri, iok := areaRank[areas[i]]
		rj, jok := areaRank[areas[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		default:
			return areas[i] < areas[j]
		}
	})
	for _, a := range areas {
		as := areaCounts[a]
		as.Percent = pct(as.Implemented, as.Total)
		r.Areas = append(r.Areas, *as)
	}

	for i := range r.Dialects {
		r.Dialects[i].Percent = pct(r.Dialects[i].Implemented, r.Dialects[i].Total)
	}
	sort.SliceStable(r.PlannedItems, func(i, j int) bool {
		ri, rj := areaRank[r.PlannedItems[i].Area], areaRank[r.PlannedItems[j].Area]
		if ri != rj {
			return ri < rj
		}
		return r.PlannedItems[i].ID < r.PlannedItems[j].ID
	})
	return r
}
