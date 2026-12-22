package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

// TestMySQLLiteralMultibyteSafety pins the legacy-charset hardening: a client
// charset such as GBK can encode a character whose trailing byte is 0x5c
// (backslash). Doubling that byte would consume the closing quote, so MySQL
// inline literals are ASCII-only and fail closed instead.
func TestMySQLLiteralMultibyteSafety(t *testing.T) {
	for _, v := range []string{
		"\xbf\x5c", // GBK character ending in a backslash byte
		"\xbf\x27", // trailing quote byte
		"café",     // any non-ASCII text
		"\x81\x30", // SJIS byte pair
	} {
		q := mysql.Default.CreateTable("t").Column("c", squill.Text).Default(v)
		if _, _, err := q.ToSQL(); err == nil || !strings.Contains(err.Error(), "ASCII") {
			t.Errorf("MySQL default %q = err %v, want ASCII-only rejection", v, err)
		}
	}

	// ASCII escaping is unchanged: quote doubled, backslash doubled.
	check(t, "mysql ascii default", mysql.Default.CreateTable("t").Column("c", squill.Text).Default("a'b\\c"),
		"CREATE TABLE `t` (`c` LONGTEXT DEFAULT 'a''b\\\\c')", nil)

	// MySQL literal StringAgg separators go through the same guard.
	users := squill.T("users")
	usersName := squill.NewField[string](users, "name")
	if _, _, err := mysql.Default.Select(squill.StringAgg(usersName, "café")).From(users).ToSQL(); err == nil ||
		!strings.Contains(err.Error(), "ASCII") {
		t.Errorf("MySQL StringAgg separator = err %v, want ASCII-only rejection", err)
	}

	// Other dialects use SQL-standard quote doubling, which is multibyte-safe.
	check(t, "pg unicode default", pg.Default.CreateTable("t").Column("c", squill.Text).Default("café"),
		`CREATE TABLE "t" ("c" TEXT DEFAULT 'café')`, nil)
}
