package translate

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"
)

// Fuzz functions (M52 T8, 0040 "Fuzz targets as seed tests"): Go's
// f.Fuzz(ff any) calls ff by reflection with each seed's values. GBC's
// testing.F.Fuzz takes an adapter of the seed's T and values instead,
// followed by the argument types' names:
//
//	f.Fuzz(func(t *testing.T, s string, n int) { body })
//
// becomes
//
//	f.Fuzz(func(gbcFuzzT mut[testing.T], gbcFuzzArgs ref[[]any]) { (func(t mut[testing.T], s string, n int) { body })(gbcFuzzT, clone(*gbcFuzzArgs[0].(string)), *gbcFuzzArgs[1].(int)) }, "string", "int")
//
// The user's literal is unchanged apart from its *testing.T parameter,
// which is mut[testing.T] as in a t.Run callback; each value is
// asserted out of the slice (a borrow) and cloned, so the function owns
// its arguments as in Go. A []byte is held in the any as a box: f.Add's
// []byte arguments are boxed clones (Add only reads them).

// fuzzArg is one argument of a fuzz function: the assertion's type in
// GBC and Go's (reflect's) name of the type.
type fuzzArg struct {
	gbc, goName string
	clone       bool
}

// fuzzCallLit returns the function literal passed to testing.F.Fuzz by
// call (nil if call is not such a call; ok is false if it is one whose
// argument is not a literal).
func (t *translator) fuzzCallLit(call *ast.CallExpr) (lit *ast.FuncLit, ok bool) {
	if !t.isFMethod(call, "Fuzz") || len(call.Args) != 1 {
		return nil, true
	}
	lit, isLit := unparen(call.Args[0]).(*ast.FuncLit)
	return lit, isLit
}

// isFMethod reports whether call calls method name of testing.F.
func (t *translator) isFMethod(call *ast.CallExpr, name string) bool {
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" || fn.Name() != name {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	ty := sig.Recv().Type()
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Name() == "F"
}

// fuzzLitModes gives the *testing.T parameter of each literal passed to
// f.Fuzz the mode of a t.Run callback's (mut), before inference.
func (t *translator) fuzzLitModes() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			lit, _ := t.fuzzCallLit(call)
			if lit == nil || len(lit.Type.Params.List) == 0 {
				return true
			}
			for _, nm := range lit.Type.Params.List[0].Names {
				if v, ok := t.info.Defs[nm].(*types.Var); ok && isTestingT(v.Type()) {
					if t.litModes == nil {
						t.litModes = map[*types.Var]mode{}
					}
					t.litModes[v] = mMut
				}
				break
			}
			return true
		})
	}
}

// isTestingT reports whether ty is *testing.T.
func isTestingT(ty types.Type) bool {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "testing" && n.Obj().Name() == "T"
}

// genFuzz writes the adapters of the f.Fuzz calls of file f and boxes
// f.Add's []byte arguments; the nodes it handles are recorded in
// t.fuzzDone so that genBoxing leaves them alone.
func (t *translator) genFuzz(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if t.isFMethod(call, "Add") {
			t.genFuzzAdd(call)
			return true
		}
		lit, isLit := t.fuzzCallLit(call)
		if !isLit {
			t.errorf(call.Args[0].Pos(), "f.Fuzz takes a function literal in GBC: the translator writes an adapter around it (0040 \"Fuzz targets as seed tests\"); write the fuzz function in the call")
			return true
		}
		if lit == nil {
			return true
		}
		t.fuzzUsesF(call, lit)
		t.genFuzzAdapter(f, lit)
		return true
	})
}

// fuzzUsesF reports uses of the F that f.Fuzz is called on inside the
// fuzz function lit: Go documents that the fuzz function must not call
// *F methods (f.Fail, f.Helper and f.Skipped panic), and GBC cannot lend
// f to the function while Fuzz holds it.
func (t *translator) fuzzUsesF(call *ast.CallExpr, lit *ast.FuncLit) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	id, ok := unparen(sel.X).(*ast.Ident)
	if !ok {
		return
	}
	fv, _ := t.info.Uses[id].(*types.Var)
	if fv == nil {
		return
	}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		u, ok := n.(*ast.Ident)
		if !ok || t.info.Uses[u] != fv {
			return true
		}
		if s, ok := t.parent[u].(*ast.SelectorExpr); ok && s.X == ast.Expr(u) {
			m := s.Sel.Name
			t.errorf(u.Pos(), "%s.%s is called inside the fuzz function, which cannot borrow the F while F.Fuzz runs: use t.%s (Go: the fuzz function must not call *F methods)", u.Name, m, m)
			return true
		}
		t.errorf(u.Pos(), "%s is used inside the fuzz function, which cannot borrow the F while F.Fuzz runs", u.Name)
		return true
	})
}

// genFuzzAdd boxes the []byte arguments of an f.Add call: a clone,
// since Add only reads its arguments.
func (t *translator) genFuzzAdd(call *ast.CallExpr) {
	if call.Ellipsis.IsValid() {
		return
	}
	for _, a := range call.Args {
		ty := t.typeOf(a)
		if ty == nil || !isByteSlice(ty) {
			continue
		}
		if t.fuzzDone == nil {
			t.fuzzDone = map[ast.Expr]bool{}
		}
		t.fuzzDone[a] = true
		box := t.boxHelper(types.NewSlice(types.Typ[types.Byte]))
		switch unparen(a).(type) {
		case *ast.CallExpr, *ast.CompositeLit:
			t.wrapNode(a, box+"(", ")", lvClone+1) // a temporary: moved in
		default:
			t.wrapNode(a, box+"(clone(", "))", lvClone+1)
		}
	}
}

// isByteSlice reports whether ty is []byte (not a named slice type).
func isByteSlice(ty types.Type) bool {
	s, ok := ty.(*types.Slice)
	if !ok {
		return false
	}
	b, ok := s.Elem().(*types.Basic)
	return ok && b.Kind() == types.Uint8
}

// genFuzzAdapter wraps the fuzz function lit in its adapter.
func (t *translator) genFuzzAdapter(f *ast.File, lit *ast.FuncLit) {
	if t.fuzzDone == nil {
		t.fuzzDone = map[ast.Expr]bool{}
	}
	t.fuzzDone[lit] = true
	sig, _ := t.typeOf(lit).(*types.Signature)
	if sig == nil || sig.Params().Len() < 2 || !isTestingT(sig.Params().At(0).Type()) || sig.Results().Len() != 0 || sig.Variadic() {
		t.errorf(lit.Pos(), "a fuzz function must take a *testing.T and the fuzzed values and return nothing (Go panics: fuzz target must receive at least two arguments, where the first argument is a *T)")
		return
	}
	var args []fuzzArg
	for i := 1; i < sig.Params().Len(); i++ {
		p := sig.Params().At(i)
		a, ok := fuzzArgOf(p.Type())
		if !ok {
			t.errorf(p.Pos(), "fuzz argument %s of type %s: GBC fuzzes []byte, string, bool, float64 and the integer types (Go also allows float32, which GBC does not have)", p.Name(), types.TypeString(p.Type(), types.RelativeTo(t.pkg)))
			return
		}
		args = append(args, a)
	}
	tp := importName(f, "testing")
	if tp == "" || tp == "_" || tp == "." {
		t.errorf(lit.Pos(), "f.Fuzz in a file that imports testing as %q: the adapter names testing.T", tp)
		return
	}
	var call, names []string
	for i, a := range args {
		v := "*gbcFuzzArgs[" + strconv.Itoa(i) + "].(" + a.gbc + ")"
		if a.clone {
			v = "clone(" + v + ")"
		}
		call = append(call, v)
		names = append(names, strconv.Quote(a.goName))
	}
	pre := "func(gbcFuzzT mut[" + tp + ".T], gbcFuzzArgs ref[[]any]) { ("
	post := ")(gbcFuzzT, " + strings.Join(call, ", ") + ") }, " + strings.Join(names, ", ")
	t.wrapNode(lit, pre, post, lvClone+2)
}

// fuzzArgOf returns how a fuzz argument of type ty is passed (ok false
// for a type fuzzing does not support, or GBC lacks).
func fuzzArgOf(ty types.Type) (fuzzArg, bool) {
	if isByteSlice(ty) {
		return fuzzArg{gbc: "*[]byte", goName: "[]uint8", clone: true}, true
	}
	b, ok := ty.(*types.Basic)
	if !ok {
		return fuzzArg{}, false
	}
	var name string
	switch b.Kind() {
	case types.String:
		return fuzzArg{gbc: "string", goName: "string", clone: true}, true
	case types.Bool:
		name = "bool"
	case types.Float64:
		name = "float64"
	case types.Int:
		name = "int"
	case types.Int8:
		name = "int8"
	case types.Int16:
		name = "int16"
	case types.Int32:
		name = "int32" // rune
	case types.Int64:
		name = "int64"
	case types.Uint:
		name = "uint"
	case types.Uint8:
		name = "uint8" // byte
	case types.Uint16:
		name = "uint16"
	case types.Uint32:
		name = "uint32"
	case types.Uint64:
		name = "uint64"
	default:
		return fuzzArg{}, false
	}
	return fuzzArg{gbc: name, goName: name}, true
}

// importName returns the name file f imports path under ("" if it does
// not import it).
func importName(f *ast.File, path string) string {
	for _, imp := range f.Imports {
		if p, _ := strconv.Unquote(imp.Path.Value); p == path {
			if imp.Name != nil {
				return imp.Name.Name
			}
			return path[strings.LastIndex(path, "/")+1:]
		}
	}
	return ""
}
