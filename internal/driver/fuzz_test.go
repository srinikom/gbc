package driver

import (
	"os"
	"path/filepath"
	"strings"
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
func TestMutations(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "testdata", "*", "*.go"))
	n := 0
	for _, file := range files {
		src, _ := os.ReadFile(file)
		lines := strings.Split(string(src), "\n")
		for i := range lines {
			variant := strings.Join(append(append([]string{}, lines[:i]...), lines[i+1:]...), "\n")
			res := CompileSource(filepath.Base(file), []byte(variant))
			n++
			for _, d := range res.Diags.Items {
				if d.Category == diag.Internal {
					t.Fatalf("%s without line %d: %s", file, i+1, d.Msg)
				}
			}
		}
	}
	t.Logf("%d variants compiled", n)
}
