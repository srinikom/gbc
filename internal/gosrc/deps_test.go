package gosrc

import (
	"bytes"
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
