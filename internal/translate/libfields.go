package translate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sync"

	"gbc/stdlib"
)

// Library borrowing structs as fields (docs/design/0073-borrowing-struct-
// shapes.md decision 4, B7). A field whose type is a standard-library
// struct with one lifetime parameter, by value (bufio.Reader) or as Go's
// pointer (*bufio.Reader, a value in GBC as for locals), makes its struct
// a borrowing struct with that lifetime, as a box field does (0052
// decision 5, boxfields.go): T[a lifetime] { input bufio.Reader[a] }.
// A constructor storing the library constructor's result
// (bufio.NewReader(r), *bufio.NewReader(r), or a local holding it) gives
// the parameters it passes the struct's lifetime (ref[io.Reader, a]),
// and Go's *p of the library pointer is the GBC value itself. Only the
// simplest shape: a non-generic struct with a field list of its own
// whose library field is declared alone and which borrows nothing else.
// The checker re-verifies every use (a Tokenizer kept beyond its reader
// is its lifetime error).

var (
	stdLifeOnce  sync.Once
	stdLifeTypes map[string]bool // "bufio.Reader": type Reader[a lifetime] struct
)

// stdLifeType reports whether ty (or *ty) is a standard-library struct
// type with exactly one type parameter, a lifetime.
func stdLifeType(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.TypeArgs().Len() > 0 {
		return false
	}
	stdLifeOnce.Do(func() {
		stdLifeTypes = map[string]bool{}
		for _, path := range stdPkgs {
			for name, src := range stdlib.Files(path) {
				f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
				if err != nil {
					continue
				}
				for _, d := range f.Decls {
					gd, ok := d.(*ast.GenDecl)
					if !ok || gd.Tok != token.TYPE {
						continue
					}
					for _, sp := range gd.Specs {
						ts := sp.(*ast.TypeSpec)
						if _, isStruct := ts.Type.(*ast.StructType); !isStruct || !ts.Name.IsExported() || ts.TypeParams == nil || len(ts.TypeParams.List) != 1 || len(ts.TypeParams.List[0].Names) != 1 {
							continue
						}
						if id, ok := ts.TypeParams.List[0].Type.(*ast.Ident); ok && id.Name == "lifetime" {
							stdLifeTypes[path+"."+ts.Name.Name] = true
						}
					}
				}
			}
		}
	})
	return stdLifeTypes[n.Obj().Pkg().Path()+"."+n.Obj().Name()]
}

// planLibFields promotes the candidates with library borrowing fields
// that borrow nothing else (after planBorrowStructs' own analysis).
func (t *translator) planLibFields(cands []*borrowStruct) []*borrowAnalysis {
	var rejected []*borrowAnalysis
	for _, bs := range cands {
		if t.borrowStructs[bs.obj] != nil || bs.boxes != nil {
			continue
		}
		libs := t.libFieldsOf(bs)
		if len(libs) == 0 {
			continue
		}
		saved := bs.fields
		bs.fields = map[int]mode{}
		for i, m := range saved {
			if !libs[i] {
				bs.fields[i] = m
			}
		}
		a := t.analyzeBorrowing(bs)
		if len(a.borrows) > 0 {
			bs.fields = saved
			continue // it borrows through other fields too: not translated
		}
		bs.fields = map[int]mode{}
		bs.libs = libs
		if len(a.problems) > 0 {
			rejected = append(rejected, a)
			continue
		}
		t.borrowStructs[bs.obj] = bs
	}
	return rejected
}

// libFieldsOf: the fields of bs whose type is a library borrowing struct
// (nil if bs does not qualify).
func (t *translator) libFieldsOf(bs *borrowStruct) map[int]bool {
	if bs.spec == nil || bs.spec.TypeParams != nil {
		return nil
	}
	if _, isB := t.borrowsDir[bs.obj]; isB {
		return nil // //gbc:borrows decides its fields itself
	}
	stx, ok := bs.spec.Type.(*ast.StructType)
	if !ok {
		return nil
	}
	st := bs.obj.Type().Underlying().(*types.Struct)
	var libs map[int]bool
	k := 0
	for _, fl := range stx.Fields.List {
		n := len(fl.Names)
		if n == 0 {
			n = 1
		}
		if len(fl.Names) == 1 && stdLifeType(st.Field(k).Type()) {
			if libs == nil {
				libs = map[int]bool{}
			}
			libs[k] = true
		}
		k += n
	}
	return libs
}

// hasLibField reports whether a struct declares a field of a library
// borrowing struct type (a candidate for planLibFields).
func hasLibField(st *types.Struct) bool {
	for i := 0; i < st.NumFields(); i++ {
		if !st.Field(i).Embedded() && stdLifeType(st.Field(i).Type()) {
			return true
		}
	}
	return false
}

// libStoreParams: the parameters of fd that a value stored into a library
// field lends to the library constructor (bufio.NewReader(r), *that, or
// a local x := bufio.NewReader(r) stored as x or *x).
func (t *translator) libStoreParams(v ast.Expr, fd *ast.FuncDecl) []*types.Var {
	e := unparen(v)
	if s, ok := e.(*ast.StarExpr); ok {
		e = unparen(s.X)
	}
	if id, ok := e.(*ast.Ident); ok {
		lv, _ := t.info.Uses[id].(*types.Var)
		if lv == nil || t.isParamOf(lv, fd) {
			return nil
		}
		_, _, init := t.declOf(lv)
		if init == nil {
			return nil
		}
		e = unparen(init)
	}
	call, ok := e.(*ast.CallExpr)
	if !ok || !stdLifeType(t.typeOf(call)) {
		return nil
	}
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || stdlib.Files(fn.Pkg().Path()) == nil {
		return nil
	}
	var out []*types.Var
	for _, a := range call.Args {
		id, ok := unparen(a).(*ast.Ident)
		if !ok {
			continue
		}
		if pv, _ := t.info.Uses[id].(*types.Var); pv != nil && t.isParamOf(pv, fd) && isIfaceType(pv.Type()) {
			out = append(out, pv)
		}
	}
	return out
}

// libDeref reports whether e, stored into library field fi of bs, is
// Go's *p of the library pointer: the GBC value itself (the * is
// dropped).
func (t *translator) libDeref(bs *borrowStruct, fi int, e ast.Expr) *ast.StarExpr {
	if !bs.libs[fi] {
		return nil
	}
	s, ok := unparen(e).(*ast.StarExpr)
	if !ok {
		return nil
	}
	if _, isPtr := t.typeOf(s.X).(*types.Pointer); !isPtr || !stdLifeType(t.typeOf(s.X)) {
		return nil
	}
	return s
}
