package driver

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gbc/internal/diag"
)

// FuzzCompile checks that arbitrary input never crashes the compiler: it
// must either compile or produce ordinary diagnostics (no "internal").
func FuzzCompile(f *testing.F) {
	for _, dir := range []string{"run", "fail"} {
		files, _ := filepath.Glob(filepath.Join("..", "..", "testdata", dir, "*.go"))
		for _, file := range files {
			src, _ := os.ReadFile(file)
			f.Add(src)
		}
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		res := CompileSource("fuzz.go", src)
		for _, d := range res.Diags.Items {
			if d.Category == diag.Internal {
				t.Fatalf("internal compiler error:\n%s\n--- input ---\n%s", d.Msg, src)
			}
		}
	})
}

// TestMutations derives many variants of each fixture by deleting single
// lines; every variant must compile or fail with ordinary diagnostics.
// Each fixture is a parallel subtest (CompileSource keeps no shared
// mutable state; TestRunFixtures compiles in parallel too), so the run
// spreads over GOMAXPROCS (go test -parallel).
func TestMutations(t *testing.T) {
	root := filepath.Join("..", "..", "testdata")
	files, _ := filepath.Glob(filepath.Join(root, "*", "*.go"))
	var n atomic.Int64
	t.Run("files", func(t *testing.T) {
		for _, file := range files {
			file := file
			name, _ := filepath.Rel(root, file)
			t.Run(filepath.ToSlash(name), func(t *testing.T) {
				t.Parallel()
				src, _ := os.ReadFile(file)
				lines := strings.Split(string(src), "\n")
				for i := range lines {
					variant := strings.Join(append(append([]string{}, lines[:i]...), lines[i+1:]...), "\n")
					res := CompileSource(filepath.Base(file), []byte(variant))
					n.Add(1)
					for _, d := range res.Diags.Items {
						if d.Category == diag.Internal {
							t.Fatalf("%s without line %d: %s", file, i+1, d.Msg)
						}
					}
				}
			})
		}
	})
	t.Logf("%d variants compiled", n.Load())
}
