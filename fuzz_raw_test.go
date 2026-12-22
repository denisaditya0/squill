package squill_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
)

// FuzzRawPlaceholders checks the Raw placeholder contract: every unescaped "?"
// consumes one bound argument, "??" is a literal "?", and a mismatch in either
// direction is an error — never silently re-positioned arguments.
func FuzzRawPlaceholders(f *testing.F) {
	f.Add("a = ?", 1)
	f.Add("a = ??", 0)
	f.Add("? + ?", 2)
	f.Add("json ? 'k'", 0)
	f.Add("? ?? ?", 2)
	f.Fuzz(func(t *testing.T, sql string, n int) {
		if n < 0 || n > 6 {
			t.Skip()
		}
		args := make([]any, n)
		for i := range args {
			args[i] = i
		}

		wantPlaceholders := 0
		for i := 0; i < len(sql); i++ {
			if sql[i] != '?' {
				continue
			}
			if i+1 < len(sql) && sql[i+1] == '?' {
				i++
				continue
			}
			wantPlaceholders++
		}

		rendered, outArgs, err := squill.New(squill.Postgres).
			Select(squill.Raw(sql, args...)).ToSQL()

		if wantPlaceholders != n {
			if err == nil {
				t.Fatalf("Raw(%q, %d args): want placeholder/arg mismatch error", sql, n)
			}
			return
		}
		if err != nil {
			t.Fatalf("Raw(%q, %d args): unexpected error: %v", sql, n, err)
		}
		if len(outArgs) != n {
			t.Fatalf("Raw(%q, %d args): bound %d args", sql, n, len(outArgs))
		}
		if n > 0 {
			last := "$" + strconv.Itoa(n)
			if !strings.Contains(rendered, last) {
				t.Fatalf("Raw(%q, %d args) = %q, want %s placeholder", sql, n, rendered, last)
			}
		}
	})
}
