package schema

import "testing"

// TestSQLASTKindAndExpr exercises the AST marker methods so the statement and
// expression node surfaces stay covered and any new node type is forced to
// implement both.
func TestSQLASTKindAndExpr(t *testing.T) {
	kinds := []struct {
		s    SQLStmt
		want StmtKind
	}{
		{&SelectStmt{}, StmtSelect},
		{&InsertStmt{}, StmtInsert},
		{&UpdateStmt{}, StmtUpdate},
		{&DeleteStmt{}, StmtDelete},
		{&ValuesStmt{}, StmtValues},
	}
	for _, k := range kinds {
		if got := k.s.Kind(); got != k.want {
			t.Errorf("Kind() = %v, want %v", got, k.want)
		}
	}

	exprs := []Expr{
		LiteralExpr{},
		ParamExpr{},
		ColumnExpr{},
		BinaryExpr{},
		UnaryExpr{},
		FuncExpr{},
		CaseExpr{},
		CastExpr{},
		SubqueryExpr{},
		InExpr{},
		BetweenExpr{},
		IsExpr{},
		ArrayExpr{},
		ExtractExpr{},
	}
	for _, e := range exprs {
		if e == nil {
			t.Fatal("nil expression in table")
		}
		e.expr() // must not panic; marker method
	}
}
