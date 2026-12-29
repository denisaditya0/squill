package squill_test

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

// coverageFloors is the minimum statement coverage for a package directory.
// The empty key is the whole module.
//
// Keys are module-relative package paths, so a new package has to be added here
// deliberately rather than silently diluting the total. Dialect wrappers
// (pg/mysql/sqlite/oracle) and the fakedriver are excluded on purpose: they are
// thin forwarding or fixture code, not logic under test.
var coverageFloors = map[string]float64{
	"":                                                    81,
	"github.com/denisaditya0/squill":                      85,
	"github.com/denisaditya0/squill/exec":                 85,
	"github.com/denisaditya0/squill/gen":                  85,
	"github.com/denisaditya0/squill/schema":               65,
	"github.com/denisaditya0/squill/internal/catalog":     85,
	"github.com/denisaditya0/squill/internal/site":        85,
	"github.com/denisaditya0/squill/internal/sqlcorpus":   85,
	"github.com/denisaditya0/squill/internal/conformance": 85,
	"github.com/denisaditya0/squill/cmd/catalog":          90,
	"github.com/denisaditya0/squill/cmd/squill-gen":       85,
	"github.com/denisaditya0/squill/cmd/sqlcorpus":        85,
	"github.com/denisaditya0/squill/cmd/squill-migrate":   65,
	// cmd/conformance is a thin wrapper like cmd/site: off the cards, because
	// its logic lives in internal/conformance, which is floored above.
}

// TestCoverageFloors enforces the coverage floor table against a profile
// produced by `go test ./... -coverprofile=coverage.out`.
//
// It only runs when SQUILL_COVERAGE_FLOOR=1, which CI sets after generating the
// profile. `go test ./...` never depends on a stale local coverage.out.
func TestCoverageFloors(t *testing.T) {
	if os.Getenv("SQUILL_COVERAGE_FLOOR") != "1" {
		t.Skip("set SQUILL_COVERAGE_FLOOR=1 to enforce floors (CI does)")
	}
	const profile = "coverage.out"
	if _, err := os.Stat(profile); err != nil {
		t.Fatalf("SQUILL_COVERAGE_FLOOR=1 but no %s; run `go test ./... -coverprofile=coverage.out` first", profile)
	}

	cov, total, err := readCoverage(profile)
	if err != nil {
		t.Fatalf("read %s: %v", profile, err)
	}

	for dir, floor := range coverageFloors {
		got, ok := cov[dir]
		if !ok {
			t.Errorf("coverage floor defined for %q but the profile has no statements there", dir)
			continue
		}
		if got < floor {
			t.Errorf("%s coverage = %.1f%%, floor is %.1f%%", displayDir(dir), got, floor)
		}
	}

	// Guard the total too: a package with no floor still counts.
	const totalFloor = 81.0
	if total < totalFloor {
		t.Errorf("module coverage = %.1f%%, floor is %.1f%%", total, totalFloor)
	}
}

func displayDir(dir string) string {
	if dir == "" {
		return "module"
	}
	return dir
}

// readCoverage returns statement coverage per package directory plus the
// module total, parsing the profile directly so statement counts (not the
// average of per-function percentages) decide the number.
func readCoverage(path string) (map[string]float64, float64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	type tally struct{ covered, total int }
	tallies := make(map[string]*tally)
	var moduleTotal, moduleCovered int

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if first {
			first = false
			continue // mode: set | count | atomic
		}
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, 0, &coverageError{path: path, line: line}
		}
		colon := strings.LastIndexByte(fields[0], ':')
		if colon < 0 {
			return nil, 0, &coverageError{path: path, line: line}
		}
		file := fields[0][:colon]
		dir := file
		if i := strings.LastIndexByte(dir, '/'); i >= 0 {
			dir = dir[:i]
		}
		stmts, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, 0, &coverageError{path: path, line: line}
		}
		count, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, 0, &coverageError{path: path, line: line}
		}

		t := tallies[dir]
		if t == nil {
			t = &tally{}
			tallies[dir] = t
		}
		t.total += stmts
		moduleTotal += stmts
		if count > 0 {
			t.covered += stmts
			moduleCovered += stmts
		}
	}
	if err := sc.Err(); err != nil {
		return nil, 0, err
	}
	if moduleTotal == 0 {
		return nil, 0, &coverageError{path: path, line: "no statements in profile"}
	}

	out := make(map[string]float64, len(tallies)+1)
	for dir, t := range tallies {
		out[dir] = 100 * float64(t.covered) / float64(t.total)
	}
	out[""] = 100 * float64(moduleCovered) / float64(moduleTotal)
	return out, out[""], nil
}

type coverageError struct {
	path string
	line string
}

func (e *coverageError) Error() string {
	return e.path + ": cannot parse coverage line " + strconv.Quote(e.line)
}
