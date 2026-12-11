package translate

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"

	"gbc/internal/directive"
)

// Pinned modes (docs/design/0040-go-source-mode.md decision 4, M48 T5):
// //gbc:param x=MODE and //gbc:recv ref|mut fix a parameter's or the
// receiver's GBC mode, so the function's signature no longer follows its
// body. A pin the body contradicts (ref on a parameter it mutates) is
// not adjusted: GBC's checker reports it at the Go line.

var pinModes = map[string]mode{"own": mOwned, "ref": mRef, "mut": mMut, "view": mView, "mutview": mMutView}

// planPins turns the //gbc:param and //gbc:recv directives into
// t.pins, reporting pins the parameter's type cannot take.
func (t *translator) planPins() {
	t.pins = map[*types.Var]mode{}
	t.mutLists = map[*types.Var]bool{}
	t.ifacePins = map[*types.Func]map[int]mode{}
	for _, d := range t.directives {
		if fl, ok := d.Node.(*ast.Field); ok && d.Name == "param" {
			t.pinIfaceMethod(d, fl)
			continue
		}
		fd, ok := d.Node.(*ast.FuncDecl)
		if !ok || (d.Name != "param" && d.Name != "recv") {
			continue
		}
		fn, _ := t.info.Defs[fd.Name].(*types.Func)
		if d.Name == "recv" {
			if fd.Recv == nil || len(fd.Recv.List[0].Names) == 0 {
				t.dirErrorf(d, "the receiver has no name to pin")
				continue
			}
			v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
			t.pin(d, fn, v, d.Args[0])
			continue
		}
		for _, a := range d.Args {
			name, m, _ := strings.Cut(a, "=")
			for _, fl := range fd.Type.Params.List {
				for _, n := range fl.Names {
					if n.Name == name {
						v, _ := t.info.Defs[n].(*types.Var)
						if directive.IsFuncSpec(m) {
							t.specParam(d, fn, v, m) // 0048
						} else {
							t.pin(d, fn, v, m)
						}
					}
				}
			}
		}
	}
	t.inferBorrowSpecs() // 0073 decision 7 (callbackborrows.go)
	t.planSpecFuncs()
	t.planLitLifes()
}

// pin records mode m for parameter (or receiver) v of fn, if its type can
// take it.
func (t *translator) pin(d directive.Directive, fn *types.Func, v *types.Var, m string) {
	if v == nil {
		return
	}
	pm := pinModes[m]
	if fn != nil && t.valueFuncs[fn] && !t.isReceiver(v) {
		t.dirErrorf(d, "%s is used as a function value, so its parameters keep Go's modes", fn.Name())
		return
	}
	_, ok := t.initialMode(v)
	if !ok {
		if pm != mOwned {
			t.dirErrorf(d, "%s (%s) is passed by value in GBC; only own applies", v.Name(), types.TypeString(v.Type(), types.RelativeTo(t.pkg)))
		}
		return
	}
	sl, slice := v.Type().Underlying().(*types.Slice)
	if slice && pm == mMut && t.variadicParam(fn, v) {
		// ...any pinned mut: a list of exclusive borrows, ...mut[any]
		// (Scan destinations, docs/design/0076-database-sql.md decision
		// 1 (A)); its elements are the caller's &x arguments
		if !isEmptyIfaceType(sl.Elem()) {
			t.dirErrorf(d, "%s is variadic: only a ...any parameter can be pinned mut (a list of exclusive borrows, ...mut[any])", v.Name())
			return
		}
		t.pins[v] = mMutView
		t.mutLists[v] = true
		return
	}
	switch {
	case slice && (pm == mRef || pm == mMut):
		t.dirErrorf(d, "%s is a slice: pin view or mutview (or own)", v.Name())
		return
	case !slice && (pm == mView || pm == mMutView):
		t.dirErrorf(d, "%s is not a slice: view and mutview apply to slices", v.Name())
		return
	}
	t.pins[v] = pm
}

// variadicParam reports whether v is the variadic parameter of fn.
func (t *translator) variadicParam(fn *types.Func, v *types.Var) bool {
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Variadic() && sig.Params().At(sig.Params().Len()-1) == v
}

// isEmptyIfaceType reports whether t is any (interface{}).
func isEmptyIfaceType(t types.Type) bool {
	it, ok := t.Underlying().(*types.Interface)
	return ok && it.NumMethods() == 0 && it.IsMethodSet()
}

// mutListOf returns the ...mut[any] parameter (a variadic ...any pinned
// mut) that e is an element dest[i] of, or nil.
func (t *translator) mutListOf(e ast.Expr) *types.Var {
	ix, ok := unparen(e).(*ast.IndexExpr)
	if !ok {
		return nil
	}
	if v := t.varOf(unparen(ix.X)); v != nil && t.mutLists[v] {
		return v
	}
	return nil
}

// isMutList reports whether e names a ...mut[any] parameter.
func (t *translator) isMutList(e ast.Expr) bool {
	v := t.varOf(unparen(e))
	return v != nil && t.mutLists[v]
}

// pinIfaceMethod records //gbc:param on an interface method (M49 T4):
// the modes of the method's parameters, which every implementation then
// takes (modes.go unifyMethods).
func (t *translator) pinIfaceMethod(d directive.Directive, fl *ast.Field) {
	m, _ := t.info.Defs[fl.Names[0]].(*types.Func)
	if m == nil {
		return
	}
	params := m.Type().(*types.Signature).Params()
	for _, a := range d.Args {
		name, md, _ := strings.Cut(a, "=")
		for k := 0; k < params.Len(); k++ {
			v := params.At(k)
			if v.Name() != name {
				continue
			}
			if directive.IsFuncSpec(md) {
				t.specParam(d, nil, v, md) // 0048: every implementation takes it
				continue
			}
			pm := pinModes[md]
			if _, ok := t.initialMode(v); !ok {
				if pm != mOwned {
					t.dirErrorf(d, "%s (%s) is passed by value in GBC; only own applies", name, types.TypeString(v.Type(), types.RelativeTo(t.pkg)))
				}
				continue
			}
			_, slice := v.Type().Underlying().(*types.Slice)
			if slice && (pm == mRef || pm == mMut) {
				t.dirErrorf(d, "%s is a slice: pin view or mutview (or own)", name)
				continue
			}
			if !slice && (pm == mView || pm == mMutView) {
				t.dirErrorf(d, "%s is not a slice: view and mutview apply to slices", name)
				continue
			}
			if t.ifacePins[m] == nil {
				t.ifacePins[m] = map[int]mode{}
			}
			t.ifacePins[m][k] = pm
		}
	}
}

// dirErrorf reports a problem with directive d at its line.
func (t *translator) dirErrorf(d directive.Directive, format string, args ...any) {
	t.errs = append(t.errs, Diag{Pos: t.fset.Position(d.Pos), Msg: fmt.Sprintf("%s: %s", d.String(), fmt.Sprintf(format, args...))})
}

// apiPins returns pins of the inferred modes of every exported function
// and method (of an exported type) outside package main, for parameters
// and receivers that are not pinned yet and whose type takes a pin
// (gbc translate -pin, docs/design/0040-go-source-mode.md decision 7,
// M48 T21): //gbc:recv MODE and one //gbc:param a=M b=M line per
// function, above its declaration, in source order.
func (t *translator) apiPins() []Fix {
	names := map[mode]string{}
	for n, m := range pinModes {
		names[m] = n
	}
	var out []Fix
	for _, f := range t.files {
		if f.Name.Name == "main" {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || !fd.Name.IsExported() || fd.Body == nil {
				continue
			}
			fn, _ := t.info.Defs[fd.Name].(*types.Func)
			if fn == nil {
				continue
			}
			at := t.fset.Position(fd.Pos())
			pinnable := func(v *types.Var) (string, bool) {
				if _, pinned := t.pins[v]; v == nil || pinned {
					return "", false
				}
				if _, ok := t.initialMode(v); !ok {
					return "", false
				}
				m, ok := t.modes[v]
				name := names[m]
				if !ok || name == "" {
					return "", false
				}
				_, slice := v.Type().Underlying().(*types.Slice)
				if slice != (m == mView || m == mMutView) && m != mOwned {
					return "", false
				}
				return name, true
			}
			if fd.Recv != nil {
				if !exportedRecvExpr(fd.Recv.List[0].Type) {
					continue
				}
				if len(fd.Recv.List[0].Names) == 1 {
					v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
					if _, ptr := fd.Recv.List[0].Type.(*ast.StarExpr); ptr {
						if m, ok := pinnable(v); ok && (m == "ref" || m == "mut") {
							out = append(out, Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:recv " + m})
						}
					}
				}
			}
			if t.valueFuncs[fn] {
				continue // its parameters keep Go's modes (0029)
			}
			var args []string
			for _, fl := range fd.Type.Params.List {
				for _, n := range fl.Names {
					v, _ := t.info.Defs[n].(*types.Var)
					if m, ok := pinnable(v); ok {
						args = append(args, n.Name+"="+m)
					} else if sp := t.fnSpecs[v]; sp != nil && sp.inferred {
						args = append(args, n.Name+"=sync") // 0048 decision 4
					}
				}
			}
			if len(args) > 0 {
				out = append(out, Fix{File: at.Filename, Line: at.Line, Directive: "//gbc:param " + strings.Join(args, " ")})
			}
		}
	}
	return out
}

// exportedRecvExpr reports whether a receiver type expression names an
// exported type (T, *T, T[P], *T[P]).
func exportedRecvExpr(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.Ident:
			return x.IsExported()
		default:
			return false
		}
	}
}
