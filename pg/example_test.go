package pg_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func ExampleJSONGetText() {
	users := squill.T("users")
	meta := squill.NewField[string](users, "meta")
	sql, args, err := pg.Default.Select(pg.JSONGetText(meta, "name")).From(users).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT ("users"."meta" ->> $1::text) FROM "users"
	// [name]
}

func ExampleJSONContains() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	meta := squill.NewField[string](users, "meta")
	sql, args, err := pg.Default.Select(id).From(users).
		Where(pg.JSONContains(meta, `{"a":1}`)).
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT "users"."id" FROM "users" WHERE ("users"."meta" @> $1::jsonb)
	// [{"a":1}]
}

func Example_arrayContains() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	name := squill.NewField[string](users, "name")
	sql, args, err := pg.Default.Select(id).From(users).
		Where(pg.ArrayContains(name, squill.Raw(`ARRAY['a']`))).
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT "users"."id" FROM "users" WHERE ("users"."name" @> ARRAY['a'])
	// []
}
