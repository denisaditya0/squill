package squill

import (
	"errors"
	"strings"
	"testing"
)

type literalArgExpr struct{}

func (literalArgExpr) writeSQL(c *ctx) { c.args = append(c.args, "leak") }

func TestRenderLiteralRejectsBoundArgs(t *testing.T) {
	_, err := renderLiteral(Postgres, literalArgExpr{})
	if err == nil || !strings.Contains(err.Error(), "bound arguments were emitted in literal mode") {
		t.Fatalf("err = %v, want internal bound-args error", err)
	}
}

func TestWriteSubquerySQLNil(t *testing.T) {
	c := newCtx(Postgres, 16)
	writeSubquerySQL(c, nil)
	if c.err == nil || !strings.Contains(c.err.Error(), "subquery is nil") {
		t.Fatalf("err = %v, want nil subquery error", c.err)
	}
}

func TestCompilePaginationExistingErrorShortCircuits(t *testing.T) {
	c := newCtx(Postgres, 16)
	want := errors.New("existing render failure")
	c.err = want
	called := false
	c.writePaginated(nil, nil, func(*ctx) { called = true })
	if !errors.Is(c.err, want) {
		t.Errorf("err = %v, want existing error", c.err)
	}
	if called {
		t.Error("paginated core ran after an existing error")
	}
}
