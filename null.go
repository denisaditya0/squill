package squill

// nullExpr renders the SQL keyword NULL with no bound argument. It carries no
// dialect data: the keyword is the same in every built-in dialect.
type nullExpr struct{}

func (nullExpr) writeSQL(c *ctx) { c.write("NULL") }

// Null returns a typed SQL NULL literal, not a bound nil:
//
//	NewCase[float64](nil).When(cond, secs).ElseNull() // ELSE NULL, no extra bind
//	db.Select(squill.Coalesce(squill.Null[string](), "n/a"))
//
// Use it where a bound nil parameter is unwanted or rejected. Val[T] and a nil
// value bind a parameter that is NULL; Null emits the keyword, so the
// statement's argument count does not grow.
func Null[T any]() Value[T] { return NewValue[T](nullExpr{}) }
