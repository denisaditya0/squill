package pg

import "github.com/denisaditya0/squill"

// PostgreSQL-specific column types (NativeType values) for CreateTable/Column
// and Cast. Use them with the PostgreSQL dialect: squill.JSON already renders
// JSONB on PostgreSQL, while JSON here is PostgreSQL's text-storing json type.
var (
	JSON        = squill.NativeType("json")
	JSONB       = squill.NativeType("jsonb")
	INET        = squill.NativeType("inet")
	CIDR        = squill.NativeType("cidr")
	MACADDR     = squill.NativeType("macaddr")
	MACADDR8    = squill.NativeType("macaddr8")
	TSVECTOR    = squill.NativeType("tsvector")
	TSQUERY     = squill.NativeType("tsquery")
	INTERVAL    = squill.NativeType("interval")
	MONEY       = squill.NativeType("money")
	XML         = squill.NativeType("xml")
	BIT         = squill.NativeType("bit")
	VARBIT      = squill.NativeType("varbit")
	INT4RANGE   = squill.NativeType("int4range")
	INT8RANGE   = squill.NativeType("int8range")
	NUMRANGE    = squill.NativeType("numrange")
	DATERANGE   = squill.NativeType("daterange")
	TSTZRANGE   = squill.NativeType("tstzrange")
	TextArray   = squill.NativeType("text[]")
	IntArray    = squill.NativeType("integer[]")
	BigIntArray = squill.NativeType("bigint[]")
	UUIDArray   = squill.NativeType("uuid[]")
	JSONBArray  = squill.NativeType("jsonb[]")
)
