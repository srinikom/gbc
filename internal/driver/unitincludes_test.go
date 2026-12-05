package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestUnitIncludes (M54 T2, docs/design/0041-c-package-tree.md
// "Amendment (2026-12-05, delegated)"): there is no program-wide header.
// In the incremental module, c.c (c imports nothing) includes only the
// runtime header and c's own header, b.c only b's (a's comes through
// it), and no unit includes gbc/program.h. TestUnitsDeclareAll checks
// the include rule over the fixtures.
func TestUnitIncludes(t *testing.T) {
	src := t.TempDir()
	for name, text := range incModule {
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
	for _, f := range r.Out.Files {
		if f.Path == "gbc/program.h" {
			t.Error("the tree has gbc/program.h")
		}
	}
	got := map[string]string{}
	for _, u := range r.Out.Units {
		var inc []string
		for _, m := range includeRe.FindAllStringSubmatch(u.Src, -1) {
			inc = append(inc, m[1])
		}
		got[u.Name] = strings.Join(inc, " ")
		if strings.Contains(got[u.Name], "gbc/program.h") {
			t.Errorf("%s includes gbc/program.h", u.Name)
		}
	}
	for name, want := range map[string]string{
		"example.com/inc/c/c.c": "gbc/runtime/gbc_rt.h example.com/inc/c/c.h",
		"example.com/inc/b/b.c": "gbc/runtime/gbc_rt.h example.com/inc/b/b.h",
	} {
		if got[name] != want {
			t.Errorf("%s includes %q, want %q", name, got[name], want)
		}
	}
}
