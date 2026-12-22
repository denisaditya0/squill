package codegen

import (
	"strings"
	"testing"
)

const testTypeMap = `{
  "dialect": "postgresql",
  "default": "alias",
  "types": [
    { "sql": "bigint", "go": "int64" },
    { "sql": "text", "go": "string" },
    { "sql": "numeric", "go": "string" },
    { "sql": "timestamptz", "go": "time.Time", "imports": ["time"] },
    { "sql": "timestamp with time zone", "go": "time.Time", "imports": ["time"] },
    { "sql": "jsonb", "go": "json.RawMessage", "imports": ["encoding/json"] }
  ]
}`

func mustParseTypeMap(t *testing.T, src string) *TypeMap {
	t.Helper()
	m, err := ParseTypeMap([]byte(src))
	if err != nil {
		t.Fatalf("ParseTypeMap: %v", err)
	}
	return m
}

func TestTypeMapLookup(t *testing.T) {
	m := mustParseTypeMap(t, testTypeMap)
	cases := []struct {
		in      string
		want    string
		imports int
	}{
		{"bigint", "int64", 0},
		{"BIGINT ", "int64", 0},
		{"numeric(12,2)", "string", 0},
		{"timestamptz", "time.Time", 1},
		{"timestamp(6) with time zone", "time.Time", 1},
		{"text[]", "[]string", 0},
		{"bigint[][]", "[][]int64", 0},
	}
	for _, c := range cases {
		got, imports, ok := m.Lookup(c.in)
		if !ok {
			t.Errorf("Lookup(%q): not found", c.in)
			continue
		}
		if got != c.want {
			t.Errorf("Lookup(%q) = %q, want %q", c.in, got, c.want)
		}
		if len(imports) != c.imports {
			t.Errorf("Lookup(%q) imports = %v, want %d", c.in, imports, c.imports)
		}
	}
	if _, _, ok := m.Lookup("geometry(Point,4326)"); ok {
		t.Error("Lookup(geometry) unexpectedly resolved")
	}
}

func TestTypeMapUnknown(t *testing.T) {
	m := mustParseTypeMap(t, testTypeMap)
	if got, alias := m.Unknown("ltree"); got != "Ltree" || alias != "Ltree" {
		t.Errorf("Unknown(ltree) = %q/%q, want Ltree/Ltree", got, alias)
	}
	if got, alias := m.Unknown("ltree[]"); got != "[]Ltree" || alias != "Ltree" {
		t.Errorf("Unknown(ltree[]) = %q/%q, want []Ltree/Ltree", got, alias)
	}
	bytesMap := mustParseTypeMap(t, strings.Replace(testTypeMap, `"alias"`, `"bytes"`, 1))
	if got, alias := bytesMap.Unknown("ltree"); got != "[]byte" || alias != "" {
		t.Errorf("Unknown(ltree) bytes style = %q/%q, want []byte/\"\"", got, alias)
	}
}

func TestParseTypeMapErrors(t *testing.T) {
	cases := map[string]string{
		"missing dialect":  `{"types":[{"sql":"a","go":"string"}]}`,
		"no types":         `{"dialect":"postgresql","types":[]}`,
		"bad default":      `{"dialect":"postgresql","default":"magic","types":[{"sql":"a","go":"string"}]}`,
		"missing go":       `{"dialect":"postgresql","types":[{"sql":"a"}]}`,
		"duplicate":        `{"dialect":"postgresql","types":[{"sql":"a","go":"string"},{"sql":"A","go":"string"}]}`,
		"bad import":       `{"dialect":"postgresql","types":[{"sql":"a","go":"big.Int","imports":["math/big"]}]}`,
		"unknown field":    `{"dialect":"postgresql","types":[{"sql":"a","go":"string"}],"extra":1}`,
		"trailing garbage": `{"dialect":"postgresql","types":[{"sql":"a","go":"string"}]} {}`,
	}
	for name, src := range cases {
		if _, err := ParseTypeMap([]byte(src)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestLoadTypeMapRepoData(t *testing.T) {
	// The committed maps must parse and stay aligned with the catalog.
	for _, dialect := range []string{"postgresql", "mysql", "sqlite", "oracle12", "oracle11"} {
		m, err := LoadTypeMap("../../catalog/codegen/" + dialect + ".json")
		if err != nil {
			t.Fatalf("%s: %v", dialect, err)
		}
		if m.Dialect != dialect {
			t.Errorf("%s: dialect = %q", dialect, m.Dialect)
		}
	}
}
