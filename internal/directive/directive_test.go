package directive

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// describe renders a directive as "line: //gbc:... -> kind name" for the
// tests, naming the target by its first identifier or statement text.
func describe(fset *token.FileSet, src string, d Directive) string {
	var name string
	switch n := d.Node.(type) {
	case *ast.FuncDecl:
		name = n.Name.Name
	case *ast.TypeSpec:
		name = n.Name.Name
	case *ast.ValueSpec:
		name = n.Names[0].Name
	case *ast.Field:
		name = n.Names[0].Name
	default:
		p, e := fset.Position(d.Node.Pos()).Offset, fset.Position(d.Node.End()).Offset
		name = strings.Fields(src[p:e])[0]
	}
	return fmt.Sprintf("%d: %s -> %s %s", fset.Position(d.Pos).Line, d, d.Kind, name)
}

func collect(t *testing.T, src string) ([]string, []string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	dirs, errs := Collect(fset, f)
	var ds, es []string
	for _, d := range dirs {
		ds = append(ds, describe(fset, src, d))
	}
	for _, e := range errs {
		es = append(es, fmt.Sprintf("%d: %s", fset.Position(e.Pos).Line, e.Msg))
	}
	return ds, es
}

// TestPlacements (M48 T1): each placement of 0040 decision 3 attaches
// the directive to the declaration, spec, field, interface method or
// statement it is directly above or at the end of.
func TestPlacements(t *testing.T) {
	src := `package p

import "sync"

// Config is shared.
//gbc:shared
type Config struct {
	Verbose bool
	//gbc:weak
	parent *Config
	mu   sync.Mutex //gbc:guards Verbose
}

type (
	//gbc:borrows
	Tok struct{ s []byte }
	Other int //gbc:shared sync
)

type Store interface {
	//gbc:mut
	Put(k string)
	Get(k string) string //gbc:mut
}

//gbc:param a=ref b=own
//gbc:result borrows(a)
func F(a, b []int) []int { return a }

func (c *Config) Close() error { return nil } //gbc:closer

//gbc:unsupported "uses unsafe"
func G() {}

var (
	//gbc:shared
	x = 1
)

//gbc:take
var y = 2

func H(a []int) {
	//gbc:clone
	b := a
	c := a //gbc:clone
	if len(b) > 0 {
		//gbc:take
		b = nil
	}
	switch {
	case true:
		//gbc:clone
		d := c
		_ = d
	}
	go func() {
		//gbc:clone
		e := c
		_ = e
	}()
	for i := range a { //gbc:clone
		_ = i
	}
}
`
	ds, es := collect(t, src)
	want := []string{
		"6: //gbc:shared -> type Config",
		"9: //gbc:weak -> field parent",
		"11: //gbc:guards Verbose -> field mu",
		"15: //gbc:borrows -> type Tok",
		"17: //gbc:shared sync -> type Other",
		"21: //gbc:mut -> interface method Put",
		"23: //gbc:mut -> interface method Get",
		"26: //gbc:param a=ref b=own -> function F",
		"27: //gbc:result borrows(a) -> function F",
		"30: //gbc:closer -> function Close",
		"32: //gbc:unsupported \"uses unsafe\" -> function G",
		"36: //gbc:shared -> variable or constant x",
		"40: //gbc:take -> variable or constant y",
		"44: //gbc:clone -> statement b",
		"46: //gbc:clone -> statement c",
		"48: //gbc:take -> statement b",
		"53: //gbc:clone -> statement d",
		"58: //gbc:clone -> statement e",
		"62: //gbc:clone -> statement for",
	}
	if strings.Join(ds, "\n") != strings.Join(want, "\n") {
		t.Errorf("directives:\n%s\nwant:\n%s", strings.Join(ds, "\n"), strings.Join(want, "\n"))
	}
	if len(es) != 0 {
		t.Errorf("errors: %v", es)
	}
}

// TestMisplaced (M48 T1): a directive inside an expression, separated
// from its target by a blank line, on a non-target (an import, a
// parameter, a closing brace) or malformed is an error, and attaches to
// nothing.
func TestMisplaced(t *testing.T) {
	src := `package p

//gbc:shared
import "fmt"

func F(
	//gbc:param
	a []int,
) {
	x := []int{
		//gbc:clone
		1,
	}
	fmt.Println(x, //gbc:clone
		a)
	y := struct{ n int }{n: 1 /* note */} //gbc:clone
	_ = y
	//gbc:take

	z := 1
	_ = z
} //gbc:clone

//gbc:Clone
//gbc:
//gbc:unsupported "open
func G() {}
// gbc:shared is an ordinary comment (space after //)
var w = 1
`
	ds, es := collect(t, src)
	want := []string{
		"3: misplaced directive //gbc:shared",
		"7: misplaced directive //gbc:param",
		"11: directive //gbc:clone inside an expression",
		"14: directive //gbc:clone inside an expression",
		"18: misplaced directive //gbc:take",
		"22: misplaced directive //gbc:clone",
		`24: bad directive name "Clone"`,
		"25: directive //gbc: has no name",
		"26: directive //gbc:unsupported: unterminated string",
	}
	if len(es) != len(want) {
		t.Errorf("errors:\n%s\nwant prefixes:\n%s", strings.Join(es, "\n"), strings.Join(want, "\n"))
	} else {
		for i := range want {
			if !strings.HasPrefix(es[i], want[i]) {
				t.Errorf("error %d: %q, want prefix %q", i, es[i], want[i])
			}
		}
	}
	// the trailing directive after y's statement is fine (the literal's
	// comment is not a directive)
	if strings.Join(ds, "\n") != "16: //gbc:clone -> statement y" {
		t.Errorf("directives: %v", ds)
	}
}

// TestCorpus: Collect runs over every Go file under testdata, and
// reports no error outside the fixtures written to have them
// (directives_bad*.go).
func TestCorpus(t *testing.T) {
	files, n := 0, 0
	err := filepath.WalkDir("../../testdata", func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, p, src, parser.ParseComments)
		if perr != nil {
			return nil // fail fixtures may not parse
		}
		files++
		dirs, errs := Collect(fset, f)
		n += len(dirs)
		if strings.HasPrefix(filepath.Base(p), "directives_bad") {
			return nil
		}
		for _, e := range errs {
			t.Errorf("%s: %s", fset.Position(e.Pos), e.Msg)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 100 {
		t.Fatalf("only %d files", files)
	}
	t.Logf("%d files, %d directives", files, n)
}

// TestAny (M59, 0045 decision 9): //gbc:any names type parameters of a
// generic function or type that are constrained by any.
func TestAny(t *testing.T) {
	src := `package p

//gbc:any T U
func F[T any, U interface{}](x T, y U) {}

//gbc:any T
type S[T any] struct{ v T }

//gbc:any T
func G(x int) {}

//gbc:any K
func H[K comparable](k K) {}

//gbc:any T
var v = 1
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	dirs, errs := Collect(fset, f)
	if len(errs) != 0 {
		t.Fatalf("collect: %v", errs)
	}
	var got []string
	for _, e := range Validate(dirs) {
		got = append(got, fmt.Sprintf("%d: %s", fset.Position(e.Pos).Line, e.Msg))
	}
	want := []string{
		"9: //gbc:any: the declaration has no type parameters",
		"12: //gbc:any: K is not constrained by any",
		"15: //gbc:any applies to",
	}
	if len(got) != len(want) {
		t.Fatalf("errors:\n%s\nwant prefixes:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("error %d: %q, want prefix %q", i, got[i], want[i])
		}
	}
}
