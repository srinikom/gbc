package gosrc

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestGoStillBuilds (M47 T9): Go-source fixtures stay Go programs. Each
// module under testdata/gosrc (go.mod) passes go vet ./... and go build
// ./...; each Go file outside a module (testdata/gosrc single-file
// programs, the translator's inputs and rejected programs, which the
// Go-source tests compile too) passes go vet and go build. The go
// command leaves out the gbc-tagged GBC files; detect/gbc is GBC syntax
// on purpose and is the one exclusion. M48 T23 adds the directive
// fixtures: translate/suggest, the translate/*/* modules (mod, write)
// and the gbcvet modules, and fails for any testdata Go file with a
// //gbc: directive line that none of these cover. M53 T6 adds the run,
// fail and sched fixtures that carry directives.
func TestGoStillBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("runs the go command on every fixture")
	}
	const root = "../../testdata/"
	var modules, files []string
	err := filepath.WalkDir(root+"gosrc", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == root+"gosrc/detect/gbc" {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "go.mod")); err == nil {
				modules = append(modules, p)
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range []string{"translate/*.go", "translate/fail/*.go", "translate/suggest/*.go"} {
		m, _ := filepath.Glob(root + g)
		files = append(files, m...)
	}
	// the compiler's run, fail and sched fixtures written in Go with
	// directives (M53 T6): Go programs that GBC compiles as Go
	for _, g := range []string{"run/*.go", "fail/*.go", "sched/*.go"} {
		m, _ := filepath.Glob(root + g)
		for _, p := range m {
			if src, _ := os.ReadFile(p); hasDirectiveLine(src) && !bytes.Contains(src, []byte("//go:build gbc\n")) {
				files = append(files, p)
			}
		}
	}
	// the modules of the translator's and gbc vet's fixtures (M48 T23);
	// a *.gbc.golden directory holds GBC output, not Go
	// and the translator's fail modules (M49), but for thirdparty, whose
	// point is an import Go cannot resolve offline
	for _, g := range []string{"translate/*/*/go.mod", "translate/*/fail/*/go.mod", "gbcvet/*/go.mod"} {
		m, _ := filepath.Glob(root + g)
		for _, gm := range m {
			if dir := filepath.Dir(gm); !strings.Contains(dir, ".gbc.golden") && filepath.Base(dir) != "thirdparty" {
				modules = append(modules, dir)
			}
		}
	}
	// the compiler's package fixtures written in Go with directives (M53
	// T6): a module with a //gbc: directive line in one of its files
	m, _ := filepath.Glob(root + "pkgs/*/*/go.mod")
	for _, gm := range m {
		if dir := filepath.Dir(gm); moduleHasDirective(dir) {
			modules = append(modules, dir)
		}
	}
	sort.Strings(files)
	sort.Strings(modules)
	// every Go fixture with a //gbc: directive line is checked (M48 T23)
	covered := func(p string) bool {
		for _, f := range files {
			if f == p {
				return true
			}
		}
		for _, m := range modules {
			if strings.HasPrefix(p, m+"/") {
				return true
			}
		}
		return false
	}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.Contains(p, ".gbc.golden") || p == root+"gosrc/detect/gbc" || strings.HasPrefix(p, root+"gosrc/detect/gbc/") {
			return nil
		}
		src, _ := os.ReadFile(p)
		if !hasDirectiveLine(src) {
			return nil
		}
		if bytes.Contains(src, []byte("//go:build gbc\n")) {
			return nil // a GBC-syntax twin: Go never compiles it
		}
		if !covered(p) {
			t.Errorf("%s has //gbc: directives but TestGoStillBuilds does not build it", p)
		}
		return nil
	})
	if len(modules) < 8 || len(files) < 40 {
		t.Fatalf("found %d modules and %d files: the fixture layout changed", len(modules), len(files))
	}
	run := func(t *testing.T, dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), goFlagsFor(dir), "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("go %s (in %s): %v\n%s", strings.Join(args, " "), dir, err, out)
		}
	}
	for _, m := range modules {
		t.Run(strings.TrimPrefix(m, root), func(t *testing.T) {
			t.Parallel()
			run(t, m, "vet", "./...")
			// a library module has no main package to write: go build
			// ./... then compiles it and writes nothing
			cmd := exec.Command("go", "list", "-f", "{{.Name}}", "./...")
			cmd.Dir = m
			cmd.Env = append(os.Environ(), goFlagsFor(m), "GOWORK=off")
			if names, _ := cmd.Output(); bytes.Contains(names, []byte("main\n")) {
				run(t, m, "build", "-o", t.TempDir()+string(filepath.Separator), "./...")
			} else {
				run(t, m, "build", "./...")
			}
		})
	}
	for _, f := range files {
		t.Run(strings.TrimPrefix(f, root), func(t *testing.T) {
			t.Parallel()
			abs, _ := filepath.Abs(f)
			run(t, t.TempDir(), "vet", abs)
			run(t, t.TempDir(), "build", "-o", filepath.Join(t.TempDir(), "prog"), abs)
		})
	}
}

// hasDirectiveLine reports whether src has a //gbc: directive line.
func hasDirectiveLine(src []byte) bool {
	return bytes.Contains(src, []byte("\n//gbc:")) || bytes.Contains(src, []byte("\t//gbc:"))
}

// moduleHasDirective reports whether a Go file of the module in dir
// (not a gbc-tagged one) has a //gbc: directive line.
func moduleHasDirective(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") {
			src, _ := os.ReadFile(p)
			found = found || (hasDirectiveLine(src) && !bytes.Contains(src, []byte("//go:build gbc\n")))
		}
		return nil
	})
	return found
}

// goFlagsFor is GOFLAGS for the go command in dir: -mod=vendor in a
// module with a vendor directory (M50 T2, its dependencies exist only
// there), else -mod=mod.
func goFlagsFor(dir string) string {
	if _, err := os.Stat(filepath.Join(dir, "vendor", "modules.txt")); err == nil {
		return "GOFLAGS=-mod=vendor"
	}
	return "GOFLAGS=-mod=mod"
}
