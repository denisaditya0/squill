package gen

import "testing"

func TestReadOnlyStatement(t *testing.T) {
	cases := map[string]string{
		"postgresql": "SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY",
		"mysql":      "SET SESSION TRANSACTION READ ONLY",
		"sqlite":     "PRAGMA query_only = ON",
		"oracle12":   "SET TRANSACTION READ ONLY",
		"oracle11":   "SET TRANSACTION READ ONLY",
	}
	for dialect, want := range cases {
		got, err := readOnlyStatement(dialect)
		if err != nil || got != want {
			t.Errorf("readOnlyStatement(%q) = %q, %v; want %q", dialect, got, err, want)
		}
	}
	if _, err := readOnlyStatement("nope"); err == nil {
		t.Error("expected an error for an unknown dialect")
	}
}
