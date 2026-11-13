package borrow

import (
	"go/ast"
	"go/token"
	"strings"
	"testing"

	"gbc/internal/diag"
	"gbc/internal/frontend"
	"gbc/internal/ir"
	"gbc/internal/types"
)

func TestOverlap(t *testing.T) {
	f := func(i int) ir.Proj { return ir.Proj{Kind: ir.ProjField, Field: i} }
	d := ir.Proj{Kind: ir.ProjDeref}
	idx := ir.Proj{Kind: ir.ProjIndex, Index: 7}
	p := func(l ir.LocalID, pr ...ir.Proj) ir.Place { return ir.Place{Local: l, Proj: pr} }
	cases := []struct {
		a, b ir.Place
		want bool
	}{
		{p(1), p(1, f(0)), true},        // prefix
		{p(1, f(0)), p(1, f(1)), false}, // disjoint fields
		{p(1, f(0), f(2)), p(1, f(0)), true},
		{p(1), p(2), false},          // different locals
		{p(1, idx), p(1, idx), true}, // elements conservatively overlap
		{p(1, d, f(0)), p(1, d, f(1)), false},
		{p(1, d), p(1, f(0)), true}, // mismatched projections: conservative
	}
	for i, c := range cases {
		if got := overlap(c.a, c.b); got != c.want {
			t.Errorf("case %d: overlap = %v, want %v", i, got, c.want)
		}
		if got := overlap(c.b, c.a); got != c.want {
			t.Errorf("case %d (swapped): overlap = %v, want %v", i, got, c.want)
		}
	}
}

func checkSrc(t *testing.T, src string) *diag.List {
	t.Helper()
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	f := frontend.ParseSource(fset, "t.go", []byte(src), diags)
	info := types.Check(fset, []*ast.File{f}, diags)
	if diags.HasErrors() {
		t.Fatalf("type errors: %s", diags)
	}
	Check(ir.Build(info), diags)
	return diags
}

// NLL: a borrow whose last use precedes a mutation is accepted; the same
// program with one more use after the mutation is rejected.
func TestNonLexicalLifetimes(t *testing.T) {
	base := `package main
func main() {
	x := []int{1}
	r := &x
	n := len(*r)
	x = append(x, n)
	%s
}
`
	if d := checkSrc(t, strings.Replace(base, "%s", "", 1)); d.HasErrors() {
		t.Errorf("expected acceptance, got %s", d)
	}
	d := checkSrc(t, strings.Replace(base, "%s", "_ = len(*r)", 1))
	if !d.HasErrors() || !strings.Contains(d.String(), "because it is borrowed") {
		t.Errorf("expected borrow error, got %q", d)
	}
}

// Borrows that are only live on one branch do not conflict on the other.
func TestBranchSensitiveLiveness(t *testing.T) {
	d := checkSrc(t, `package main
func main() {
	x := 1
	r := &x
	if x > 0 {
		x = 2
	} else {
		_ = *r
	}
}
`)
	if d.HasErrors() {
		t.Errorf("expected acceptance, got %s", d)
	}
	d = checkSrc(t, `package main
func main() {
	x := 1
	r := &x
	for i := 0; i < 3; i++ {
		_ = *r
		x = i
	}
}
`)
	if !d.HasErrors() {
		t.Error("expected a loop-carried borrow conflict")
	}
}

func TestDiagnosticFormat(t *testing.T) {
	d := checkSrc(t, `package main
func main() {
	s := "a"
	t := s
	_ = s
	_ = t
}
`)
	want := "t.go:5:6: error[move]: use of moved value: s\n\tt.go:4:7: note: value moved here"
	if got := d.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
