package driver

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gbc/internal/codegen"
)

// TestCTreeLayout (M51 T7, docs/design/0041-c-package-tree.md decision
// 1): the C of a program is one unit per Go source file, named by the
// package directory and the file (example.com/m/util/a.c): each
// function, package-level variable and helper of a named type is defined
// in the unit of the file declaring it, main() in the unit of func main,
// and a file above codegen.UnitSplitBytes continues in a.c#2.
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

	// a file over the split size continues in a.c#2
	old := codegen.UnitSplitBytes
	codegen.UnitSplitBytes = 1
	defer func() { codegen.UnitSplitBytes = old }()
	r = CompilePaths([]string{dir})
	var names []string
	for _, u := range r.Out.Units {
		names = append(names, u.Name)
	}
	if !strings.Contains(strings.Join(names, " "), "example.com/m/util/b.c#2") {
		t.Errorf("no split part b.c#2 with a 1-byte split size: %v", names)
	}
}
