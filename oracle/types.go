package oracle

import "github.com/denisaditya0/squill"

// Oracle-specific column types (NativeType values) for CreateTable/Column and
// Cast. Use them with the Oracle dialects. squill.JSON maps to CLOB on Oracle
// 12c/11g (native JSON type is only available on newer releases), so prefer
// CLOB or an explicit NativeType("JSON") on 21c+.
var (
	NUMBER                     = squill.NativeType("NUMBER")
	FLOAT                      = squill.NativeType("FLOAT")
	BINARY_FLOAT               = squill.NativeType("BINARY_FLOAT")
	BINARY_DOUBLE              = squill.NativeType("BINARY_DOUBLE")
	TIMESTAMP                  = squill.NativeType("TIMESTAMP")
	TimestampWithTimeZone      = squill.NativeType("TIMESTAMP WITH TIME ZONE")
	TimestampWithLocalTimeZone = squill.NativeType("TIMESTAMP WITH LOCAL TIME ZONE")
	IntervalYearToMonth        = squill.NativeType("INTERVAL YEAR TO MONTH")
	IntervalDayToSecond        = squill.NativeType("INTERVAL DAY TO SECOND")
	CLOB                       = squill.NativeType("CLOB")
	NCLOB                      = squill.NativeType("NCLOB")
	BLOB                       = squill.NativeType("BLOB")
	BFILE                      = squill.NativeType("BFILE")
	ROWID                      = squill.NativeType("ROWID")
	UROWID                     = squill.NativeType("UROWID")
	XMLTYPE                    = squill.NativeType("XMLTYPE")
)
