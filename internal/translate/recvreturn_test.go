package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestRecvResultSummary (M73 T2, docs/design/0070-math-big.md decision
// 2): a package's summary records which methods return their receiver
// (RecvResult) and whose first result borrows it (RecvBorrow).
func TestRecvResultSummary(t *testing.T) {
	src := `package lib

type Int struct{ abs []uint }

func (z *Int) Set(x *Int) *Int {
	z.abs = append([]uint(nil), x.abs...)
	return z
}

// Twice returns a receiver-returning call on z.
func (z *Int) Twice(x *Int) *Int { return z.Set(x).Set(x) }

// Other returns a new value.
func (z *Int) Other() *Int {
	x := new(Int)
	x.Set(z)
	return x
}

//gbc:result borrows(z)
func (z *Int) Parse(s string) (*Int, bool) { return z, s != "" }

func (z *Int) Len() int { return len(z.abs) }
`
	res, err := TranslateSources([]string{"lib.go"}, map[string][]byte{"lib.go": []byte(src)}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) > 0 || len(res.Summaries) != 1 {
		t.Fatalf("errors %v, %d summaries", res.Errors, len(res.Summaries))
	}
	want := map[string][2]bool{
		"Int.Set":   {true, true},
		"Int.Twice": {true, true},
		"Int.Other": {false, false},
		"Int.Parse": {false, true},
		"Int.Len":   {false, false},
	}
	for _, f := range res.Summaries[0].Funcs {
		w, ok := want[f.Key]
		if !ok {
			continue
		}
		if f.RecvResult != w[0] || f.RecvBorrow != w[1] {
			t.Errorf("%s (%s): RecvResult %v RecvBorrow %v, want %v %v", f.Key, f.Sig, f.RecvResult, f.RecvBorrow, w[0], w[1])
		}
		delete(want, f.Key)
	}
	for k := range want {
		t.Errorf("%s missing from the summary", k)
	}
}

// TestGBCRecvResult: the standard library's summaries read the same
// facts from GBC sources (stdsummary.go), resolving calls of other
// methods on the receiver.
func TestGBCRecvResult(t *testing.T) {
	src := `package big

func (z mut[Int]) Set(x ref[Int]) mut[Int] { z.abs = clone(x.abs); return z }
func (z mut[Int]) Twice(x ref[Int]) mut[Int] { return z.Set(x).Set(x) }
func (z mut[Int]) Via(x ref[Int]) mut[Int] { return z.Odd(x) }
func (z mut[Int]) Odd(x ref[Int]) mut[Int] { return x.Thing() }
func (z mut[Int]) Parse(s ref[string]) (mut[Int], bool) { return z, true }
func (z ref[Int]) Len() int { return len(z.abs) }
`
	f, err := parser.ParseFile(token.NewFileSet(), "big.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var funcs []FuncSummary
	deps := map[string][]string{}
	for _, d := range f.Decls {
		fd := d.(*ast.FuncDecl)
		key := funcKey(fd)
		fs := FuncSummary{Key: key}
		var ds []string
		fs.RecvResult, fs.RecvBorrow, ds = gbcRecvResult(fd)
		deps[key] = ds
		funcs = append(funcs, fs)
	}
	resolveRecvResults(funcs, deps)
	want := map[string][2]bool{
		"Int.Set": {true, true}, "Int.Twice": {true, true}, "Int.Via": {false, true},
		"Int.Odd": {false, true}, "Int.Parse": {false, true}, "Int.Len": {false, false},
	}
	for _, fs := range funcs {
		if w := want[fs.Key]; fs.RecvResult != w[0] || fs.RecvBorrow != w[1] {
			t.Errorf("%s: RecvResult %v RecvBorrow %v, want %v %v", fs.Key, fs.RecvResult, fs.RecvBorrow, w[0], w[1])
		}
	}
}
