package sqlite_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/sqlite"
)

func ExampleJSONExtract() {
	users := squill.T("users")
	meta := squill.NewField[string](users, "meta")
	sql, args, err := sqlite.Default.Select(sqlite.JSONExtract(meta, "$.name")).From(users).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT json_extract("users"."meta", ?) FROM "users"
	// [$.name]
}
