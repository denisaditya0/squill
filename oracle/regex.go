package oracle

import "github.com/denisaditya0/squill"

// RegexpLike renders REGEXP_LIKE(v, pattern) with the pattern bound. On 11g
// REGEXP_LIKE is a condition, so use it in WHERE/HAVING rather than a SELECT
// projection.
func RegexpLike(v any, pattern string) squill.Value[bool] {
	return squill.NewValue[bool](own("oracle.RegexpLike", squill.Func[bool]("REGEXP_LIKE", v, pattern)))
}
