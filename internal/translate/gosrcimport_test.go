package translate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGoSrcOnlyImport: lowering a library package (Options.StdPath)
// whose gosrc import names a library package Go does not have (a
// GBC-only internal package, M71's compress/internal/flatecore)
// type-checks that package from stdlib/gosrc and translates the
// importer, with the import spelled as written.
func TestGoSrcOnlyImport(t *testing.T) {
	root := t.TempDir()
	write := func(rel, src string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module gbc\n\ngo 1.26\n")
	write("stdlib/gosrc/compress/internal/xcore/x.go", `package xcore

import "io"

// S is a state.
type S struct{ n int }

// Add reads nothing from r and adds k.
func (s *S) Add(r io.Reader, k int) int { s.n += k; return s.n }
`)
	write("stdlib/gosrc/compress/ytest/y.go", `package ytest

import (
	"gbc/stdlib/gosrc/compress/internal/xcore"
	"io"
)

// F adds through a xcore.S.
func F(r io.Reader) int {
	var s xcore.S
	return s.Add(r, 2)
}
`)
	res, err := Translate([]string{filepath.Join(root, "stdlib", "gosrc", "compress", "ytest")}, Options{StdPath: "compress/ytest"})
	if err != nil {
		if _, ok := err.(*GoTypeError); ok {
			t.Fatalf("the gosrc-only import was not type-checked: %v", err)
		}
		t.Fatal(err)
	}
	out := string(res.Files["y.go"])
	if !strings.Contains(out, `"gbc/stdlib/gosrc/compress/internal/xcore"`) || !strings.Contains(out, "xcore.S") {
		t.Errorf("translation:\n%s\nerrors: %v", out, res.Errors)
	}
}
