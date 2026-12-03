package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestTwinSignatures: the key, types and rendering twins are compared by.
func TestTwinSignatures(t *testing.T) {
	src := `package p
func F(a, b int, s ref[string]) (int, error) { return 0, nil }
func (c *C) M(x view[int]) string { return "" }
func (c mut[C]) M2() {}
func (l ref[List[T]]) Len() (n int) { return 0 }
func (p Pair[K, V]) Key() K { var k K; return k }
`
	f, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ key, types, sig string }{
		{"F", "()(int,int,ref[string],)(int,error,)", "F(a, b int, s ref[string]) (int, error)"},
		{"C.M", "(*C,)(view[int],)(string,)", "(c *C) M(x view[int]) string"},
		{"C.M2", "(mut[C],)()()", "(c mut[C]) M2()"},
		{"List.Len", "(ref[List[T]],)()(int,)", "(l ref[List[T]]) Len() (n int)"},
		{"Pair.Key", "(Pair[K, V],)()(K,)", "(p Pair[K, V]) Key() K"},
	}
	for i, d := range f.Decls {
		fd := d.(*ast.FuncDecl)
		if k, ty, s := funcKey(fd), funcTypes(fd), funcSig(fd); k != want[i].key || ty != want[i].types || s != want[i].sig {
			t.Errorf("%s: key %q types %q sig %q, want %+v", fd.Name.Name, k, ty, s, want[i])
		}
	}
}

// TestWithoutComment: -explain lines drop comments, not "//" in strings.
func TestWithoutComment(t *testing.T) {
	for in, want := range map[string]string{
		`	s.last = v // CANNOT "x"`:    `s.last = v`,
		`u := "http://x" // a comment`: `u := "http://x"`,
		`f(a /* inline */, b)`:         `f(a , b)`,
		"\treturn `//raw` + \"//\"\t":  "return `//raw` + \"//\"",
	} {
		if got := withoutComment([]byte(in)); got != want {
			t.Errorf("withoutComment(%q) = %q, want %q", in, got, want)
		}
	}
}
