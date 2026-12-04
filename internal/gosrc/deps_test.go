package gosrc

import (
	"bytes"
	"os/exec"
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
