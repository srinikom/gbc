package gosrc

import (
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
// on purpose and is the one exclusion.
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
	for _, g := range []string{"translate/*.go", "translate/fail/*.go"} {
		m, _ := filepath.Glob(root + g)
		files = append(files, m...)
	}
	sort.Strings(files)
	if len(modules) < 4 || len(files) < 40 {
		t.Fatalf("found %d modules and %d files: the fixture layout changed", len(modules), len(files))
	}
	run := func(t *testing.T, dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("go %s (in %s): %v\n%s", strings.Join(args, " "), dir, err, out)
		}
	}
	for _, m := range modules {
		t.Run(strings.TrimPrefix(m, root), func(t *testing.T) {
			t.Parallel()
			run(t, m, "vet", "./...")
			run(t, m, "build", "-o", t.TempDir()+string(filepath.Separator), "./...")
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
