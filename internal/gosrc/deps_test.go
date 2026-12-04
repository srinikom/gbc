package gosrc

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gbc/internal/translate"
)

// TestModuleDeps (M50 T1): testdata/gosrc/deps/app requires
// example.com/greet, replaced by the local directory ../greet. gbc
// resolves it with go list, translates the dependency's two packages
// with the main module, and prints what go run prints; the translated
// package set equals go list -deps (standard packages aside).
func TestModuleDeps(t *testing.T) {
	const app = "../../testdata/gosrc/deps/app"
	res := Compile([]string{app}, Options{Cache: "off"})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, app); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}

	tr, err := translate.Translate([]string{app}, translate.Options{})
	if err != nil || !tr.OK() {
		t.Fatalf("translate: %v %v", err, tr.Errors)
	}
	seen := map[string]bool{}
	var got []string
	for _, l := range tr.Lowered {
		if !seen[l.Pkg] {
			seen[l.Pkg] = true
			got = append(got, l.Pkg)
		}
	}
	sort.Strings(got)
	cmd := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".")
	cmd.Dir = app
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	want := strings.Fields(string(out))
	sort.Strings(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("translated packages %v, go list -deps %v", got, want)
	}
}

// TestVendoredDeps (M50 T2): testdata/gosrc/vendored/app's dependency
// exists only under vendor/ (go list resolves it there, -mod=vendor
// being the default with vendor/modules.txt); gbc translates the
// vendored packages and prints what go run prints.
func TestVendoredDeps(t *testing.T) {
	const app = "../../testdata/gosrc/vendored/app"
	res := Compile([]string{app}, Options{Cache: "off"})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, app); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}
	vendored := 0
	for _, l := range res.Lowered {
		if strings.Contains(filepath.ToSlash(l.GoFile), "/vendor/example.com/greet/") {
			vendored++
		}
	}
	if vendored != 2 {
		t.Errorf("%d lowered files from vendor/, want 2 (greet.go, words.go)", vendored)
	}
}

// TestDepDiagnostics (M50 T4): errors in two packages of a required
// module and in the main package (testdata/gosrc/depdiag). A
// dependency's errors are reported at its module path, version and path
// in the module, sorted together per package before the main module's;
// a fix a hint can give names the gbc.hints entry, and one on a
// statement says a hint cannot give it.
func TestDepDiagnostics(t *testing.T) {
	res := Compile([]string{"../../testdata/gosrc/depdiag/app"}, Options{Cache: "off"})
	if res.OK() {
		t.Fatal("compiled")
	}
	want := []string{
		`example.com/lib@v0.2.0/dup/dup.go:6:38: error[translate]: cannot translate: xs is used after it was moved (at line 6); Go slices share their elements, GBC slices have one owner (//gbc:clone at line 6 would fix it, but gbc.hints cannot address a statement: replace the function with a gbc-tagged twin in a fork of the module)`,
		`example.com/lib@v0.2.0/pair/pair.go:10:2: error[translate]: cannot translate: c is used after it was moved (at line 10); Go pointers alias, GBC boxes have one owner (add "type Counter //gbc:shared" to gbc.hints under example.com/lib/pair@v0.2.0 (gbc translate -hints) to share them through rc[cell[Counter]])`,
		`main.go:19:2: error[translate]: cannot translate: s is used after it was moved (at line 17)`,
	}
	got := strings.Split(strings.TrimSpace(res.Diags.String()), "\n")
	if len(got) != len(want) {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	at := make([]int, len(want))
	for i, w := range want {
		at[i] = -1
		for j, g := range got {
			if i < 2 && g == w || i == 2 && strings.Contains(g, "/"+w) {
				at[i] = j
			}
		}
		if at[i] < 0 {
			t.Errorf("no diagnostic %s in\n%s", w, res.Diags)
		}
	}
	// sorted by file name: the dependency's packages are adjacent, in
	// package order (where the main module's lines fall depends on how
	// its path was given)
	if at[0] >= 0 && at[1] != at[0]+1 {
		t.Errorf("the dependency's diagnostics are not together:\n%s", res.Diags)
	}
}

// TestPruneUnreachable (M50 T8): testdata/gosrc/prune's dependency has
// reflect code the program never reaches (lib.Kind, Box.Type): it is
// not translated, so the program builds and prints what go run prints,
// and the lowered file has neither the functions nor the reflect
// import. Controls: calling lib.Kind makes it reachable and the build
// fails; an unused function of the main module is still translated (its
// error is reported).
func TestPruneUnreachable(t *testing.T) {
	const fixture = "../../testdata/gosrc/prune"
	app := fixture + "/app"
	res := Compile([]string{app}, Options{Cache: "off"})
	if !res.OK() {
		t.Fatalf("diagnostics:\n%s", res.Diags)
	}
	if got, want := buildRun(t, res), goRunDir(t, app); !bytes.Equal(got, want) {
		t.Errorf("gbc printed %q, want %q", got, want)
	}
	for _, l := range res.Lowered {
		if filepath.Base(l.GoFile) != "lib.go" {
			continue
		}
		for _, gone := range []string{"func Kind", ") Type()", `"reflect"`} {
			if bytes.Contains(l.Src, []byte(gone)) {
				t.Errorf("lowered lib.go still has %s:\n%s", gone, l.Src)
			}
		}
		if !bytes.Contains(l.Src, []byte("func Sum")) || !bytes.Contains(l.Src, []byte(") String()")) {
			t.Errorf("lowered lib.go lost reachable code:\n%s", l.Src)
		}
	}

	dir := copyTree(t, fixture)
	edit(t, filepath.Join(dir, "app", "main.go"), "\tb := lib.Box{N: 2}\n", "\tb := lib.Box{N: 2}\n\tfmt.Println(lib.Kind(b))\n")
	if r := Compile([]string{filepath.Join(dir, "app")}, Options{Cache: "off"}); r.OK() || !strings.Contains(r.Diags.String(), "reflect") {
		t.Errorf("reachable reflect code: want an error naming reflect, got\n%s", r.Diags)
	}

	dir = copyTree(t, fixture)
	edit(t, filepath.Join(dir, "app", "main.go"), "func main() {\n", "func unused() {\n\ts := []int{1}\n\tu := s\n\tfmt.Println(s, u)\n}\n\nfunc main() {\n")
	if r := Compile([]string{filepath.Join(dir, "app")}, Options{Cache: "off"}); r.OK() || !strings.Contains(r.Diags.String(), "s is used after it was moved") {
		t.Errorf("the main module is not pruned: want the unused function's error, got\n%s", r.Diags)
	}
}

// TestUnsupportedReached (M50 T9, testdata/gosrc/unsup): main reaches a
// dependency's reflect code through same. Rejected: one diagnostic at
// the use, naming the call chain and the remedy (no import or
// "undefined: reflect" errors). A //gbc:unsupported hint replaces the
// function: its body is not compiled and the error moves to the
// program's call, with the hint's reason. The module's fork with a
// gbc-tagged twin (replace ../twin) builds and prints what go run
// prints.
func TestUnsupportedReached(t *testing.T) {
	const fixture = "../../testdata/gosrc/unsup"
	res := Compile([]string{fixture + "/app"}, Options{Cache: "off"})
	want := `example.com/ulib@v0.4.0/lib.go:9:38: error[translate]: lib.Equal uses package reflect (reflect.DeepEqual), which depends on the Go runtime/GC and GBC does not support (main → same → lib.Equal); replace it with a gbc-tagged twin in a fork of its module (a replace directive)`
	if got := strings.TrimSpace(res.Diags.String()); got != want {
		t.Errorf("rejected:\n got %s\nwant %s", got, want)
	}

	dir := copyTree(t, fixture)
	app := filepath.Join(dir, "app")
	if err := os.WriteFile(filepath.Join(app, "gbc.hints"), []byte("example.com/ulib@v0.4.0\n\tfunc Equal //gbc:unsupported \"uses reflect\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Compile([]string{app}, Options{Cache: "off"})
	if got := r.Diags.String(); strings.Count(got, "error") != 1 || !strings.Contains(got, `main.go:11:37: error[translate]: call of lib.Equal, which is //gbc:unsupported: "uses reflect" (main → same → lib.Equal)`) {
		t.Errorf("hint:\n%s", got)
	}

	dir = copyTree(t, fixture)
	app = filepath.Join(dir, "app")
	edit(t, filepath.Join(app, "go.mod"), "=> ../lib", "=> ../twin")
	r = Compile([]string{app}, Options{Cache: "off"})
	if !r.OK() {
		t.Fatalf("twin:\n%s", r.Diags)
	}
	if got, want := buildRun(t, r), goRunDir(t, app); !bytes.Equal(got, want) {
		t.Errorf("twin: gbc printed %q, want %q", got, want)
	}
}

// TestMissingStdlibChain (M50 T9): a function GBC's standard library
// does not provide is reported by the checker with the call chain.
func TestMissingStdlibChain(t *testing.T) {
	dir := t.TempDir()
	src := "package main\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\nfunc shout(s string) string { return strings.Title(s) }\n\nfunc main() { fmt.Println(shout(\"hi\")) }\n"
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Compile([]string{filepath.Join(dir, "main.go")}, Options{Cache: "off"})
	if got := r.Diags.String(); !strings.Contains(got, "strings.Title is not provided by GBC's package strings (docs/design/0014-stdlib.md); reached (main → shout)") {
		t.Errorf("diagnostics:\n%s", got)
	}
}
