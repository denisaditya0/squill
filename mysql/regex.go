package mysql

import "github.com/denisaditya0/squill"

// RegexpMatch renders REGEXP_LIKE(v, pattern) with the pattern bound.
func RegexpMatch(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](own("mysql.RegexpMatch", squill.Func[bool]("REGEXP_LIKE", v, pattern)))
}
