package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gbc/internal/codegen"
)

// TestCTreeLayout (M51 T7, docs/design/0041-c-package-tree.md decision
// 1): the C of a program is one unit per Go source file, named by the
// package directory and the file (example.com/m/util/a.c): each
// function, package-level variable and helper of a named type is defined
// in the unit of the file declaring it, main() in the unit of func main,
// and a file above codegen.UnitSplitBytes continues in a#2.c.
func TestCTreeLayout(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.25\n",
		"util/a.go": `package util

// T is declared in a.go: its helpers are defined in a.c.
type T struct{ Name string }

var Hits = 3

func A(n int) int { return n + Hits }
`,
		"util/b.go": `package util

var misses = 2

func B(t T) string {
	f := func() string { return t.Name + "!" }
	return f() + string(rune('0'+misses))
}
`,
		"main.go": `package main

import (
	"fmt"

	"example.com/m/util"
)

func main() {
	fmt.Println(util.A(1), util.B(util.T{Name: "x"}), util.T{Name: "y"})
}
`,
	}
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := CompilePaths([]string{dir})
	if !r.OK() {
		t.Fatal(r.Diags.String())
	}
	units := map[string]string{}
	for _, u := range r.Out.Units {
		if !u.Runtime && !u.Std {
			units[u.Name] = u.Src
		}
	}
	for _, want := range []string{"example.com/m/util/a.c", "example.com/m/util/b.c", "example.com/m/main.c"} {
		if _, ok := units[want]; !ok {
			names := []string{}
			for n := range units {
				names = append(names, n)
			}
			t.Fatalf("no unit %s; units: %v", want, names)
		}
	}
	// where each definition is (a line starting a definition, not a
	// prototype in a header)
	defines := func(src, name string) bool {
		// "T name(...) {" or "T name;" at the start of a line (not extern)
		re := regexp.MustCompile(`(?m)^([^\s#/e][^(;]*|e[^x][^(;]*)\b` + regexp.QuoteMeta(name) + `(\(.*\) \{|;$)`)
		return re.MatchString(src)
	}
	body := func(unit string) string {
		src := units[unit]
		return src[strings.LastIndex(src, "/* ---- "+unit+" ---- */"):]
	}
	pre := "Pexample_1com_m_util__"
	for _, c := range []struct{ unit, name string }{
		{"example.com/m/util/a.c", "F_" + pre + "A"},
		{"example.com/m/util/a.c", "G_" + pre + "Hits"},
		{"example.com/m/util/a.c", "gbc_drop_T_" + pre + "T"},
		{"example.com/m/util/b.c", "F_" + pre + "B"},
		{"example.com/m/util/b.c", "F_" + pre + "B_u002efunc1"},
		{"example.com/m/util/b.c", "G_" + pre + "misses"},
		{"example.com/m/main.c", "F_main"},
		{"example.com/m/main.c", "main"},
	} {
		if !defines(body(c.unit), c.name) {
			t.Errorf("%s does not define %s", c.unit, c.name)
		}
		for u := range units {
			if u != c.unit && strings.Contains(units[u], "/* ---- ") && defines(body(u), c.name) {
				t.Errorf("%s defined in %s too", c.name, u)
			}
		}
	}

	// a file over the split size continues in a#2.c
	old := codegen.UnitSplitBytes
	codegen.UnitSplitBytes = 1
	defer func() { codegen.UnitSplitBytes = old }()
	r = CompilePaths([]string{dir})
	var names []string
	for _, u := range r.Out.Units {
		names = append(names, u.Name)
	}
	if !strings.Contains(strings.Join(names, " "), "example.com/m/util/b#2.c") {
		t.Errorf("no split part b#2.c with a 1-byte split size: %v", names)
	}
}

// TestCTreeDeterministic (M51 T8, docs/design/0041 decision 1): gbc
// build -work writes the C tree, byte-identical (sources and objects)
// whatever GBC_JOBS is; the program runs; gbc emit-c -tree writes the
// same sources; a work directory gbc did not write is refused.
func TestCTreeDeterministic(t *testing.T) {
	root := repoRoot(t)
	for _, c := range []struct {
		input, out string
		want       []string // paths the tree must have
	}{
		{"pkgs/run/samename", "pkgs/run/samename.out", []string{
			"gbc/runtime/gbc_rt.h", "gbc/runtime/rt_1.c", "gbc/program.h", "gbc/instances/all.c",
			"example.com/samename/main.c", "example.com/samename/samename.h",
			"example.com/samename/x/util/util.c", "example.com/samename/x/util/util.h",
			"example.com/samename/a/b_c/p.c", "example.com/samename/a_b/c/p.c"}},
		{"pkgs/run/generics", "pkgs/run/generics.out", nil},
		{"run/std_strconv.go", "run/std_strconv.out", []string{"gbc/runtime/std.c", "std/strconv/strconv.h"}},
	} {
		t.Run(c.input, func(t *testing.T) {
			r := CompilePaths([]string{filepath.Join(root, "testdata", c.input)})
			if !r.OK() {
				t.Fatal(r.Diags.String())
			}
			want, _ := os.ReadFile(filepath.Join(root, "testdata", c.out))
			var trees []map[string]string
			for _, jobs := range []string{"1", "8"} {
				t.Setenv("GBC_JOBS", jobs)
				work, exe := filepath.Join(t.TempDir(), "work"), filepath.Join(t.TempDir(), "prog")
				if err := BuildBinary(r.Out, exe, BuildOptions{Opt: "-O0", Cache: "off", Work: work}); err != nil {
					t.Fatal(err)
				}
				got, err := exec.Command(exe).Output()
				if err != nil || string(got) != string(want) {
					t.Fatalf("GBC_JOBS=%s: %v, output:\n%s", jobs, err, got)
				}
				trees = append(trees, readTree(t, work))
			}
			if d := diffTrees(trees[0], trees[1]); d != "" {
				t.Errorf("GBC_JOBS=1 and 8 trees differ: %s", d)
			}
			for _, p := range c.want {
				if _, ok := trees[0][p]; !ok {
					t.Errorf("no %s in the tree", p)
				}
			}
			for p := range trees[0] {
				if strings.HasSuffix(p, ".o") {
					delete(trees[0], p)
				}
			}
			emit := filepath.Join(t.TempDir(), "tree")
			if err := WriteTree(r.Out, emit); err != nil {
				t.Fatal(err)
			}
			if d := diffTrees(trees[0], readTree(t, emit)); d != "" {
				t.Errorf("emit-c -tree differs from the build's sources: %s", d)
			}
			// rewriting an earlier tree empties it first
			os.WriteFile(filepath.Join(emit, "stale.c"), []byte("x"), 0o644)
			if err := WriteTree(r.Out, emit); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(emit, "stale.c")); err == nil {
				t.Errorf("stale file kept in a rewritten tree")
			}
		})
	}
	foreign := t.TempDir()
	os.WriteFile(filepath.Join(foreign, "notes.txt"), []byte("mine"), 0o644)
	r := CompilePaths([]string{filepath.Join(root, "testdata", "run", "std_strconv.go")})
	if !r.OK() {
		t.Fatal(r.Diags.String())
	}
	err := WriteTree(r.Out, foreign)
	if err == nil || !strings.Contains(err.Error(), "not written by gbc") {
		t.Errorf("a directory gbc did not write: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(foreign, "notes.txt")); string(b) != "mine" {
		t.Errorf("a file of a foreign directory was changed")
	}
}

// readTree reads every file under dir, by slash path.
func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// diffTrees names the first difference between two trees, in path order.
func diffTrees(a, b map[string]string) string {
	var paths []string
	for p := range a {
		paths = append(paths, p)
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		x, okx := a[p]
		y, oky := b[p]
		switch {
		case !okx || !oky:
			return p + " only in one tree"
		case x != y:
			return p + " differs"
		}
	}
	return ""
}

// TestReleaseUnity (M51 T11, docs/design/0041 decision 6): -release
// compiles release.c, which includes every program unit of the same tree
// a unit build writes (the tree is the same in both modes, plus
// release.c); the programs run; -fwhole-program leaves no program
// function with external linkage.
func TestReleaseUnity(t *testing.T) {
	root := repoRoot(t)
	for _, c := range []struct{ input, out string }{
		{"pkgs/run/samename", "pkgs/run/samename.out"},
		{"pkgs/run/generics", "pkgs/run/generics.out"},
		{"run/std_strconv.go", "run/std_strconv.out"},
		{"run/maps.go", "run/maps.out"},
	} {
		t.Run(c.input, func(t *testing.T) {
			r := CompilePaths([]string{filepath.Join(root, "testdata", c.input)})
			if !r.OK() {
				t.Fatal(r.Diags.String())
			}
			var included []string
			for _, m := range regexp.MustCompile(`(?m)^#include "([^"]+)"$`).FindAllStringSubmatch(r.Out.Release, -1) {
				included = append(included, m[1])
			}
			var units []string
			for _, u := range r.Out.Units {
				if !u.Runtime {
					units = append(units, u.Name)
				}
			}
			if strings.Join(included, " ") != strings.Join(units, " ") {
				t.Errorf("release.c includes %v, want the program units %v", included, units)
			}
			work, unitWork := filepath.Join(t.TempDir(), "w"), filepath.Join(t.TempDir(), "w")
			exe := filepath.Join(t.TempDir(), "prog")
			if err := BuildBinary(r.Out, exe, BuildOptions{Release: true, Work: work}); err != nil {
				t.Fatal(err)
			}
			got, err := exec.Command(exe).Output()
			want, _ := os.ReadFile(filepath.Join(root, "testdata", c.out))
			if err != nil || string(got) != string(want) {
				t.Errorf("release build: %v, output:\n%s", err, got)
			}
			if err := BuildBinary(r.Out, filepath.Join(t.TempDir(), "p"), BuildOptions{Opt: "-O0", Cache: "off", Work: unitWork}); err != nil {
				t.Fatal(err)
			}
			rel, unit := readTree(t, work), readTree(t, unitWork)
			for p := range unit {
				if strings.HasSuffix(p, ".o") {
					delete(unit, p)
				}
			}
			if _, ok := rel["release.c"]; !ok {
				t.Fatal("no release.c in the -release tree")
			}
			if d := diffTrees(rel, unit); d != "" {
				t.Errorf("-release and unit build trees differ: %s", d)
			}
			nm, err := exec.Command("nm", "--defined-only", "--extern-only", exe).Output()
			if err != nil {
				t.Skipf("nm: %v", err)
			}
			if m := regexp.MustCompile(`(?m) [TD] ((F_|M_|gbc_drop_)\w+)$`).FindSubmatch(nm); m != nil {
				t.Errorf("%s has external linkage in the release binary", m[1])
			}
		})
	}
}
