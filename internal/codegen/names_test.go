package codegen

import "testing"

func TestGoName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"users", "Users"},
		{"user_accounts", "UserAccounts"},
		{"user_id", "UserID"},
		{"api_keys", "APIKeys"},
		{"uuid", "UUID"},
		{"jsonb_doc", "JSONBDoc"},
		{"1st_place", "T1stPlace"},
		{"weird name!", "WeirdName"},
		{"", ""},
		{"___", ""},
	}
	for _, c := range cases {
		if got := GoName(c.in); got != c.want {
			t.Errorf("GoName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestGoNameStableCase(t *testing.T) {
	// Cases differ in source case but must produce identical Go names, which
	// keeps output deterministic across dialects.
	for _, pair := range [][2]string{
		{"users", "USERS"},
		{"Users", "uSERS"},
	} {
		if a, b := GoName(pair[0]), GoName(pair[1]); a != b {
			t.Errorf("GoName(%q)=%q and GoName(%q)=%q differ", pair[0], a, pair[1], b)
		}
	}
}

func TestAliasName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"ltree", "Ltree"},
		{"vector(3)", "Vector3"},
		{"geometry(Point,4326)", "GeometryPoint4326"},
		{"", "Native"},
	}
	for _, c := range cases {
		if got := AliasName(c.in); got != c.want {
			t.Errorf("AliasName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
