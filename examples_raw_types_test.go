package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
)

func Example_queriesRawSQL() {
	orders := squill.T("orders")

	fmt.Println("rawExpr:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(squill.Raw("price * ?", int64(2))).From(orders)
	})
	fmt.Println("rawSQL:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.RawSQL("SELECT ? AS x, ?? AS q", int64(7))
	})
	// Output:
	// rawExpr:
	// postgresql: SELECT price * $1 FROM "orders" | args=[2]
	// mysql: SELECT price * ? FROM `orders` | args=[2]
	// sqlite: SELECT price * ? FROM "orders" | args=[2]
	// oracle (12c+): SELECT price * :1 FROM "orders" | args=[2]
	// oracle (11g): SELECT price * :1 FROM "orders" | args=[2]
	// rawSQL:
	// postgresql: SELECT $1 AS x, ? AS q | args=[7]
	// mysql: SELECT ? AS x, ? AS q | args=[7]
	// sqlite: SELECT ? AS x, ? AS q | args=[7]
	// oracle (12c+): SELECT :1 AS x, ? AS q | args=[7]
	// oracle (11g): SELECT :1 AS x, ? AS q | args=[7]
}

func Example_queriesTypes() {
	fmt.Println("logical:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateTable("t").
			Column("a", squill.Bool).
			Column("b", squill.SmallInt).
			Column("c", squill.Int32).
			Column("d", squill.BigInt).
			Column("e", squill.Float64).
			Column("f", squill.Decimal(10, 2)).
			Column("g", squill.Text).
			Column("h", squill.Char(5)).
			Column("i", squill.VarChar(20)).
			Column("j", squill.Bytes).
			Column("k", squill.Date).
			Column("l", squill.Timestamp).
			Column("m", squill.TimestampTZ).
			Column("n", squill.UUID).
			Column("o", squill.JSON)
	})
	fmt.Println("extra:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateTable("t").
			Column("a", squill.Time).
			Column("b", squill.TimeTZ).
			Column("c", squill.Bit(8)).
			Column("d", squill.IntervalType)
	})
	// Output:
	// logical:
	// postgresql: CREATE TABLE "t" ("a" BOOLEAN, "b" SMALLINT, "c" INTEGER, "d" BIGINT, "e" DOUBLE PRECISION, "f" NUMERIC(10,2), "g" TEXT, "h" CHAR(5), "i" VARCHAR(20), "j" BYTEA, "k" DATE, "l" TIMESTAMP, "m" TIMESTAMPTZ, "n" UUID, "o" JSONB)
	// mysql: CREATE TABLE `t` (`a` BOOLEAN, `b` SMALLINT, `c` INT, `d` BIGINT, `e` DOUBLE, `f` DECIMAL(10,2), `g` LONGTEXT, `h` CHAR(5), `i` VARCHAR(20), `j` BLOB, `k` DATE, `l` DATETIME(6), `m` TIMESTAMP, `n` CHAR(36), `o` JSON)
	// sqlite: CREATE TABLE "t" ("a" INTEGER, "b" INTEGER, "c" INTEGER, "d" INTEGER, "e" REAL, "f" NUMERIC(10,2), "g" TEXT, "h" TEXT, "i" TEXT, "j" BLOB, "k" TEXT, "l" TEXT, "m" TEXT, "n" TEXT, "o" TEXT)
	// oracle (12c+): CREATE TABLE "t" ("a" NUMBER(1), "b" NUMBER(5), "c" NUMBER(10), "d" NUMBER(19), "e" BINARY_DOUBLE, "f" NUMBER(10,2), "g" CLOB, "h" CHAR(5), "i" VARCHAR2(20), "j" BLOB, "k" DATE, "l" TIMESTAMP, "m" TIMESTAMP WITH TIME ZONE, "n" RAW(16), "o" CLOB)
	// oracle (11g): CREATE TABLE "t" ("a" NUMBER(1), "b" NUMBER(5), "c" NUMBER(10), "d" NUMBER(19), "e" BINARY_DOUBLE, "f" NUMBER(10,2), "g" CLOB, "h" CHAR(5), "i" VARCHAR2(20), "j" BLOB, "k" DATE, "l" TIMESTAMP, "m" TIMESTAMP WITH TIME ZONE, "n" RAW(16), "o" CLOB)
	// extra:
	// postgresql: CREATE TABLE "t" ("a" TIME, "b" TIMETZ, "c" BIT(8), "d" INTERVAL)
	// mysql: error: squill: column type is not supported by dialect mysql
	// sqlite: error: squill: column type is not supported by dialect sqlite
	// oracle (12c+): error: squill: column type is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: column type is not supported by dialect oracle (11g)
}
