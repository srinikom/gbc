package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Borrowing structs lent to callbacks (docs/design/0073-borrowing-struct-
// shapes.md decision 7, B6: x/mod/sumdb/storage's Mem.ReadOnly).
//
// A struct literal storing a pointer receiver into a *T field
// (tx := &memTx{m: m}) borrows the receiver (storeKind), so memTx is a
// borrowing struct and tx a local box of it. When the function hands tx
// to a function-typed parameter f (f(tx), f(ctx, tx)), f only uses it
// during the call, so f's type is inferred as a func spec (0048) that
// lends it: a *S parameter of f's type becomes ref[S] (mut[S] where a
// literal passed for f writes through it), and an interface parameter I
// that receives a box of S becomes I[_], an owned interface value whose
// dynamic value borrows (0052 decision 6) with the elided lifetime of
// the call. Where the function implements an interface method of the
// program (Storage.ReadOnly), the interface method's parameter takes the
// same spec and every implementation with it (implSpecs); the function
// literals passed for f take the borrowed parameter types. The checker
// verifies every use: a callback storing its I[_] parameter in a global
// or a lifetime-free field is rejected ("its value borrows").

// callbackParam returns the function-typed parameter of a declared
// function that call calls (f(...) for f a parameter), or nil.
func (t *translator) callbackParam(call *ast.CallExpr) *types.Var {
	id, ok := unparen(call.Fun).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil {
		return nil
	}
	if _, ok := v.Type().(*types.Signature); !ok {
		return nil // a defined function type keeps its own rules (namedfuncs.go)
	}
	if t.paramFunc(v) == nil {
		return nil
	}
	return v
}

// boxOfStruct reports whether e is &S{...} or a local declared x :=
// &S{...}, for S the struct type obj.
func (t *translator) boxOfStruct(e ast.Expr, obj *types.TypeName) bool {
	e = unparen(e)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		cl, ok := unparen(u.X).(*ast.CompositeLit)
		if !ok {
			return false
		}
		n, ok := t.typeOf(cl).(*types.Named)
		return ok && n.Obj() == obj
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || t.global(v) || t.isParam(v) {
		return false
	}
	cl := t.boxLit(v)
	if cl == nil {
		return false
	}
	n, ok := t.typeOf(cl).(*types.Named)
	return ok && n.Obj() == obj
}

// callbackBoxArg reports whether argument k of call is a box of the
// struct obj passed for a named interface parameter of a function-typed
// parameter the function calls (f(ctx, tx)): the parameter becomes I[_].
func (t *translator) callbackBoxArg(call *ast.CallExpr, k int, obj *types.TypeName) bool {
	v := t.callbackParam(call)
	if v == nil {
		return false
	}
	sig := v.Type().(*types.Signature)
	if sig.Variadic() || k >= sig.Params().Len() || k >= len(call.Args) {
		return false
	}
	return lifeIfaceType(sig.Params().At(k).Type()) && t.boxOfStruct(call.Args[k], obj)
}

// lifeIfaceType reports whether ty is an interface I[_] can be written
// for: a named, non-generic interface type, any or error.
func lifeIfaceType(ty types.Type) bool {
	if !isIfaceType(ty) {
		return false
	}
	switch x := types.Unalias(ty).(type) {
	case *types.Named:
		return x.TypeParams().Len() == 0
	case *types.Interface:
		return isEmptyIfaceType(x) // any
	}
	return false
}

// callbackBoxVar reports whether the local box v is passed for an I[_]
// callback parameter: it stays a box (the interface value takes it),
// not a value (boxlocals.go).
func (t *translator) callbackBoxVar(v *types.Var, obj *types.TypeName) bool {
	for _, u := range t.uses[v] {
		call, ok := t.parent[u].(*ast.CallExpr)
		if !ok {
			continue
		}
		for k, a := range call.Args {
			if a == ast.Expr(u) && t.callbackBoxArg(call, k, obj) {
				return true
			}
		}
	}
	return false
}

// borrowStructPtr returns the borrowing struct ty points to (*S), or nil.
func (t *translator) borrowStructPtr(ty types.Type) *types.TypeName {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return nil
	}
	n, ok := p.Elem().(*types.Named)
	if !ok || n.TypeArgs().Len() > 0 || t.borrowStructs[n.Obj()] == nil {
		return nil
	}
	return n.Obj()
}

// inferBorrowSpecs gives the function-typed parameters of declared
// functions that lend borrowing structs their func specs (above). A
// directive's spec is kept.
func (t *translator) inferBorrowSpecs() {
	if len(t.borrowStructs) == 0 {
		return
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil || t.valueFuncs[fn] {
			continue
		}
		for pi, v := range t.paramVars(fd) {
			if v == nil || t.fnSpecs[v] != nil {
				continue
			}
			sig, ok := v.Type().(*types.Signature)
			if !ok || sig.Variadic() {
				continue
			}
			n := sig.Params().Len()
			sp := &fnSpec{params: make([]mode, n), src: "borrowed"}
			found := false
			for i := 0; i < n; i++ {
				if obj := t.borrowStructPtr(sig.Params().At(i).Type()); obj != nil {
					sp.params[i] = mRef
					if t.litsWrite(fd, pi, i) {
						sp.params[i] = mMut
					}
					found = true
				}
			}
			ast.Inspect(fd.Body, func(x ast.Node) bool {
				call, ok := x.(*ast.CallExpr)
				if !ok || t.callbackParam(call) != v {
					return true
				}
				for k, a := range call.Args {
					if k >= n {
						break
					}
					if obj := t.borrowStructPtr(t.typeOf(a)); obj != nil && t.callbackBoxArg(call, k, obj) {
						if sp.lifes == nil {
							sp.lifes = make([]bool, n)
						}
						sp.lifes[k] = true
						found = true
					}
				}
				return true
			})
			if !found {
				continue
			}
			if t.fnSpecs == nil {
				t.fnSpecs = map[*types.Var]*fnSpec{}
			}
			t.fnSpecs[v] = sp
			if m := t.ifaceMethodOf(fn); m != nil {
				// the interface method and every implementation take it
				if mp := m.Type().(*types.Signature).Params(); pi < mp.Len() && t.fnSpecs[mp.At(pi)] == nil {
					t.fnSpecs[mp.At(pi)] = sp
				}
			}
		}
	}
}

// litsWrite reports whether a function literal passed for parameter pi
// of fd writes through its parameter i (tx.n = 1, *tx = ...).
func (t *translator) litsWrite(fd *ast.FuncDecl, pi, i int) bool {
	fn, _ := t.info.Defs[fd.Name].(*types.Func)
	written := false
	for _, f := range t.files {
		ast.Inspect(f, func(x ast.Node) bool {
			call, ok := x.(*ast.CallExpr)
			if !ok || written || pi >= len(call.Args) {
				return !written
			}
			if cf := t.calleeFunc(call); cf != fn && (cf == nil || t.ifaceMethodOf(fn) != cf) {
				return true
			}
			lit, ok := unparen(call.Args[pi]).(*ast.FuncLit)
			if !ok {
				return true
			}
			k := 0
			for _, fl := range lit.Type.Params.List {
				for _, nm := range fl.Names {
					if k == i {
						if pv, _ := t.info.Defs[nm].(*types.Var); pv != nil {
							for _, u := range t.uses[pv] {
								written = written || t.writesThrough(u)
							}
						}
					}
					k++
				}
				if len(fl.Names) == 0 {
					k++
				}
			}
			return true
		})
	}
	return written
}

// ifaceMethodOf returns the method of an interface type declared in the
// program that the method fn implements, or nil (the first in source
// order).
func (t *translator) ifaceMethodOf(fn *types.Func) *types.Func {
	sig := fn.Type().(*types.Signature)
	if sig.Recv() == nil {
		return nil
	}
	recv := sig.Recv().Type()
	if p, ok := recv.(*types.Pointer); ok {
		recv = p.Elem()
	}
	var out *types.Func
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			it, ok := n.(*ast.InterfaceType)
			if !ok || out != nil {
				return out == nil
			}
			iface, _ := t.typeOf(it).(*types.Interface)
			if iface == nil || !(types.Implements(recv, iface) || types.Implements(types.NewPointer(recv), iface)) {
				return true
			}
			for _, fl := range it.Methods.List {
				if len(fl.Names) == 1 && fl.Names[0].Name == fn.Name() {
					out, _ = t.info.Defs[fl.Names[0]].(*types.Func)
				}
			}
			return true
		})
	}
	return out
}

// litSpec returns the func spec of the parameter the function literal
// lit is passed for (a declared function's, a method's or an interface
// method's), or nil.
func (t *translator) litSpec(lit *ast.FuncLit) *fnSpec {
	if sp := t.argSpec(lit); sp != nil {
		return sp
	}
	var n ast.Node = lit
	for {
		p, ok := t.parent[n].(*ast.ParenExpr)
		if !ok {
			break
		}
		n = p
	}
	call, ok := t.parent[n].(*ast.CallExpr)
	if !ok || call.Fun == n {
		return nil
	}
	fn := t.calleeFunc(call)
	if fn == nil {
		return nil
	}
	sig := fn.Type().(*types.Signature)
	for i, a := range call.Args {
		if a == n && i < sig.Params().Len() && !(sig.Variadic() && i == sig.Params().Len()-1) {
			return t.fnSpecs[sig.Params().At(i)]
		}
	}
	return nil
}

// planLitLifes marks the parameters of function literals passed for a
// parameter whose spec takes I[_] (litLifes, written by genFields).
func (t *translator) planLitLifes() {
	t.litLifes = nil
	if len(t.fnSpecs) == 0 {
		return
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok {
				return true
			}
			sp := t.litSpec(lit)
			if sp == nil || sp.lifes == nil {
				return true
			}
			k := 0
			for _, fl := range lit.Type.Params.List {
				for _, nm := range fl.Names {
					if k < len(sp.lifes) && sp.lifes[k] {
						if v, _ := t.info.Defs[nm].(*types.Var); v != nil && lifeIfaceType(v.Type()) {
							if t.litLifes == nil {
								t.litLifes = map[*types.Var]bool{}
							}
							t.litLifes[v] = true
						}
					}
					k++
				}
				if len(fl.Names) == 0 {
					k++
				}
			}
			return true
		})
	}
}

// callbackBoxExpr reports whether &S{...} (u) is itself an argument for
// an I[_] callback parameter (f(ctx, &memTx{m: m})).
func (t *translator) callbackBoxExpr(u *ast.UnaryExpr, obj *types.TypeName) bool {
	call, ok := t.parent[u].(*ast.CallExpr)
	if !ok {
		return false
	}
	for k, a := range call.Args {
		if a == ast.Expr(u) {
			return t.callbackBoxArg(call, k, obj)
		}
	}
	return false
}
