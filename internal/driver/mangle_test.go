package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"gbc/internal/types"
)

// TestMangleStable (M51 T2, docs/design/0041-c-package-tree.md decision
// 3): C names are the same across builds, and a package's C names depend
// only on the package, not on the rest of the program: x/util compiled
// with the whole samename fixture and with a main that imports nothing
// else gets the same names.
func TestMangleStable(t *testing.T) {
	root := repoRoot(t)
	fixture := filepath.Join(root, "testdata", "pkgs", "run", "samename")
	compile := func(dir string) *Result {
		t.Helper()
		r := CompilePaths([]string{dir})
		if !r.OK() {
			t.Fatalf("%s:\n%s", dir, r.Diags.String())
		}
		return r
	}
	a, b := compile(fixture), compile(fixture)
	if a.C != b.C {
		t.Error("two compiles of the samename fixture differ")
	}
	if len(a.Out.Units) != len(b.Out.Units) {
		t.Fatalf("%d units, then %d", len(a.Out.Units), len(b.Out.Units))
	}
	for i := range a.Out.Units {
		if a.Out.Units[i].Name != b.Out.Units[i].Name || a.Out.Units[i].Src != b.Out.Units[i].Src {
			t.Errorf("unit %d (%s) differs between compiles", i, a.Out.Units[i].Name)
		}
	}

	// x/util alone, under the same module path
	alone := t.TempDir()
	if err := os.CopyFS(filepath.Join(alone, "x", "util"), os.DirFS(filepath.Join(fixture, "x", "util"))); err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(fixture, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	main := `package main

import (
	"fmt"

	"example.com/samename/x/util"
)

func main() {
	f := util.Name
	c := util.Counter()
	fmt.Println(util.Run(), util.Spawn(), f(), c(), util.T{N: 1})
}
`
	for name, data := range map[string][]byte{"go.mod": mod, "main.go": []byte(main)} {
		if err := os.WriteFile(filepath.Join(alone, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	c := compile(alone)
	names := func(src string) []string {
		re := regexp.MustCompile(`\b[FMTG]_` + regexp.QuoteMeta(types.PkgPrefix("example.com/samename/x/util")) + `[A-Za-z0-9_]*`)
		ns := re.FindAllString(src, -1)
		slices.Sort(ns)
		return slices.Compact(ns)
	}
	full, small := names(a.C), names(c.C)
	if len(small) < 6 {
		t.Fatalf("only %d x/util names in the small program: %v", len(small), small)
	}
	if !slices.Equal(full, small) {
		t.Errorf("x/util's C names depend on the program:\nwith the fixture: %v\nalone:            %v", full, small)
	}
}
