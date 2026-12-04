package gotest

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// knownDiffs are the fixtures whose outcomes differ under gbc test on
// purpose or for a known gap: per package, the exact differences
// expected (CompareOutcomes' words) and why. A listed difference that
// disappears fails the test too, so the list stays current.
var knownDiffs = map[string]struct {
	reason string
	diffs  []string
}{
	"example.com/calc": {
		"build constraints: tag_gbc_test.go (//go:build gbc) replaces tag_go_test.go under gbc test",
		[]string{"TestUnderGBC: go test did not run it, gbc test PASS", "TestUnderGo: go test PASS, gbc test did not run it"},
	},
	"example.com/discover": {
		"fuzz targets: GBC's testing package has no testing.F (M52 T8, decision needed), so the package's tests do not build",
		[]string{
			"package: go test ok, gbc test build failed",
			"ExampleDouble: go test PASS, gbc test did not run it",
			"FuzzDouble: go test PASS, gbc test did not run it",
			"Test: go test PASS, gbc test did not run it",
			"TestDouble: go test PASS, gbc test did not run it",
			"TestExternal: go test PASS, gbc test did not run it",
			"Test_lower: go test PASS, gbc test did not run it",
			"TestÜber: go test PASS, gbc test did not run it",
		},
	},
}

// parityFixtures are the Go-source fixture modules with test files:
// every module under testdata/gotest, the modules under testdata/gosrc
// with a _test.go file, and gobyexample's testing example (test files
// only, given a go.mod in a copy). Sorted.
func parityFixtures(t *testing.T) []string {
	var mods []string
	ents, err := os.ReadDir("../../testdata/gotest")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if _, err := os.Stat(filepath.Join("../../testdata/gotest", e.Name(), "go.mod")); e.IsDir() && err == nil {
			mods = append(mods, filepath.Join("../../testdata/gotest", e.Name()))
		}
	}
	err = filepath.WalkDir("../../testdata/gosrc", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return err
		}
		for dir := filepath.Dir(p); dir != "../../testdata"; dir = filepath.Dir(dir) {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				if !contains(mods, dir) {
					mods = append(mods, dir)
				}
				break
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	gbe := filepath.Join(t.TempDir(), "gobyexample-testing")
	if err := os.Mkdir(gbe, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("../../testdata/gobyexample/examples/testing-and-benchmarking/main_test.go")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(gbe, "main_test.go"), src, 0o644)
	os.WriteFile(filepath.Join(gbe, "go.mod"), []byte("module gobyexample/testing-and-benchmarking\n\ngo 1.26\n"), 0o644)
	sort.Strings(mods)
	return append(mods, gbe)
}

func contains(s []string, x string) bool {
	for _, e := range s {
		if e == x {
			return true
		}
	}
	return false
}

// TestGoTestParity (M52 T11): go test -json and gbc test -v over each
// Go-source fixture with tests (parityFixtures) give every test,
// subtest, example and fuzz seed run the same outcome (PASS, FAIL,
// SKIP) and every package the same result (ok, FAIL, no test files);
// benchmarks are not run. Differences fail the test, naming the
// package and test, unless knownDiffs lists them.
func TestGoTestParity(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	var mu sync.Mutex
	seen := map[string]bool{}
	t.Run("fixtures", func(t *testing.T) {
		for _, mod := range parityFixtures(t) {
			mod := mod
			t.Run(filepath.Base(mod), func(t *testing.T) {
				t.Parallel()
				res, err := Parity(mod, ParityOptions{Timeout: 2 * time.Minute})
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range res {
					if p.Kind == ParityCrash {
						t.Errorf("%s: the compiler panicked:\n%s", p.Import, p.Diags)
						continue
					}
					want, known := knownDiffs[p.Import]
					mu.Lock()
					seen[p.Import] = true
					mu.Unlock()
					if known {
						if !reflect.DeepEqual(p.Diffs, want.diffs) {
							t.Errorf("%s (known difference: %s): differences\n\t%s\nwant\n\t%s", p.Import, want.reason, strings.Join(p.Diffs, "\n\t"), strings.Join(want.diffs, "\n\t"))
						}
						continue
					}
					for _, d := range p.Diffs {
						t.Errorf("%s: %s", p.Import, d)
					}
					if len(p.Diffs) > 0 && p.Diags != "" {
						t.Logf("%s: gbc test printed\n%s", p.Import, p.Diags)
					}
					t.Logf("%s: %s", p.Import, p.Kind)
				}
			})
		}
	})
	for imp := range knownDiffs {
		if !seen[imp] {
			t.Errorf("knownDiffs lists %s, which no fixture has", imp)
		}
	}
}

// TestCompareOutcomes checks the comparison's words and order.
func TestCompareOutcomes(t *testing.T) {
	got := CompareOutcomes(
		map[string]string{"TestA": "PASS", "TestB": "FAIL", "TestB/sub": "FAIL", "TestC": "SKIP", "ExampleX": "PASS"},
		"FAIL",
		map[string]string{"TestA": "PASS", "TestB": "PASS", "TestC": "SKIP", "TestD": "PASS", "ExampleX": "PASS"},
		"ok")
	want := []string{
		"package: go test FAIL, gbc test ok",
		"TestB: go test FAIL, gbc test PASS",
		"TestB/sub: go test FAIL, gbc test did not run it",
		"TestD: go test did not run it, gbc test PASS",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CompareOutcomes:\n%q\nwant\n%q", got, want)
	}
	if d := CompareOutcomes(nil, "no test files", map[string]string{}, "no test files"); len(d) != 0 {
		t.Errorf("no tests: %q", d)
	}
}
