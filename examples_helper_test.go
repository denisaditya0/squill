package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
)

// printDialects renders one query for every built-in dialect, so examples show
// dialect differences side by side. It also renders *UnsupportedError results
// as text, which is part of the contract.
func printDialects(build func(*squill.DB) squill.Statement) {
	for _, d := range squill.BuiltinDialects() {
		sql, args, err := build(squill.New(d)).ToSQL()
		if err != nil {
			fmt.Printf("%s: error: %v\n", d.Name(), err)
			continue
		}
		if len(args) > 0 {
			fmt.Printf("%s: %s | args=%v\n", d.Name(), sql, args)
		} else {
			fmt.Printf("%s: %s\n", d.Name(), sql)
		}
	}
}
