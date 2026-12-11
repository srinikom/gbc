package translate

import (
	"go/ast"
	"go/types"
	"strings"
)

// Lending a closure to a callee that only calls it (docs/design/0072-
// translator-corpus-gaps-4.md decision 7o, doublestar's GlobWalkFunc): a
// parameter of a local defined function type (an owning closure type,
// 0063 decision 7) that its function only calls, or passes on to
// parameters of the same kind, is given the borrowed underlying type
// func(...). A literal passed to it may then borrow; an owning value of
// the defined type is lent to it (the checker's coercion).

// lentParam reports whether v is such a parameter.
func (t *translator) lentParam(v *types.Var) bool {
	if t.lentParams == nil {
		t.planLentParams()
	}
	return t.lentParams[v]
}

// lentArg reports whether e is an argument passed to a lent parameter.
func (t *translator) lentArg(e ast.Expr) bool {
	call, ok := t.parent[e].(*ast.CallExpr)
	if !ok {
		return false
	}
	v := t.argParam(call, e)
	return v != nil && t.lentParam(v)
}

// argParam is the parameter of a declared function of the program that
// argument e of call is passed to (nil for variadic slots and others).
func (t *translator) argParam(call *ast.CallExpr, e ast.Expr) *types.Var {
	fn := t.calleeFunc(call)
	if fn == nil || t.funcs[fn] == nil {
		return nil
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return nil
	}
	i := argIndex(call, e)
	if i < 0 || i >= sig.Params().Len() || sig.Variadic() && i >= sig.Params().Len()-1 {
		return nil
	}
	return sig.Params().At(i)
}

func (t *translator) planLentParams() {
	t.lentParams = map[*types.Var]bool{}
	if t.opts.StdPath != "" {
		return
	}
	ifaceMethods := map[string]bool{}
	for _, tv := range t.info.Types {
		if tv.Type == nil {
			continue
		}
		if it, ok := tv.Type.Underlying().(*types.Interface); ok {
			for i := 0; i < it.NumMethods(); i++ {
				ifaceMethods[it.Method(i).Name()] = true
			}
		}
	}
	// the functions only called directly (a function value keeps its
	// declared type)
	valued := map[*types.Func]bool{}
	for id, obj := range t.info.Uses {
		fn, ok := obj.(*types.Func)
		if !ok {
			continue
		}
		var n ast.Node = id
		if sel, ok := t.parent[id].(*ast.SelectorExpr); ok && sel.Sel == id {
			n = sel
		}
		if ix, ok := t.parent[n].(*ast.IndexExpr); ok && ix.X == n {
			n = ix
		}
		if call, ok := t.parent[n].(*ast.CallExpr); !ok || call.Fun != n {
			valued[fn.Origin()] = true
		}
	}
	type cand struct {
		fd *ast.FuncDecl
		fl *ast.Field
	}
	cands := map[*types.Var]cand{}
	var order []*types.Var
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil || valued[fn] || fd.Type.TypeParams != nil {
			continue
		}
		if fd.Recv != nil && ifaceMethods[fn.Name()] {
			continue // may satisfy an interface: its signature stays
		}
		for _, fl := range fd.Type.Params.List {
			for _, id := range fl.Names {
				v, _ := t.info.Defs[id].(*types.Var)
				if v == nil || !t.namedFuncType(v.Type()) {
					continue
				}
				if n := v.Type().(*types.Named); n.NumMethods() > 0 || n.TypeParams() != nil {
					continue
				}
				if t.goCapturedParam(v) {
					continue
				}
				cands[v] = cand{fd, fl}
				order = append(order, v)
				t.lentParams[v] = true
			}
		}
	}
	if len(order) == 0 {
		return
	}
	uses := map[*types.Var][]*ast.Ident{}
	for _, v := range order {
		fd := cands[v].fd
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && t.info.Uses[id] == v {
				uses[v] = append(uses[v], id)
			}
			return true
		})
	}
	ok := func(v *types.Var) bool {
		fd := cands[v].fd
		for _, id := range uses[v] {
			var e ast.Expr = id
			for {
				p, isParen := t.parent[e].(*ast.ParenExpr)
				if !isParen {
					break
				}
				e = p
			}
			call, isCall := t.parent[e].(*ast.CallExpr)
			switch {
			case isCall && call.Fun == e:
			case isCall:
				w := t.argParam(call, e)
				if w == nil || !t.lentParams[w] {
					return false
				}
			default:
				return false
			}
			// every literal between the use and the function borrows
			for n := t.parent[id]; n != nil && n != ast.Node(fd); n = t.parent[n] {
				if _, isGo := n.(*ast.GoStmt); isGo {
					return false
				}
				if lit, isLit := n.(*ast.FuncLit); isLit && t.escapingLit(lit) {
					return false
				}
			}
		}
		return true
	}
	for changed := true; changed; {
		changed = false
		for _, v := range order {
			if t.lentParams[v] && !ok(v) {
				delete(t.lentParams, v)
				changed = true
			}
		}
	}
	// all names of a field or none
	for _, v := range order {
		for _, id := range cands[v].fl.Names {
			if w, _ := t.info.Defs[id].(*types.Var); w != nil && !t.lentParams[w] {
				delete(t.lentParams, v)
			}
		}
	}
}

// genLentParams writes the type of each lent parameter as the borrowed
// underlying func(...) of its defined type, with the defined type's
// parameter modes.
func (t *translator) genLentParams(f *ast.File) {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		for _, fl := range fd.Type.Params.List {
			if len(fl.Names) == 0 {
				continue
			}
			v, _ := t.info.Defs[fl.Names[0]].(*types.Var)
			if v == nil || !t.lentParam(v) {
				continue
			}
			t.replaceNode(fl.Type, t.lentFuncType(v.Type()))
		}
	}
}

func (t *translator) lentFuncType(ty types.Type) string {
	sig := ty.Underlying().(*types.Signature)
	sp := t.namedSpec(ty)
	var b strings.Builder
	b.WriteString("func(")
	ps := sig.Params()
	for i := 0; i < ps.Len(); i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		pv := ps.At(i)
		if pv.Name() != "" && pv.Name() != "_" {
			b.WriteString(pv.Name() + " ")
		}
		ty := pv.Type()
		if sig.Variadic() && i == ps.Len()-1 {
			b.WriteString("...")
			ty = ty.(*types.Slice).Elem()
			b.WriteString(t.gbcType(ty))
			continue
		}
		m := mOwned
		if sp != nil && i < len(sp.params) {
			m = sp.params[i]
		}
		b.WriteString(t.paramType(m, ty))
	}
	b.WriteString(")")
	rs := sig.Results()
	switch rs.Len() {
	case 0:
	case 1:
		b.WriteString(" " + t.gbcType(rs.At(0).Type()))
	default:
		b.WriteString(" (")
		for i := 0; i < rs.Len(); i++ {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(t.gbcType(rs.At(i).Type()))
		}
		b.WriteString(")")
	}
	return b.String()
}

// lentFuncArg reports whether argument e of call, a closure of an
// unnamed function type, is lent to the callee: the parameter it is
// passed to has the borrowed GBC type func(...) (0072 decision 13,
// dirhash's hash(files, osOpen) through a Hash). Such a parameter is a
// func(...) parameter of a declared function of the program that does
// not own it (goCapturedParam), a lent parameter (lentParam), or a
// func(...) parameter of the signature of a local variable or parameter
// of a defined function type of the program or of an unnamed function
// type, called directly. A variable holding a literal passed only there
// stays a borrowing closure; the checker verifies the callee does not
// keep it.
func (t *translator) lentFuncArg(call *ast.CallExpr, e ast.Expr) bool {
	if _, ok := t.typeOf(e).(*types.Signature); !ok {
		return false
	}
	if _, ok := t.parent[call].(*ast.GoStmt); ok {
		return false
	}
	if v := t.argParam(call, e); v != nil {
		if _, ok := v.Type().(*types.Signature); ok {
			return !t.goCapturedParam(v)
		}
		return t.lentParam(v)
	}
	if t.calleeFunc(call) != nil {
		return false // a library function, a method or a variadic slot
	}
	if tv, ok := t.info.Types[call.Fun]; ok && tv.IsType() {
		return false
	}
	id, ok := unparen(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	fv, ok := t.info.Uses[id].(*types.Var)
	if !ok || fv.Pkg() == nil || !t.local(fv.Pkg()) || t.global(fv) {
		return false
	}
	ft := fv.Type()
	if _, named := ft.(*types.Named); named && !t.namedFuncType(ft) {
		return false
	}
	sig, ok := ft.Underlying().(*types.Signature)
	if !ok {
		return false
	}
	i := argIndex(call, e)
	if i < 0 || i >= sig.Params().Len() || sig.Variadic() && i >= sig.Params().Len()-1 {
		return false
	}
	_, ok = sig.Params().At(i).Type().(*types.Signature)
	return ok
}
