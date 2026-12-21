package sqlite

import "github.com/denisaditya0/squill"

// SQLite STRICT-table column types (NativeType values). Outside STRICT tables
// SQLite accepts arbitrary type names and derives an affinity from them
// (https://sqlite.org/datatype3.html); these names are exact for STRICT tables.
var (
	StrictInt     = squill.NativeType("INT")
	StrictInteger = squill.NativeType("INTEGER")
	StrictReal    = squill.NativeType("REAL")
	StrictText    = squill.NativeType("TEXT")
	StrictBlob    = squill.NativeType("BLOB")
	StrictAny     = squill.NativeType("ANY")
)
