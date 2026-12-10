package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// TestSharedArcSummary (M80 T3, 0076 decision 8): a //gbc:shared arc
// type is recorded in its package's summary as Shared "arc", read back
// from a GBC library source the same way.
func TestSharedArcSummary(t *testing.T) {
	res, err := Translate([]string{"../../testdata/pkgs/run/sharedarc"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK() {
		t.Fatalf("translation failed: %v", res.Errors)
	}
	found := false
	for _, s := range res.Summaries {
		if s.Package != "example.com/sharedarc/pool" {
			continue
		}
		for _, ts := range s.Types {
			if ts.Name == "Pool" {
				found = true
				if ts.Shared != "arc" || !ts.Closer {
					t.Errorf("Pool: Shared %q, Closer %v; want arc, true", ts.Shared, ts.Closer)
				}
			}
		}
	}
	if !found {
		t.Fatal("no summary of pool.Pool")
	}
	src := "package p\n\n// DB is shared.\n//\n//gbc:shared arc\ntype DB struct{ n int }\n\ntype (\n\t// A is not.\n\tA struct{}\n\t//gbc:shared arc\n\tB struct{}\n)\n"
	f, err := parser.ParseFile(token.NewFileSet(), "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, d := range f.Decls {
		gd := d.(*ast.GenDecl)
		for _, sp := range gd.Specs {
			ts := sp.(*ast.TypeSpec)
			got[ts.Name.Name] = sharedArcDoc(gd, ts)
		}
	}
	if !got["DB"] || got["A"] || !got["B"] {
		t.Errorf("sharedArcDoc: %v, want DB and B", got)
	}
}

// TestVetSharedArc: gbc vet's //gbc:shared arc check passes a type that
// satisfies decision 8 and reports each type that does not.
func TestVetSharedArc(t *testing.T) {
	ds, err := VetSharedArc("../../testdata/pkgs/run/sharedarc/pool")
	if err != nil || len(ds) != 0 {
		t.Fatalf("pool: %v %v, want no findings", ds, err)
	}
	ds, err = VetSharedArc("../../testdata/pkgs/fail/sharedarc_check/store")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"method Add changes field n", "method Write changes the value through its receiver", "field Name is exported", "method Get has a value receiver"}
	if len(ds) != len(want) {
		t.Fatalf("store: %d findings, want %d: %v", len(ds), len(want), ds)
	}
	for i, w := range want {
		if !strings.Contains(ds[i].Msg, "//gbc:shared arc: "+w) {
			t.Errorf("finding %d: %s, want %q", i, ds[i].Msg, w)
		}
	}
}
