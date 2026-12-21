package oracle_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/oracle"
)

func ExampleRegexpLike() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	name := squill.NewField[string](users, "name")
	sql, args, err := oracle.Default.Select(id).From(users).
		Where(oracle.RegexpLike(name, "^a")).
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT "users"."id" FROM "users" WHERE REGEXP_LIKE("users"."name", :1)
	// [^a]
}

func ExampleJSONValue() {
	users := squill.T("users")
	meta := squill.NewField[string](users, "meta")
	sql, _, err := oracle.Default.Select(oracle.JSONValue(meta, "$.name")).From(users).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	// Output:
	// SELECT JSON_VALUE("users"."meta", '$.name') FROM "users"
}
