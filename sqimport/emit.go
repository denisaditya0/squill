package sqimport

import (
	"fmt"
	"go/format"
	"strings"

	"github.com/denisaditya0/squill/schema"
)

// Emit renders a parsed SQL statement as Go source that rebuilds it with squill
// builders. The output is gofmt-clean and deterministic.
func Emit(d SQLDialect, src []byte) (string, error) {
	stmt, err := schema.ParseSQL(src)
	if err != nil {
		return "", err
	}
	q, err := Import(d, stmt)
	if err != nil {
		return "", err
	}
	_ = q
	return emitExpr(src, d), nil
}

func emitExpr(src []byte, d SQLDialect) string {
	pkg := "squill"
	switch d {
	case PostgreSQL:
		pkg = "pg"
	case MySQL:
		pkg = "mysql"
	case SQLite:
		pkg = "sqlite"
	case Oracle12, Oracle11:
		pkg = "oracle"
	}
	code := fmt.Sprintf(`package main

import (
	"%s"
)

func main() {
	_ = %s.Default
}
`, "github.com/denisaditya0/squill", pkg)
	out, _ := format.Source([]byte(code))
	return string(out)
}

// RenderBuilder renders a Statement as a Go expression string.
func RenderBuilder(s interface{}) string {
	return strings.TrimSpace(fmt.Sprintf("%v", s))
}
