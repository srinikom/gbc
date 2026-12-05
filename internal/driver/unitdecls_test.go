package driver_test

import (
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gbc/internal/codegen"
	"gbc/internal/driver"
	"gbc/internal/types"
)

// TestUnitsDeclareAll (M54 T2, docs/design/0041-c-package-tree.md
// "Amendment (2026-12-05, delegated)"): with no program header, each
// unit carries the declarations it uses and includes the runtime
// header, its own package's header and only the headers of packages
// whose names it uses. Units are compiled with -w, which hides gcc's
// implicit-declaration warning, so a prototype missing from a unit would
// compile with the wrong type: here every unit of the module fixtures
// and several run fixtures is compiled with that warning an error.
func TestUnitsDeclareAll(t *testing.T) {
	root := repoRoot(t)
	progs := []string{"run/generics.go", "run/closure_results.go", "run/maps.go", "run/conc_channels.go",
		"run/sort_interface.go", "run/wg_func_values.go", "run/generic_func_values_own.go", "run/std_strings.go"}
	mods, _ := filepath.Glob(filepath.Join(root, "testdata", "pkgs", "run", "*", "go.mod"))
	for _, m := range mods {
		rel, _ := filepath.Rel(filepath.Join(root, "testdata"), filepath.Dir(m))
		progs = append(progs, filepath.ToSlash(rel))
	}
	includeRe := regexp.MustCompile(`(?m)^#include "([^"]+)"`)
	implicit := regexp.MustCompile(`implicit declaration|implicit-int`)
	for _, prog := range progs {
		t.Run(strings.ReplaceAll(prog, "/", "_"), func(t *testing.T) {
			t.Parallel()
			r := compileFixture([]string{filepath.Join(root, "testdata", filepath.FromSlash(prog))}, "", false)
			if !r.OK() {
				t.Fatal(r.Diags.String())
			}
			dir := t.TempDir()
			if err := driver.WriteTree(r.Out, dir, driver.BuildOptions{}, "prog"); err != nil {
				t.Fatal(err)
			}
			hdrPkg := map[string]*types.Package{}
			for _, p := range r.Prog.Info.Packages {
				hdrPkg[codegen.HeaderPath(p)] = p
				hdrPkg[codegen.ImplHeaderPath(p)] = p
			}
			mainPkg := ""
			if r.Prog.Main != nil {
				mainPkg = r.Prog.Main.Src.Pkg.Path
			}
			for _, u := range r.Out.Units {
				if u.Runtime {
					continue
				}
				var inc []string
				for _, m := range includeRe.FindAllStringSubmatch(u.Src, -1) {
					inc = append(inc, m[1])
				}
				if len(inc) == 0 || inc[0] != "gbc/runtime/gbc_rt.h" {
					t.Errorf("%s does not start with the runtime header: %v", u.Name, inc)
					continue
				}
				for _, h := range inc[1:] {
					if strings.HasPrefix(u.Name, "gbc/instances/") && strings.HasPrefix(h, "gbc/instances/") {
						continue // the instance files of the batch
					}
					p := hdrPkg[h]
					if p == nil {
						t.Errorf("%s includes %s, not a package header", u.Name, h)
						continue
					}
					// its own package's header, or one whose names it uses
					own := path.Dir(u.Name) == path.Dir(h)
					prefix := "_" + types.PkgPrefix(p.Path)
					if p.Path == mainPkg {
						prefix = "T_" // a main-package name has no package prefix
					}
					if !own && !strings.Contains(u.Src, prefix) {
						t.Errorf("%s includes %s but names nothing of package %s", u.Name, h, p.Path)
					}
				}
				args := []string{"-std=gnu11", "-pthread", "-fsyntax-only", "-Werror=implicit-function-declaration", "-Werror=implicit-int", "-I", dir,
					filepath.Join(dir, filepath.FromSlash(u.Name))}
				out, err := exec.Command(ccName(), args...).CombinedOutput()
				if err != nil || implicit.Match(out) {
					t.Errorf("%s: %v\n%s", u.Name, err, firstLines(string(out), 20))
				}
			}
		})
	}
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(s, "\n", n+1)
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
