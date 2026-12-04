package gosrc

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gbc/internal/translate"
)

// TestScale (M49 T9) generates a module of 200 packages: 20 layers of
// 10, each package importing two of the layer below, and main the top
// layer. It times lowering:
// - the whole-program translation;
// - a cold build with the summary cache;
// - a warm build (all hits);
// - a body edit at the bottom and at the top;
// - an exported API change at the bottom;
// - package-by-package analysis without a cache, with 1 and 8 jobs.
// It checks that the program prints what go run prints. Set
// GBC_SCALE=1 to run it; it prints a table for docs/performance.md.
func TestScale(t *testing.T) {
	if os.Getenv("GBC_SCALE") == "" {
		t.Skip("set GBC_SCALE=1 (make scale)")
	}
	const layers, width = 20, 10
	dir := t.TempDir()
	write := func(name, src string) {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/scale\n\ngo 1.26\n")
	pkg := func(l, i int) string { return fmt.Sprintf("l%02d/p%d", l, i) }
	for l := 0; l < layers; l++ {
		for i := 0; i < width; i++ {
			var b strings.Builder
			fmt.Fprintf(&b, "package p%d\n\n", i)
			var deps []string
			if l > 0 {
				deps = []string{pkg(l-1, i), pkg(l-1, (i+1)%width)}
				fmt.Fprintf(&b, "import (\n\ta \"example.com/scale/%s\"\n\tb \"example.com/scale/%s\"\n)\n\n", deps[0], deps[1])
			}
			fmt.Fprintf(&b, "// Acc collects values.\ntype Acc struct {\n\tName  string\n\titems []int\n}\n\n")
			fmt.Fprintf(&b, "func (c *Acc) Add(xs []int) {\n\tfor _, x := range xs {\n\t\tc.items = append(c.items, x)\n\t}\n}\n\n")
			fmt.Fprintf(&b, "func (c *Acc) Sum() int {\n\tn := 0\n\tfor _, x := range c.items {\n\t\tn += x\n\t}\n\treturn n\n}\n\n")
			fmt.Fprintf(&b, "// Scale multiplies xs in place.\nfunc Scale(xs []int, k int) {\n\tfor i := range xs {\n\t\txs[i] *= k\n\t}\n}\n\n")
			fmt.Fprintf(&b, "// Total sums xs, scaled, through an Acc.\nfunc Total(xs []int) int {\n\tc := &Acc{Name: %q}\n\tc.Add(xs)\n\tn := c.Sum()\n", pkg(l, i))
			if l > 0 {
				fmt.Fprintf(&b, "\tys := []int{n %% 7, n %% 5}\n\ta.Scale(ys, 2)\n\tn += a.Total(ys) + b.Total(ys)\n")
			}
			fmt.Fprintf(&b, "\treturn n %% 1000003\n}\n")
			write(pkg(l, i)+"/p.go", b.String())
		}
	}
	var m strings.Builder
	m.WriteString("package main\n\nimport (\n\t\"fmt\"\n\n")
	for i := 0; i < width; i++ {
		fmt.Fprintf(&m, "\tt%d \"example.com/scale/%s\"\n", i, pkg(layers-1, i))
	}
	m.WriteString(")\n\nfunc main() {\n\tn := 0\n")
	for i := 0; i < width; i++ {
		fmt.Fprintf(&m, "\tn += t%d.Total([]int{1, 2, %d})\n", i, i)
	}
	m.WriteString("\tfmt.Println(n)\n}\n")
	write("main.go", m.String())
	edit := func(name, old, new string) {
		p := filepath.Join(dir, name)
		b, _ := os.ReadFile(p)
		if !bytes.Contains(b, []byte(old)) {
			t.Fatalf("%s lacks %q", name, old)
		}
		os.WriteFile(p, bytes.Replace(b, []byte(old), []byte(new), 1), 0o644)
	}

	var rows []string
	row := func(step string, analysed int, d time.Duration) {
		rows = append(rows, fmt.Sprintf("| %s | %d | %.2f |", step, analysed, d.Seconds()))
	}
	start := time.Now()
	whole, err := translate.Translate([]string{dir}, translate.Options{})
	if err != nil || !whole.OK() {
		t.Fatalf("whole: %v %v", err, whole.Errors)
	}
	row("whole-program translation (no cache)", whole.Packages, time.Since(start))

	cache := t.TempDir()
	build := func(step string) *Result {
		t.Helper()
		os.RemoveAll(filepath.Join(cache, "lowered")) // measure the summary cache, not the lowering cache
		var x bytes.Buffer
		start := time.Now()
		r := Compile([]string{dir}, Options{Cache: cache, Trace: &x, Check: true})
		d := time.Since(start)
		if !r.OK() {
			t.Fatalf("%s:\n%s", step, r.Diags)
		}
		n := 0
		for _, line := range strings.Split(x.String(), "\n") {
			if strings.HasPrefix(line, "analysed ") {
				n++
			}
		}
		row(step+" (gbc check)", n, d)
		return r
	}
	cold := build("cold, summary cache empty")
	warm := build("warm, nothing changed")
	if lw, lc := loweredText(warm), loweredText(cold); lw != lc {
		t.Error("warm and cold lowerings differ")
	}
	edit(pkg(0, 3)+"/p.go", "\tn := 0\n", "\tn := 1\n")
	build("body edit at the bottom (l00/p3)")
	edit(pkg(layers-1, 3)+"/p.go", "\tn := 0\n", "\tn := 1\n")
	build("body edit at the top (l19/p3)")
	edit(pkg(0, 5)+"/p.go", "\treturn n\n}\n\n// Scale", "\tc.items[0] = n\n\treturn n\n}\n\n// Scale")
	build("API change at the bottom (l00/p5: Acc.Sum's receiver becomes mut)")
	run := Compile([]string{dir}, Options{Cache: cache})
	if got, want := buildRun(t, run), goRunDir(t, dir); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}
	for _, jobs := range []int{1, 8} {
		start := time.Now()
		r, err := translate.BottomUp([]string{dir}, translate.Options{Jobs: jobs})
		if err != nil || !r.OK() {
			t.Fatalf("bottom-up: %v", err)
		}
		row(fmt.Sprintf("package by package, no cache, %d job(s)", jobs), len(r.Analysed), time.Since(start))
	}
	t.Logf("\n| step | packages analysed | seconds |\n|---|---|---|\n%s", strings.Join(rows, "\n"))
}

func loweredText(r *Result) string {
	var b strings.Builder
	for _, l := range r.Lowered {
		b.WriteString(l.GoFile + "\n" + string(l.Src))
	}
	return b.String()
}
