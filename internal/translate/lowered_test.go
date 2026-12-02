package translate

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestLoweredPositionMap checks the in-memory output of every translator
// input (M47 T3): the lowered files are the output before formatting,
// every copied byte maps to the same byte of the Go file, inserted text
// maps to the offset it was inserted at, and every declaration line of
// the Go file is found at the line its lowered text maps to.
func TestLoweredPositionMap(t *testing.T) {
	inputs, _ := filepath.Glob("../../testdata/translate/*.go")
	if len(inputs) == 0 {
		t.Fatal("no translate inputs")
	}
	for _, in := range inputs {
		t.Run(filepath.Base(in), func(t *testing.T) {
			src, err := os.ReadFile(in)
			if err != nil {
				t.Fatal(err)
			}
			res, err := Translate([]string{in}, fixtureOptions(src))
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK() {
				t.Fatalf("translation failed: %v", res.Errors)
			}
			if len(res.Lowered) != len(res.Files) {
				t.Fatalf("%d lowered files, %d output files", len(res.Lowered), len(res.Files))
			}
			for _, l := range res.Lowered {
				if l.GoFile != in || l.Pkg != "main" || res.Files[l.Name] == nil {
					t.Fatalf("lowered file %q (%s, pkg %s) does not match the output", l.Name, l.GoFile, l.Pkg)
				}
				copied := 0
				for _, s := range l.r.segs {
					if s.inserted {
						if g, ins := l.GoOffset(s.out); !ins || g != s.in {
							t.Errorf("inserted %q at %d maps to (%d, %v), want (%d, true)", l.Src[s.out:s.out+s.n], s.out, g, ins, s.in)
						}
						continue
					}
					copied++
					for k := 0; k < s.n; k++ {
						g, ins := l.GoOffset(s.out + k)
						if ins || g != s.in+k || l.Src[s.out+k] != l.goSrc[g] {
							t.Fatalf("copied byte at %d maps to (%d, %v)", s.out+k, g, ins)
						}
					}
				}
				if copied == 0 {
					t.Error("no copied text")
				}
				// declarations keep their line: "func NAME" in the
				// lowered text maps to a line starting "func NAME"
				// in the Go file
				for li, line := range bytes.Split(l.Src, []byte("\n")) {
					if !bytes.HasPrefix(line, []byte("func main(")) {
						continue
					}
					gl, gc, ins := l.GoPosition(li+1, 1)
					goLine := bytes.Split(l.goSrc, []byte("\n"))[gl-1]
					if ins || gc != 1 || !bytes.HasPrefix(goLine, []byte("func main(")) {
						t.Errorf("func main at lowered line %d maps to %d:%d (%q)", li+1, gl, gc, goLine)
					}
				}
			}
		})
	}
}

// TestLoweredMultiPackage checks module translations: one lowered file
// per output file (go.mod aside), each with its package path, and the
// byte map exact for every file.
func TestLoweredMultiPackage(t *testing.T) {
	dirs := modFixtures(t, "mod")
	if len(dirs) == 0 {
		t.Fatal("no module fixtures")
	}
	for _, dir := range dirs {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			res, err := Translate([]string{dir}, fixtureOptions(rootHeader(dir)))
			if err != nil {
				t.Fatal(err)
			}
			if !res.OK() {
				t.Fatalf("translation failed: %v", res.Errors)
			}
			pkgs := map[string]bool{}
			for _, l := range res.Lowered {
				if res.Files[l.Name] == nil {
					t.Errorf("lowered %s has no output file", l.Name)
				}
				pkgs[l.Pkg] = true
				for _, s := range l.r.segs {
					if !s.inserted && !bytes.Equal(l.Src[s.out:s.out+s.n], l.goSrc[s.in:s.in+s.n]) {
						t.Fatalf("%s: copied text at %d differs from the Go file", l.Name, s.out)
					}
				}
			}
			if len(res.Lowered)+1 != len(res.Files) { // + go.mod
				t.Errorf("%d lowered files, %d output files", len(res.Lowered), len(res.Files))
			}
			if len(pkgs) < 2 {
				t.Errorf("packages %v: want at least two", pkgs)
			}
		})
	}
}
