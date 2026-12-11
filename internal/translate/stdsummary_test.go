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
	// The summaries also give the methods of exported interfaces (M52
	// T3), which the ad hoc reader did not: their receiver is mut when
	// the method is declared with the mut marker.
	ifaces := map[string]bool{}
	for _, path := range stdPkgs {
		for _, ty := range sums[path].Types {
			if strings.HasPrefix(ty.Decl, "interface") {
				ifaces[path+"."+ty.Name] = true
			}
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok && !ifaces[k[:strings.LastIndex(k, ".")]] {
			t.Errorf("%s: not in the ad hoc table and not an interface method", k)
		}
	}
	for k, w := range map[string]stdSig{
		"io.Closer.Close":   {recv: mMut},
		"io.Reader.Read":    {params: []mode{mMutView}, recv: mRef, ownFn: []bool{false}},
		"testing.TB.Errorf": {params: []mode{mRef, mOwned}, recv: mMut, ownFn: []bool{false, false}, gbcVariadic: true},
		"testing.TB.Name":   {recv: mRef},
	} {
		if g := got[k]; g == nil || !reflect.DeepEqual(*g, w) {
			t.Errorf("%s: %+v, want %+v", k, g, w)
		}
	}
	var keys []string
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := got[k]
		if g != nil {
			// the oracle predates the receiver-result facts (M73 T2)
			// , the //gbc:unsupported reasons (M82 T1), the nil-able
			// parameters (M82 T5) and whether GBC's parameter is
			// variadic (M99 T10)
			c := *g
			c.recvResult, c.recvBorrow, c.unsupported, c.nilParam, c.gbcVariadic = false, false, "", nil, false
			g = &c
		}
		if !reflect.DeepEqual(g, want[k]) {
			t.Errorf("%s: %+v, want %+v", k, g, want[k])
		}
	}
	// ref[T, nil] parameters are marked (M82 T5): a box is lent as &p.
	if s := got["math/big.Int.Exp"]; s == nil || !reflect.DeepEqual(s.nilParam, []bool{false, false, true}) {
		t.Errorf("math/big.Int.Exp: nilParam %+v, want [false false true]", s)
	}
	if s := got["image/gif.Encode"]; s == nil || !reflect.DeepEqual(s.nilParam, []bool{false, false, true}) {
		t.Errorf("image/gif.Encode: nilParam %+v, want [false false true]", s)
	}
	if s := got["text/tabwriter.Writer.Init"]; s == nil || s.unsupported == "" {
		t.Errorf("text/tabwriter.Writer.Init is //gbc:unsupported: %+v", s)
	}
	if s := got["text/scanner.Scanner.Init"]; s == nil || !s.recvResult || !s.recvBorrow {
		t.Errorf("text/scanner.Scanner.Init returns its receiver: %+v", s)
	}
	if s := got["strconv.NumError.Unwrap"]; s == nil || s.recvResult || s.recvBorrow {
		t.Errorf("strconv.NumError.Unwrap does not return its receiver: %+v", s)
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
			// the package's owning closure types (type X *func(...),
			// M99 T3's http.HandlerFunc) own their closure as *func does
			ownTypes := map[string]bool{}
			var parsed []*ast.File
			for _, n := range names {
				f, err := parser.ParseFile(fset, n, files[n], 0)
				if err != nil {
					continue
				}
				parsed = append(parsed, f)
				for _, d := range f.Decls {
					if gd, ok := d.(*ast.GenDecl); ok {
						for _, sp := range gd.Specs {
							if ts, ok := sp.(*ast.TypeSpec); ok {
								if se, ok := ts.Type.(*ast.StarExpr); ok {
									if _, ok := se.X.(*ast.FuncType); ok {
										ownTypes[ts.Name.Name] = true
									}
								}
							}
						}
					}
				}
			}
			for _, f := range parsed {
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok || !fd.Name.IsExported() {
						continue
					}
					s := &stdSig{}
					for _, fl := range fd.Type.Params.List {
						m := typeMode(fl.Type)
						if el, ok := fl.Type.(*ast.Ellipsis); ok && typeMode(el.Elt) == mMut {
							m, s.mutList = mMutView, true // ...mut[any] (M80 T5)
						}
						se, own := fl.Type.(*ast.StarExpr)
						if own {
							_, own = se.X.(*ast.FuncType)
						}
						if id, ok := fl.Type.(*ast.Ident); ok && ownTypes[id.Name] {
							own = true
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
