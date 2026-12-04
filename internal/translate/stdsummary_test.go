package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"sort"
	"strings"
	"testing"

	"gbc/stdlib"
)

// TestStdSummaries (M49 T7): the standard library's summaries, read
// from its GBC sources, are deterministic, round-trip, and give exactly
// the call-mode table the translator read ad hoc before (the reader kept
// below as the oracle, adHocStdSigs).
func TestStdSummaries(t *testing.T) {
	sums := StdSummaries()
	for _, path := range stdPkgs {
		s := sums[path]
		if s == nil || len(s.Funcs) == 0 {
			t.Fatalf("%s: no summary", path)
		}
		b, err := s.Encode()
		if err != nil {
			t.Fatal(err)
		}
		d, err := DecodeSummary(b)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		again, _ := stdSummary(path).Encode()
		if b2, _ := d.Encode(); string(b2) != string(b) || string(again) != string(b) {
			t.Errorf("%s: summary not deterministic", path)
		}
	}
	got, want := loadStdSigs(), adHocStdSigs()
	if len(got) != len(want) {
		t.Errorf("%d signatures, want %d", len(got), len(want))
	}
	var keys []string
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !reflect.DeepEqual(got[k], want[k]) {
			t.Errorf("%s: %+v, want %+v", k, got[k], want[k])
		}
	}
	// a sample entry, as an importer would read it
	b, _ := sums["strings"].Encode()
	for _, w := range []string{`"key": "Builder.WriteString"`, `"recv": "mut"`, `"key": "Index"`} {
		if !strings.Contains(string(b), w) {
			t.Errorf("strings summary lacks %s", w)
		}
	}
}

// adHocStdSigs is loadStdSigs before M49 T7.
func adHocStdSigs() map[string]*stdSig {
	stdSigs := map[string]*stdSig{}
	func() {
		fset := token.NewFileSet()
		for _, path := range stdPkgs {
			files := stdlib.Files(path)
			names := make([]string, 0, len(files))
			for n := range files {
				names = append(names, n)
			}
			sort.Strings(names)
			pkg := path // keys by import path (0031 decision 7)
			for _, n := range names {
				f, err := parser.ParseFile(fset, n, files[n], 0)
				if err != nil {
					continue
				}
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok || !fd.Name.IsExported() {
						continue
					}
					s := &stdSig{}
					for _, fl := range fd.Type.Params.List {
						m := typeMode(fl.Type)
						se, own := fl.Type.(*ast.StarExpr)
						if own {
							_, own = se.X.(*ast.FuncType)
						}
						for range max(1, len(fl.Names)) {
							s.params = append(s.params, m)
							s.ownFn = append(s.ownFn, own)
						}
					}
					key := pkg + "." + fd.Name.Name
					if fd.Recv != nil && len(fd.Recv.List) == 1 {
						rt := fd.Recv.List[0].Type
						s.recv = typeMode(rt)
						key = pkg + "." + baseTypeName(rt) + "." + fd.Name.Name
					}
					stdSigs[key] = s
				}
			}
		}
	}()
	return stdSigs
}
