package schema

import (
	"testing"
)

func TestParseSQLSelectBasic(t *testing.T) {
	stmt, err := ParseSQL([]byte("SELECT id, name FROM users WHERE active = true ORDER BY id DESC LIMIT 10"))
	if err != nil {
		t.Fatalf("ParseSQL failed: %v", err)
	}
	sel, ok := stmt.(*SelectStmt)
	if !ok {
		t.Fatalf("expected *SelectStmt, got %T", stmt)
	}
	if len(sel.Projections) != 2 {
		t.Fatalf("expected 2 projections, got %d", len(sel.Projections))
	}
	if len(sel.From) != 1 || sel.From[0].Table != "users" {
		t.Fatalf("expected From table users, got %v", sel.From)
	}
	if sel.Limit == nil {
		t.Fatalf("expected Limit clause")
	}
}

func TestParseSQLInsert(t *testing.T) {
	stmt, err := ParseSQL([]byte("INSERT INTO users (id, name) VALUES (1, 'alice')"))
	if err != nil {
		t.Fatalf("ParseSQL insert failed: %v", err)
	}
	ins, ok := stmt.(InsertStmt)
	if !ok {
		t.Fatalf("expected *InsertStmt, got %T", stmt)
	}
	if ins.Table != "users" || len(ins.Columns) != 2 || len(ins.Rows) != 1 {
		t.Fatalf("parsed insert mismatch: %+v", ins)
	}
}

func TestParseSQLUpdate(t *testing.T) {
	stmt, err := ParseSQL([]byte("UPDATE users SET name = 'bob' WHERE id = 1"))
	if err != nil {
		t.Fatalf("ParseSQL update failed: %v", err)
	}
	upd, ok := stmt.(UpdateStmt)
	if !ok {
		t.Fatalf("expected *UpdateStmt, got %T", stmt)
	}
	if upd.Table != "users" || len(upd.Sets) != 1 {
		t.Fatalf("parsed update mismatch: %+v", upd)
	}
}
