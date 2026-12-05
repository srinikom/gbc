package driver

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// incModule is a module of two packages for the incremental build tests
// (M51 T10, docs/design/0041-c-package-tree.md decision 5): package a
// in two files, package b passing a.Point through (its C does not
// change with a.Point's layout, so only the header in its key makes it
// recompile), package c importing neither, and main importing all.
var incModule = map[string]string{
	"go.mod": "module example.com/inc\n\ngo 1.25\n",
	"a/point.go": `package a

// Point is a's exported type.
type Point struct{ X int }

func Sum(p Point) int { return p.X + 1 }
`,
	"a/twice.go": `package a

func Twice(n int) int { return n * 2 }
`,
	"b/b.go": `package b

import "example.com/inc/a"

func Pass(p a.Point) a.Point { return p }

func Name() string { return "b" }
`,
	"c/c.go": `package c

func Name() string { return "c" }
`,
	"main.go": `package main

import (
	"fmt"

	"example.com/inc/a"
	"example.com/inc/b"
	"example.com/inc/c"
)

func main() {
	fmt.Println(a.Sum(b.Pass(a.Point{X: 1})), a.Twice(3), b.Name(), c.Name())
}
`,
}

// incBuild writes the module's files (edits replace some), builds it
// with the object cache cache and returns its output and the units that
// missed the cache.
func incBuild(t *testing.T, src, cache string, edits map[string]string) (string, []string) {
	t.Helper()
	for name, text := range edits {
		p := filepath.Join(src, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := CompilePaths([]string{src})
	if !r.OK() {
		t.Fatal(r.Diags.String())
	}
	var trace strings.Builder
	exe := filepath.Join(t.TempDir(), "prog")
	if err := BuildBinary(r.Out, exe, BuildOptions{Opt: "-O0", Cache: cache, Trace: &trace}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(exe).Output()
	if err != nil {
		t.Fatal(err)
	}
	var misses []string
	for _, m := range regexp.MustCompile(`(?m)^cache miss (\S+) `).FindAllStringSubmatch(trace.String(), -1) {
		misses = append(misses, m[1])
	}
	sort.Strings(misses)
	return string(out), misses
}

// TestIncrementalBody: after a first build, an unchanged rebuild compiles
// nothing, and editing a function body recompiles only the unit of that
// Go file; the program runs the new body.
func TestIncrementalBody(t *testing.T) {
	src, cache := t.TempDir(), t.TempDir()
	out, misses := incBuild(t, src, cache, incModule)
	if out != "2 6 b c\n" || len(misses) == 0 {
		t.Fatalf("first build: output %q, misses %v", out, misses)
	}
	if out, misses = incBuild(t, src, cache, nil); out != "2 6 b c\n" || len(misses) != 0 {
		t.Errorf("unchanged rebuild: output %q, misses %v (want none)", out, misses)
	}
	out, misses = incBuild(t, src, cache, map[string]string{"a/twice.go": strings.Replace(incModule["a/twice.go"], "n * 2", "n * 3", 1)})
	if out != "2 9 b c\n" {
		t.Errorf("after the body edit: output %q", out)
	}
	if strings.Join(misses, " ") != "example.com/inc/a/twice.c" {
		t.Errorf("body edit in a/twice.go recompiled %v, want only example.com/inc/a/twice.c", misses)
	}
}

// TestIncrementalAPI: changing an exported type changes its package's
// header and recompiles its own files and its importers (main.c, and
// b.c, whose C text is unchanged), and nothing else: not c.c, which
// imports neither (M54: no unit includes a program-wide header), nor the
// runtime or standard library; the program uses the new layout.
func TestIncrementalAPI(t *testing.T) {
	src, cache := t.TempDir(), t.TempDir()
	incBuild(t, src, cache, incModule)
	out, misses := incBuild(t, src, cache, map[string]string{"a/point.go": `package a

// Point is a's exported type.
type Point struct {
	X int
	Y int
}

func Sum(p Point) int { return p.X + p.Y + 1 }
`})
	if out != "2 6 b c\n" {
		t.Errorf("after the API edit: output %q", out)
	}
	missed := map[string]bool{}
	for _, m := range misses {
		missed[m] = true
		if strings.HasPrefix(m, "gbc/runtime/") || strings.HasPrefix(m, "std/") {
			t.Errorf("API edit in a recompiled %s", m)
		}
	}
	for _, want := range []string{"example.com/inc/a/point.c", "example.com/inc/b/b.c", "example.com/inc/main.c"} {
		if !missed[want] {
			t.Errorf("API edit in a did not recompile %s (misses %v)", want, misses)
		}
	}
	if missed["example.com/inc/c/c.c"] {
		t.Errorf("API edit in a recompiled example.com/inc/c/c.c, which does not import a (misses %v)", misses)
	}
	t.Logf("API edit recompiled %v", misses)
}
