package gen

import "github.com/denisaditya0/squill/schema"

// Schema is a dialect-neutral description of the objects to generate.
// It aliases the shared schema package model so codegen and migration tooling
// consume the same parsed schema.
type Schema = schema.Schema

// Namespace is a schema/database namespace and its tables.
type Namespace = schema.Namespace

// Table describes one table. Column order is significant.
type Table = schema.Table

// Column describes one column.
type Column = schema.Column

// ForeignKey describes a foreign key constraint.
type ForeignKey = schema.ForeignKey

// Filter selects namespaces and tables.
type Filter = schema.Filter

// SchemaJSONFormat is the only accepted -json document format.
const SchemaJSONFormat = schema.SchemaJSONFormat

// HarvestFormat is the version header of the tab-separated harvest stream.
const HarvestFormat = schema.HarvestFormat

// ParseDDL parses the documented DDL subset into a Schema.
func ParseDDL(src []byte, dialect string) (Schema, error) {
	return schema.ParseDDL(src, dialect)
}

// MergeSchemas appends the tables of add to base.
func MergeSchemas(base, add Schema) (Schema, error) {
	return schema.MergeSchemas(base, add)
}

// ParseSchemaJSON decodes a squill-schema/1 document.
func ParseSchemaJSON(data []byte) (Schema, error) {
	return schema.ParseSchemaJSON(data)
}

// ParseSchemaDocument accepts either squill-schema/1 JSON or squill-harvest/1 TSV.
func ParseSchemaDocument(src []byte, dialect string) (Schema, error) {
	return schema.ParseSchemaDocument(src, dialect)
}

// ParseHarvest parses a squill-harvest/1 stream.
func ParseHarvest(src []byte, dialect string) (Schema, error) {
	return schema.ParseHarvest(src, dialect)
}
