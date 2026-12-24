package squill

import "testing"

func TestSameDialectFamilyNilOperands(t *testing.T) {
	if sameDialectFamily(nil, Postgres) {
		t.Error("sameDialectFamily(nil, Postgres) = true, want false")
	}
	if sameDialectFamily(Postgres, nil) {
		t.Error("sameDialectFamily(Postgres, nil) = true, want false")
	}
	if sameDialectFamily(nil, nil) {
		t.Error("sameDialectFamily(nil, nil) = true, want false")
	}
}
