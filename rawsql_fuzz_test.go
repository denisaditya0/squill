package squill_test

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
)

// FuzzToRawSQLStringLiteral checks the per-dialect string literal rules and
// escaping for arbitrary input. Accepted strings render with quote doubling
// (and MySQL backslash doubling); rejected strings return an error and no SQL.
func FuzzToRawSQLStringLiteral(f *testing.F) {
	f.Add("plain")
	f.Add("o'brien")
	f.Add(`a\b`)
	f.Add("İ")
	f.Add("")
	f.Add("$1 ? ??")
	f.Add("100%_x")
	f.Fuzz(func(t *testing.T, s string) {
		type dcase struct {
			name        string
			d           squill.Dialect
			rejectNul   bool
			rejectSlash bool
			asciiOnly   bool
			mysqlSlash  bool
		}
		cases := []dcase{
			{"postgres", squill.Postgres, true, true, false, false},
			{"mysql", squill.MySQL, true, false, true, true},
			{"sqlite", squill.SQLite, true, false, false, false},
			{"oracle12", squill.Oracle12, true, false, false, false},
			{"oracle11", squill.Oracle11, true, false, false, false},
		}
		for _, c := range cases {
			stmt := squill.New(c.d).RawSQL("SELECT ?", s)
			got, err := squill.ToRawSQL(stmt)

			mustReject := (c.rejectNul && strings.IndexByte(s, 0) >= 0) ||
				(c.rejectSlash && strings.IndexByte(s, '\\') >= 0)
			if c.asciiOnly {
				for i := 0; i < len(s); i++ {
					if s[i] >= 0x80 {
						mustReject = true
						break
					}
				}
			}
			if mustReject {
				if err == nil || got != "" {
					t.Fatalf("%s accepted %q: got %q, err %v", c.name, s, got, err)
				}
				continue
			}
			if err != nil {
				t.Fatalf("%s rejected %q: %v", c.name, s, err)
			}
			want := s
			if c.mysqlSlash {
				want = strings.ReplaceAll(want, `\`, `\\`)
			}
			want = "'" + strings.ReplaceAll(want, "'", "''") + "'"
			if wantSQL := "SELECT " + want; got != wantSQL {
				t.Fatalf("%s(%q) = %q, want %q", c.name, s, got, wantSQL)
			}
		}
	})
}

// FuzzToRawSQLBytes checks that arbitrary byte slices render as the dialect's
// hex/binary literal with only hex digits interpolated.
func FuzzToRawSQLBytes(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0})
	f.Add([]byte{0x00, 0xde, 0xad, 0xbe, 0xef})
	f.Add([]byte("plain"))
	f.Fuzz(func(t *testing.T, data []byte) {
		h := hex.EncodeToString(data)
		cases := []struct {
			name   string
			d      squill.Dialect
			prefix string
			suffix string
		}{
			{"postgres", squill.Postgres, `SELECT E'\\x`, `'::bytea`},
			{"mysql", squill.MySQL, "SELECT X'", "'"},
			{"sqlite", squill.SQLite, "SELECT X'", "'"},
			{"oracle12", squill.Oracle12, "SELECT HEXTORAW('", "')"},
			{"oracle11", squill.Oracle11, "SELECT HEXTORAW('", "')"},
		}
		for _, c := range cases {
			got, err := squill.ToRawSQL(squill.New(c.d).RawSQL("SELECT ?", data))
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if want := c.prefix + h + c.suffix; got != want {
				t.Fatalf("%s(%x) = %q, want %q", c.name, data, got, want)
			}
		}
	})
}
