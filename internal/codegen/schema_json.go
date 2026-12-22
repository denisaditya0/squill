package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// SchemaJSONFormat is the only accepted -json document format.
const SchemaJSONFormat = "squill-schema/1"

type jsonSchema struct {
	Format     string          `json:"format"`
	Dialect    string          `json:"dialect"`
	Namespaces []jsonNamespace `json:"namespaces"`
}

type jsonNamespace struct {
	Name   string      `json:"name"`
	Tables []jsonTable `json:"tables"`
}

type jsonTable struct {
	Name        string           `json:"name"`
	Columns     []jsonColumn     `json:"columns"`
	PrimaryKey  []string         `json:"primary_key,omitempty"`
	Unique      [][]string       `json:"unique,omitempty"`
	ForeignKeys []jsonForeignKey `json:"foreign_keys,omitempty"`
}

type jsonColumn struct {
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Nullable *bool   `json:"nullable"`
	Default  *string `json:"default,omitempty"`
	Identity bool    `json:"identity,omitempty"`
}

type jsonForeignKey struct {
	Columns    []string `json:"columns"`
	RefTable   string   `json:"ref_table"`
	RefColumns []string `json:"ref_columns,omitempty"`
	OnDelete   string   `json:"on_delete,omitempty"`
}

// ParseSchemaJSON decodes a squill-schema/1 document. Unknown keys are
// rejected so a typo cannot silently drop a column attribute.
func ParseSchemaJSON(data []byte) (Schema, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var raw jsonSchema
	if err := dec.Decode(&raw); err != nil {
		return Schema{}, fmt.Errorf("schema.json: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return Schema{}, fmt.Errorf("schema.json: unexpected trailing data")
	}
	if raw.Format != SchemaJSONFormat {
		return Schema{}, fmt.Errorf("schema.json: unsupported format %q (want %q)", raw.Format, SchemaJSONFormat)
	}
	if len(raw.Namespaces) == 0 {
		return Schema{}, fmt.Errorf("schema.json: no namespaces")
	}
	s := Schema{Dialect: raw.Dialect, Names: make([]Namespace, 0, len(raw.Namespaces))}
	for i, rn := range raw.Namespaces {
		ns := Namespace{Name: rn.Name, Tables: make([]Table, 0, len(rn.Tables))}
		for j, rt := range rn.Tables {
			t := Table{
				Name:        rt.Name,
				PrimaryKey:  copyStrings(rt.PrimaryKey),
				Unique:      copyGroups(rt.Unique),
				Columns:     make([]Column, 0, len(rt.Columns)),
				ForeignKeys: make([]ForeignKey, 0, len(rt.ForeignKeys)),
			}
			for k, rc := range rt.Columns {
				if rc.Nullable == nil {
					return Schema{}, fmt.Errorf("schema.json: namespaces[%d].tables[%d].columns[%d]: missing \"nullable\"", i, j, k)
				}
				col := Column{
					Name:     rc.Name,
					SQLType:  rc.Type,
					Nullable: *rc.Nullable,
					Identity: rc.Identity,
				}
				if rc.Default != nil {
					col.Default = *rc.Default
				}
				t.Columns = append(t.Columns, col)
			}
			for _, fk := range rt.ForeignKeys {
				t.ForeignKeys = append(t.ForeignKeys, ForeignKey{
					Columns:    copyStrings(fk.Columns),
					RefTable:   fk.RefTable,
					RefColumns: copyStrings(fk.RefColumns),
					OnDelete:   strings.ToLower(fk.OnDelete),
				})
			}
			ns.Tables = append(ns.Tables, t)
		}
		s.Names = append(s.Names, ns)
	}
	if err := s.Validate(); err != nil {
		return Schema{}, fmt.Errorf("schema.json: %w", err)
	}
	return s, nil
}

func copyStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}

func copyGroups(in [][]string) [][]string {
	if len(in) == 0 {
		return nil
	}
	out := make([][]string, len(in))
	for i := range in {
		out[i] = copyStrings(in[i])
	}
	return out
}
