package translate

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAPIStability (M49 T5): with a package cache, a body-only change
// in a library re-analyses the library alone (its summary is unchanged,
// so main's key is too); a body change that changes an exported mode
// changes the summary, is reported, and main is analysed again. Each
// result equals a whole-program translation of the same sources.
func TestAPIStability(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/api\n\ngo 1.26\n")
	write("main.go", "package main\n\nimport (\n\t\"fmt\"\n\n\t\"example.com/api/lib\"\n)\n\nfunc main() {\n\txs := []int{1, 2, 3}\n\tfmt.Println(lib.Sum(xs), xs)\n}\n")
	lib := "package lib\n\n// Sum adds xs.\nfunc Sum(xs []int) int {\n\tn := 0\n\tfor _, x := range xs {\n\t\tn += x\n\t}\n\treturn n\n}\n"
	write("lib/lib.go", lib)

	cache := MemCache{}
	var trace []string
	opts := Options{Cache: cache, ToolID: "test", Trace: func(s string) { trace = append(trace, s) }}
	run := func(step string, analysed ...string) {
		t.Helper()
		trace = nil
		r, err := BottomUp([]string{dir}, opts)
		if err != nil || !r.OK() {
			t.Fatalf("%s: %v %v", step, err, r.Errors)
		}
		if got, want := strings.Join(r.Analysed, " "), strings.Join(analysed, " "); got != want {
			t.Errorf("%s: analysed %q, want %q (trace %q)", step, got, want, trace)
		}
		whole, err := Translate([]string{dir}, Options{})
		if err != nil || !whole.OK() {
			t.Fatalf("%s: whole: %v", step, err)
		}
		byGo := map[string][]byte{}
		for _, l := range whole.Lowered {
			byGo[l.GoFile] = l.Src
		}
		for _, l := range r.Lowered {
			if !bytes.Equal(l.Src, byGo[l.GoFile]) {
				t.Errorf("%s: %s differs from the whole-program translation:\n%s\n%s", step, l.GoFile, l.Src, byGo[l.GoFile])
			}
		}
	}
	run("cold", "example.com/api/lib", "example.com/api")
	run("warm")
	write("lib/lib.go", strings.Replace(lib, "n := 0", "n := 100", 1))
	run("body-only change", "example.com/api/lib")
	for _, s := range trace {
		if strings.Contains(s, "exported API") {
			t.Errorf("body-only change reported: %s", s)
		}
	}
	write("lib/lib.go", strings.Replace(lib, "\treturn n\n", "\txs[0] = n\n\treturn n\n", 1))
	run("API change", "example.com/api/lib", "example.com/api")
	want := "exported API of example.com/api/lib changed (Sum: Sum(xs mutview[int]) int, was Sum(xs view[int]) int): its importers are analysed again"
	found := false
	for _, s := range trace {
		found = found || s == want
	}
	if !found {
		t.Errorf("trace %q lacks %q", trace, want)
	}
}
