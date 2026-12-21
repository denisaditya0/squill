package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestNativeTypeGrammar(t *testing.T) {
	valid := []string{
		"jsonb", "text[]", "numeric(10,2)[]", "public.mood",
		"timestamp(6) with time zone", "character varying(255)",
		"int4range", "interval day to second", "bit varying(5)", "double precision",
	}
	for _, s := range valid {
		got, err := squill.Postgres.RenderType(squill.NativeType(s))
		if err != nil || got != s {
			t.Errorf("NativeType(%q) = %q, %v; want pass-through", s, got, err)
		}
	}

	// New logical types render in CREATE TABLE across dialects.
	build := func(d squill.Dialect) query {
		return squill.New(d).CreateTable("t").
			Column("a", squill.SmallInt).
			Column("b", squill.Char(10))
	}
	check(t, "smallint/char pg", build(squill.Postgres),
		`CREATE TABLE "t" ("a" SMALLINT, "b" CHAR(10))`, nil)
	check(t, "smallint/char mysql", build(squill.MySQL),
		"CREATE TABLE `t` (`a` SMALLINT, `b` CHAR(10))", nil)
	check(t, "smallint/char sqlite", build(squill.SQLite),
		`CREATE TABLE "t" ("a" INTEGER, "b" TEXT)`, nil)
	check(t, "smallint/char oracle12", build(squill.Oracle12),
		`CREATE TABLE "t" ("a" NUMBER(5), "b" CHAR(10))`, nil)
	check(t, "smallint/char oracle11", build(squill.Oracle11),
		`CREATE TABLE "t" ("a" NUMBER(5), "b" CHAR(10))`, nil)
}

func TestDialectTypeConstants(t *testing.T) {
	// PostgreSQL-specific types, including proxy/array types.
	check(t, "pg jsonb column",
		pg.Default.CreateTable("docs").Column("body", pg.JSONB).Column("tags", pg.TextArray),
		`CREATE TABLE "docs" ("body" jsonb, "tags" text[])`, nil)
	check(t, "pg json vs squill.JSON",
		pg.Default.CreateTable("docs").Column("raw", pg.JSON).Column("mapped", squill.JSON),
		`CREATE TABLE "docs" ("raw" json, "mapped" JSONB)`, nil)
	check(t, "pg specialized types",
		pg.Default.CreateTable("net").Column("addr", pg.INET).Column("doc", pg.TSVECTOR),
		`CREATE TABLE "net" ("addr" inet, "doc" tsvector)`, nil)

	// MySQL-specific types.
	check(t, "mysql types",
		mysql.Default.CreateTable("m").Column("tiny", mysql.TINYINT).Column("u", mysql.Uint32).
			Column("blob", mysql.LONGBLOB).Column("pt", mysql.POINT),
		"CREATE TABLE `m` (`tiny` TINYINT, `u` INT UNSIGNED, `blob` LONGBLOB, `pt` POINT)", nil)

	// SQLite STRICT types.
	check(t, "sqlite strict types",
		sqlite.Default.CreateTable("s").Column("i", sqlite.StrictInt).Column("a", sqlite.StrictAny),
		`CREATE TABLE "s" ("i" INT, "a" ANY)`, nil)

	// Oracle-specific types.
	check(t, "oracle types",
		oracle.Default.CreateTable("o").Column("ts", oracle.TimestampWithTimeZone).
			Column("iv", oracle.IntervalDayToSecond).Column("c", oracle.CLOB),
		`CREATE TABLE "o" ("ts" TIMESTAMP WITH TIME ZONE, "iv" INTERVAL DAY TO SECOND, "c" CLOB)`, nil)
}
