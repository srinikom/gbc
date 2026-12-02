package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

func detectSrcs(t *testing.T, srcs ...string) Lang {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File
	for i, s := range srcs {
		f, err := parser.ParseFile(fset, "f"+string(rune('0'+i))+".go", s, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	l, _ := DetectLang(files)
	return l
}

func detectFiles(t *testing.T, names ...string) (Lang, token.Position) {
	t.Helper()
	fset := token.NewFileSet()
	var files []*ast.File
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	l, pos := DetectLang(files)
	return l, fset.Position(pos)
}

// TestDetectLang covers the syntactic rule (0040, M47 T1): GBC-only
// predeclared names that the package does not declare, and &func / &lit,
// make a package GBC; Go names that merely coincide with them do not.
func TestDetectLang(t *testing.T) {
	for _, c := range []struct {
		name string
		want Lang
		srcs []string
	}{
		{"plain go", LangGo, []string{"package main\nimport \"fmt\"\nfunc main(){ fmt.Println(1) }"}},
		{"composite key named view", LangGo, []string{"package main\ntype C struct{ view, mut int }\nfunc main(){ _ = C{view: 1, mut: 2} }"}},
		{"selector and field", LangGo, []string{"package main\ntype C struct{ clone int }\nfunc main(){ var c C; c.clone = 1 }"}},
		{"local var view", LangGo, []string{"package main\nfunc main(){ view := 3; _ = view }"}},
		{"param named ref", LangGo, []string{"package main\nfunc f(ref int) int { return ref }\nfunc main(){}"}},
		{"package func clone in another file", LangGo, []string{"package main\nfunc main(){ _ = clone(1) }", "package main\nfunc clone(x int) int { return x }"}},
		{"import named rc", LangGo, []string{"package main\nimport rc \"strings\"\nfunc main(){ _ = rc.ToUpper(\"a\") }"}},
		{"label named mut", LangGo, []string{"package main\nfunc main(){\nmut:\n for { break mut } }"}},
		{"address of variable", LangGo, []string{"package main\nfunc main(){ x := 1; p := &x; _ = p }"}},
		{"gbc ref param", LangGBC, []string{"package main\nfunc f(x ref[int]) int { return *x }\nfunc main(){}"}},
		{"gbc mut receiver", LangGBC, []string{"package main\ntype T struct{n int}\nfunc (t mut[T]) Inc(){ t.n++ }\nfunc main(){}"}},
		{"gbc clone call", LangGBC, []string{"package main\nfunc main(){ a := []int{1}; b := clone(a); _ = b }"}},
		{"gbc owning closure", LangGBC, []string{"package main\nfunc f() *func() int { n := 0; return &func() int { n++; return n } }\nfunc main(){}"}},
		{"gbc address of literal", LangGBC, []string{"package main\nimport \"strings\"\nfunc main(){ _ = strings.ToUpper(&\"a\") }"}},
		{"gbc mutex", LangGBC, []string{"package main\nfunc main(){ m := mutex(0); _ = m }"}},
		{"gbc lifetime", LangGBC, []string{"package main\ntype Tok[a lifetime] struct{ s view[byte, a] }\nfunc main(){}"}},
	} {
		if got := detectSrcs(t, c.srcs...); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestDetectLangFixtures checks the fixture packages under
// testdata/gosrc/detect and that every translator input is Go.
func TestDetectLangFixtures(t *testing.T) {
	const dir = "../../testdata/gosrc/detect/"
	if l, _ := detectFiles(t, dir+"go/main.go"); l != LangGo {
		t.Errorf("go: got %v", l)
	}
	l, pos := detectFiles(t, dir+"gbc/main.go")
	if l != LangGBC || pos.Line != 9 {
		t.Errorf("gbc: got %v at %v, want gbc at line 9", l, pos)
	}
	// The mixed package as Go selects it (without the gbc tag) is Go; its
	// gbc-tagged file is GBC.
	if l, _ := detectFiles(t, dir+"mixed/main.go", dir+"mixed/sum_go.go"); l != LangGo {
		t.Errorf("mixed (Go view): got %v", l)
	}
	if l, _ := detectFiles(t, dir+"mixed/sum_gbc.go"); l != LangGBC {
		t.Errorf("mixed sum_gbc.go: got %v", l)
	}
	inputs, _ := filepath.Glob("../../testdata/translate/*.go")
	if len(inputs) == 0 {
		t.Fatal("no translate inputs")
	}
	for _, n := range inputs {
		if l, pos := detectFiles(t, n); l != LangGo {
			t.Errorf("%s: detected as GBC at %v, want Go", n, pos)
		}
	}
}
