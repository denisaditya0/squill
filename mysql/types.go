package mysql

import "github.com/denisaditya0/squill"

// MySQL-specific column types (NativeType values) for CreateTable/Column and
// Cast. Use them with the MySQL dialect. squill.JSON already renders JSON on
// MySQL and squill.BigInt renders BIGINT; these cover types without a logical
// squill equivalent.
var (
	TINYINT            = squill.NativeType("TINYINT")
	MEDIUMINT          = squill.NativeType("MEDIUMINT")
	TINYTEXT           = squill.NativeType("TINYTEXT")
	MEDIUMTEXT         = squill.NativeType("MEDIUMTEXT")
	LONGTEXT           = squill.NativeType("LONGTEXT")
	TINYBLOB           = squill.NativeType("TINYBLOB")
	MEDIUMBLOB         = squill.NativeType("MEDIUMBLOB")
	LONGBLOB           = squill.NativeType("LONGBLOB")
	DATETIME           = squill.NativeType("DATETIME")
	YEAR               = squill.NativeType("YEAR")
	BIT                = squill.NativeType("BIT")
	Uint32             = squill.NativeType("INT UNSIGNED")
	Uint64             = squill.NativeType("BIGINT UNSIGNED")
	GEOMETRY           = squill.NativeType("GEOMETRY")
	POINT              = squill.NativeType("POINT")
	LINESTRING         = squill.NativeType("LINESTRING")
	POLYGON            = squill.NativeType("POLYGON")
	MULTIPOINT         = squill.NativeType("MULTIPOINT")
	MULTILINESTRING    = squill.NativeType("MULTILINESTRING")
	MULTIPOLYGON       = squill.NativeType("MULTIPOLYGON")
	GEOMETRYCOLLECTION = squill.NativeType("GEOMETRYCOLLECTION")
)
