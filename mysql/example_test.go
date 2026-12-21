package mysql_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
)

func ExampleJSONExtract() {
	users := squill.T("users")
	meta := squill.NewField[string](users, "meta")
	sql, args, err := mysql.Default.Select(mysql.JSONExtract(meta, "$.name")).From(users).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT JSON_EXTRACT(`users`.`meta`, ?) FROM `users`
	// [$.name]
}

func ExampleRegexpMatch() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	name := squill.NewField[string](users, "name")
	sql, args, err := mysql.Default.Select(id).From(users).
		Where(mysql.RegexpMatch(name, "^a")).
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT `users`.`id` FROM `users` WHERE REGEXP_LIKE(`users`.`name`, ?)
	// [^a]
}
