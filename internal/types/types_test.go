package types

import (
	"go/ast"
	"go/token"
	"testing"

	"gbc/internal/diag"
	"gbc/internal/frontend"
)

func TestOwnershipPredicates(t *testing.T) {
	pod := &Type{Kind: Struct, Fields: []*Field{{Name: "X", Type: TInt}, {Name: "Y", Type: TFloat64}}}
	owning := &Type{Kind: Struct, Fields: []*Field{{Name: "S", Type: TString}}}
	cases := []struct {
		name                     string
		t                        *Type
		copy, drop, zero, cloneb bool
	}{
		{"int", TInt, true, false, true, true},
		{"string", TString, false, true, true, true},
		{"[]int", NewSlice(TInt), false, true, true, true},
		{"*int", NewBox(TInt), false, true, true, true},
		{"ref[[]int]", NewRef(NewSlice(TInt)), true, false, false, true},
		{"mut[int]", NewMutRef(TInt), false, false, false, false},
		{"pod struct", pod, true, false, true, true},
		{"owning struct", owning, false, true, true, true},
		{"[4]int", NewArray(TInt, 4), true, false, true, true},
		{"[2]string", NewArray(TString, 2), false, true, true, true},
	}
	for _, c := range cases {
		if got := IsCopy(c.t); got != c.copy {
			t.Errorf("IsCopy(%s) = %v", c.name, got)
		}
		if got := NeedsDrop(c.t); got != c.drop {
			t.Errorf("NeedsDrop(%s) = %v", c.name, got)
		}
		if got := Zeroable(c.t); got != c.zero {
			t.Errorf("Zeroable(%s) = %v", c.name, got)
		}
		if got := Cloneable(c.t); got != c.cloneb {
			t.Errorf("Cloneable(%s) = %v", c.name, got)
		}
	}
}

func check(t *testing.T, src string) (*Info, *diag.List) {
	fset := token.NewFileSet()
	diags := diag.NewList(fset)
	f := frontend.ParseSource(fset, "t.go", []byte(src), diags)
	if f == nil {
		t.Fatalf("parse: %s", diags)
	}
	return Check(fset, []*ast.File{f}, diags), diags
}

func TestDropTypeIsNotCopyOrZeroable(t *testing.T) {
	info, diags := check(t, `package main
type H struct{ N int }
func (h mut[H]) Drop() {}
func main() {}
`)
	if diags.HasErrors() {
		t.Fatal(diags)
	}
	var h *TypeName
	for _, tn := range info.TypeNames {
		if tn.Name == "H" {
			h = tn
		}
	}
	ht := h.Type()
	if IsCopy(ht) || Zeroable(ht) || !NeedsDrop(ht) || Cloneable(ht) {
		t.Errorf("Drop type H: copy=%v zero=%v drop=%v clone=%v", IsCopy(ht), Zeroable(ht), NeedsDrop(ht), Cloneable(ht))
	}
}

func TestUntypedConstants(t *testing.T) {
	_, diags := check(t, `package main
const big = 1 << 62
func main() {
	var a int8 = 127
	var b float64 = 1 << 3
	var c = big * 2 / 4
	_ = a + 1
	_, _ = b, c
}
`)
	if diags.HasErrors() {
		t.Fatal(diags)
	}
}

func TestParseFormat(t *testing.T) {
	vs, err := ParseFormat("a%-5.2fb%%c%d")
	if err != "" || len(vs) != 3 {
		t.Fatalf("got %v %q", vs, err)
	}
	if vs[0].Lit != "a" || vs[0].Verb != 'f' || !vs[0].Minus || vs[0].Width != 5 || vs[0].Prec != 2 {
		t.Errorf("verb 0: %+v", vs[0])
	}
	if vs[1].Lit != "b%c" || vs[1].Verb != 'd' {
		t.Errorf("verb 1: %+v", vs[1])
	}
	if _, err := ParseFormat("%z"); err == "" {
		t.Error("expected error for unsupported verb")
	}
	vs, err = ParseFormat("%# -*.*x|%+0T|% .*U")
	if err != "" || len(vs) != 4 {
		t.Fatalf("got %v %q", vs, err)
	}
	if v := vs[0]; !v.Sharp || !v.Space || !v.Minus || !v.StarW || !v.StarP || v.Verb != 'x' || v.Operands() != 3 {
		t.Errorf("verb 0: %+v", v)
	}
	if v := vs[1]; !v.Plus || !v.Zero || v.Verb != 'T' || v.Operands() != 1 {
		t.Errorf("verb 1: %+v", v)
	}
	if v := vs[2]; !v.Space || v.StarW || !v.StarP || v.Verb != 'U' || v.Operands() != 2 {
		t.Errorf("verb 2: %+v", v)
	}
	if n, _ := CountVerbs("%*d %.*f %d"); n != 5 {
		t.Errorf("CountVerbs: %d operands, want 5", n)
	}
	if vs, err := ParseFormat("%#v"); err != "" || !vs[0].Sharp || vs[0].Verb != 'v' {
		t.Errorf("%%#v: %+v %q", vs, err)
	}
}
