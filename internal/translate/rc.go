package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// -rc (docs/design/0016-translator.md, 0012): a pointer type *T whose
// values GBC reports as aliased becomes rc[cell[T]]. &T{...} and new(T)
// make rc(cell(T{...})); copies become clone(p) (an exact clone: another
// handle to the same object); field and method accesses go through
// p.Borrow() or, when the statement writes through p, p.BorrowMut() —
// one guard kind per statement and handle, so that a statement reading
// and writing the same object does not trip the run-time borrow check.

// rcElem returns the named type T when ty is *T with T marked for rc.
func (t *translator) rcElem(ty types.Type) *types.Named {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return nil
	}
	n, ok := p.Elem().(*types.Named)
	if !ok || !t.rcTypes[n.Obj()] {
		return nil
	}
	return n
}

// markRC marks the element type of a pointer type for rc sharing; it
// reports whether anything changed.
func (t *translator) markRC(ty types.Type, at token.Pos) bool {
	p, ok := ty.(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)
	if !ok || !t.local(n.Obj().Pkg()) || t.rcTypes[n.Obj()] {
		return false
	}
	// M49 rule 3 (human, 2026-12-04): a type is shared only from its own
	// package; aliasing in an importer keeps the error, whose suggestion
	// is //gbc:shared on the type
	if fi := t.fileIndex(at); fi >= 0 && t.pkgs[t.pkgOfFile[fi]] != n.Obj().Pkg() {
		return false
	}
	t.rcTypes[n.Obj()] = true
	t.warnf(at, "-rc: *%s values are shared through rc[cell[%s]] (one allocation with two counters per object, run-time borrow checks; cycles leak and are reported by -leakcheck; rc values cannot reach goroutines)", n.Obj().Name(), n.Obj().Name())
	return true
}

// syncElem: ty is *T with T marked //gbc:shared sync (arc[mutex[T]]).
func (t *translator) syncElem(ty types.Type) bool {
	n := t.rcElem(ty)
	return n != nil && t.syncTypes[n.Obj()]
}

// rcCtor is the constructor prefix of a shared *T: rc(cell( or, for
// //gbc:shared sync, arc(mutex(.
func (t *translator) rcCtor(ty types.Type) string {
	if t.arcElem(ty) {
		return "arc("
	}
	if t.syncElem(ty) {
		return "arc(mutex("
	}
	return "rc(cell("
}

// rcClose closes rcCtor.
func (t *translator) rcClose(ty types.Type) string {
	if t.arcElem(ty) {
		return ")"
	}
	return "))"
}

// rcFieldMove: se reads a non-Copy field through a handle in a context
// that takes ownership, and copying it is exact.
func (t *translator) rcFieldMove(se *ast.SelectorExpr) bool {
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.FieldVal {
		return false
	}
	ty := t.typeOf(se)
	if isCopy(ty) || !t.exactClone(ty) || t.weakField(se) != nil || t.weakStep(se) {
		return false
	}
	if c, ok := t.parent[se].(*ast.CallExpr); ok {
		// only append keeps an argument; other calls (fmt.Println's
		// ...any) borrow it, and the repair handles owned parameters
		b, isBuiltin := t.builtinName(c)
		return isBuiltin && b == "append" && c.Args[0] != ast.Expr(se)
	}
	return t.ownedContext(se)
}

// rcRecv: x names the receiver of a method of an rc type, which is a
// borrow of the value (ref[T] or mut[T]), not a handle: its accesses
// need no guard.
func (t *translator) rcRecv(x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil {
		return false
	}
	_, borrowed := t.modes[v]
	return borrowed && t.isReceiver(v)
}

type rcKey struct {
	stmt ast.Node
	root string
}

// genRC rewrites one file for the rc types.
func (t *translator) genRC(f *ast.File) {
	if len(t.rcTypes) == 0 {
		return
	}
	// statement-level guard kinds
	writes := map[rcKey]bool{}
	var accesses []ast.Expr
	ast.Inspect(f, func(n ast.Node) bool {
		var x ast.Expr
		switch e := n.(type) {
		case *ast.SelectorExpr:
			if t.rcElem(t.typeOf(e.X)) == nil || t.rcRecv(e.X) || t.arcElem(t.typeOf(e.X)) {
				return true // arc types: no guard, the handle derefs shared (0060)
			}
			sel := t.info.Selections[e]
			if sel == nil {
				return true
			}
			if sel.Kind() == types.MethodVal {
				if fn, _ := sel.Obj().(*types.Func); fn != nil && t.handleMethod(fn) != "" {
					return true // called with the handle (handlemethods.go)
				}
			}
			x = e.X
			w := false
			switch sel.Kind() {
			case types.FieldVal:
				w = t.placeEffect(e, e.Sel)&(effMut|effLocal|effReassign) != 0
			case types.MethodVal:
				if fn, ok := sel.Obj().(*types.Func); ok {
					w = t.recvMode(fn) == mMut
				}
			}
			k := rcKey{t.stmtOf(e), t.rcRoot(x)}
			writes[k] = writes[k] || w
			accesses = append(accesses, e)
		case *ast.StarExpr:
			if t.rcElem(t.typeOf(e.X)) == nil || t.rcRecv(e.X) || t.arcElem(t.typeOf(e.X)) {
				return true
			}
			if tv, ok := t.info.Types[e]; ok && tv.IsType() {
				return true
			}
			k := rcKey{t.stmtOf(e), t.rcRoot(e.X)}
			writes[k] = writes[k] || t.placeEffect(e, nil)&(effMut|effLocal|effReassign) != 0
			accesses = append(accesses, e)
		}
		return true
	})
	// a statement that writes through a handle holds one exclusive
	// guard for all its accesses: _r := p.BorrowMut(); stmt; _r.Release()
	guards := map[rcKey]string{}
	lockCount := map[rcKey]int{}
	for _, a := range accesses {
		var x ast.Expr
		switch e := a.(type) {
		case *ast.SelectorExpr:
			x = e.X
		case *ast.StarExpr:
			x = e.X
		}
		lockCount[rcKey{t.stmtOf(a), t.rcRoot(x)}]++
	}
	for _, a := range accesses {
		var x ast.Expr
		switch e := a.(type) {
		case *ast.SelectorExpr:
			x = e.X
		case *ast.StarExpr:
			x = e.X
		}
		k := rcKey{t.stmtOf(a), t.rcRoot(x)}
		sync := t.syncElem(t.typeOf(x))
		if !writes[k] && !sync {
			t.wrapNode(x, "", ".Borrow()", lvClone+1)
			if se, ok := a.(*ast.SelectorExpr); ok && !t.clones[a] && t.rcFieldMove(se) {
				// a field moved out through the shared guard: an exact
				// clone (GBC reports the move at the statement, where
				// the repair cannot find the field)
				t.wrapNode(a, "clone(", ")", lvClone)
			}
			continue
		}
		// //gbc:shared sync (shared.go): every access locks, one guard
		// per statement and handle (a second LockChecked would panic)
		lock, release := ".BorrowMut()", ".Release()"
		if sync {
			lock, release = ".LockChecked()", ".Unlock()"
			if se, ok := a.(*ast.SelectorExpr); ok && !t.clones[a] && t.rcFieldMove(se) {
				t.wrapNode(a, "clone(", ")", lvClone)
			}
		}
		g, ok := guards[k]
		if sync && !ok {
			t.checkRelock(k.stmt, k.root, t.rcElem(t.typeOf(x)).Obj())
		}
		if !ok {
			if st, ok2 := t.hoistPoint(a); ok2 && ast.Node(st) == k.stmt && isStable(x) && !t.rcThrough(x) {
				// named after the access: a statement may hold guards
				// of several handles
				g = t.freshName(a, "r")
				t.insertAt(st.Pos(), g+" := "+k.root+lock+"; ")
				switch st.(type) {
				case *ast.ReturnStmt, *ast.BranchStmt:
				default:
					t.insertAt(st.End(), "; "+g+release)
				}
			}
			guards[k] = g
		}
		if g == "" {
			if sync && lockCount[k] > 1 {
				t.errorf(a.Pos(), "%s is //gbc:shared sync: write this statement's accesses to %s as separate statements (each takes the lock)", t.srcOf(x), t.srcOf(x))
			}
			t.wrapNode(x, "", lock, lvClone+1)
		} else {
			t.replaceNode(x, g)
			t.markHandled(x)
		}
	}
	// p = <reads through p>: the guard would still borrow p when p is
	// assigned; evaluate the new value first
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 || t.rcElem(t.typeOf(as.Lhs[0])) == nil {
			return true
		}
		root := t.srcOf(as.Lhs[0])
		reads := false
		ast.Inspect(as.Rhs[0], func(m ast.Node) bool {
			if se, ok := m.(*ast.SelectorExpr); ok && t.rcElem(t.typeOf(se.X)) != nil && t.srcOf(se.X) == root {
				reads = true
			}
			return true
		})
		if !reads {
			return true
		}
		if fs, ok := t.parent[as].(*ast.ForStmt); ok && fs.Post == ast.Stmt(as) {
			// for p := ...; p != nil; p = p.next
			se, ok := unparen(as.Rhs[0]).(*ast.SelectorExpr)
			if !ok || t.srcOf(se.X) != root {
				t.errorf(as.Pos(), "-rc: write the loop step as %s = %s.field", root, root)
				return true
			}
			t.replaceNode(as.Rhs[0], t.rcStepHelper(t.typeOf(se.X), se.Sel.Name, t.typeOf(se))+"(&"+root+")")
			return true
		}
		if st, ok := t.hoistPoint(as.Rhs[0]); ok {
			t.tmp++
			name := fmt.Sprintf("_t%d", t.tmp)
			for t.usedName(name) {
				t.tmp++
				name = fmt.Sprintf("_t%d", t.tmp)
			}
			t.edFor(as).hoistAll(t.off(st.Pos()), t.off(as.Rhs[0].Pos()), t.off(as.Rhs[0].End()), name)
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.StarExpr:
			// the type *T
			if tv, ok := t.info.Types[e]; ok && tv.IsType() && t.rcElem(tv.Type) != nil && !t.weakTypes[e] {
				t.replaceNode(e, t.gbcType(tv.Type))
				return false
			}
		case *ast.UnaryExpr:
			if e.Op != token.AND || t.rcElem(t.typeOf(e)) == nil {
				return true
			}
			if id, ok := unparen(e.X).(*ast.Ident); ok && t.arcLocals[t.varOf(id)] {
				t.replaceNode(e, id.Name) // the handle (0060 decision 4)
				return false
			}
			if _, ok := unparen(e.X).(*ast.CompositeLit); ok {
				t.replaceRange(e.Pos(), e.X.Pos(), t.rcCtor(t.typeOf(e)))
				// a closing suffix of e (not a statement insertion), so
				// text inserted after the statement stays outside it
				t.wrapNode(e, "", t.rcClose(t.typeOf(e)), lvAdapt-1)
			} else {
				t.errorf(e.Pos(), "-rc: cannot share the address of %s; allocate the object with &%s{...}", t.srcOf(e.X), t.rcElem(t.typeOf(e)).Obj().Name())
			}
		case *ast.CallExpr:
			if b, ok := t.builtinName(e); ok && b == "new" && t.rcElem(t.typeOf(e)) != nil {
				elem := t.srcOf(e.Args[0])
				if t.arcElem(t.typeOf(e)) {
					elem = t.gbcType(t.typeOf(e).(*types.Pointer).Elem())
				}
				t.replaceNode(e, t.rcCtor(t.typeOf(e))+elem+"{}"+t.rcClose(t.typeOf(e)))
				return false
			}
		}
		return true
	})
}

// stmtOf returns the innermost statement containing n (not a block).
func (t *translator) stmtOf(n ast.Node) ast.Node {
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		switch p.(type) {
		case *ast.BlockStmt:
			continue
		case ast.Stmt:
			return p
		}
	}
	return nil
}

// isStable reports whether evaluating e twice gives the same place (no
// calls).
// rcThrough reports whether e reads through a shared handle (p.f with
// p rc): the hoisted guard's text would not have that access rewritten,
// so the guard of such a root is taken in place.
func (t *translator) rcThrough(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		var x ast.Expr
		switch n := n.(type) {
		case *ast.SelectorExpr:
			x = n.X
		case *ast.StarExpr:
			x = n.X
		}
		if x != nil && t.rcElem(t.typeOf(x)) != nil {
			found = true
		}
		return !found
	})
	return found
}

func isStable(e ast.Expr) bool {
	ok := true
	ast.Inspect(e, func(n ast.Node) bool {
		if _, c := n.(*ast.CallExpr); c {
			ok = false
		}
		return ok
	})
	return ok
}

// rcStepHelper generates "func _rc_T_f(p ref[rc[cell[T]]]) U { return
// clone(p.Borrow().f) }" for loop steps p = p.f.
func (t *translator) rcStepHelper(pt types.Type, field string, ft types.Type) string {
	elem := t.rcElem(pt).Obj().Name()
	name := "_rc_" + elem + "_" + field
	decl, args := t.tparamList(pt, ft)
	if st, ok := t.rcElem(pt).Underlying().(*types.Struct); ok {
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() == field && t.weakFields[st.Field(i)] != nil {
				// a weak back pointer: upgrade it (weak.go)
				t.addHelper(name, fmt.Sprintf("func %s%s(p ref[%s]) %s {\n\tq, _ := p.Borrow().%s.Upgrade()\n\treturn q\n}\n", name, decl, t.gbcType(pt), t.gbcType(ft), field))
				return name + args
			}
		}
	}
	read := ".Borrow()"
	if t.syncElem(pt) {
		read = ".LockChecked()"
	}
	t.addHelper(name, fmt.Sprintf("func %s%s(p ref[%s]) %s {\n\treturn clone(p%s.%s)\n}\n", name, decl, t.gbcType(pt), t.gbcType(ft), read, field))
	return name + args
}

// tparamList returns the declaration "[T any, ...]" and the explicit
// instantiation "[T, ...]" for the type parameters occurring in tys (in
// order of first occurrence), or "", "" if there are none: a helper
// generated inside a generic function declares the parameters its types
// use, and its calls pass them (GBC cannot infer them through
// rc[cell[...]]).
func (t *translator) tparamList(tys ...types.Type) (string, string) {
	var tps []*types.TypeParam
	seen := map[*types.TypeParam]bool{}
	var walk func(ty types.Type)
	walk = func(ty types.Type) {
		switch ty := ty.(type) {
		case *types.TypeParam:
			if !seen[ty] {
				seen[ty] = true
				tps = append(tps, ty)
			}
		case *types.Named:
			for i := 0; i < ty.TypeArgs().Len(); i++ {
				walk(ty.TypeArgs().At(i))
			}
		case *types.Pointer:
			walk(ty.Elem())
		case *types.Slice:
			walk(ty.Elem())
		case *types.Array:
			walk(ty.Elem())
		case *types.Map:
			walk(ty.Key())
			walk(ty.Elem())
		case *types.Chan:
			walk(ty.Elem())
		}
	}
	for _, ty := range tys {
		walk(ty)
	}
	if len(tps) == 0 {
		return "", ""
	}
	decl := make([]string, len(tps))
	args := make([]string, len(tps))
	for i, tp := range tps {
		args[i] = tp.Obj().Name()
		decl[i] = args[i] + " " + t.gbcType(tp.Constraint())
	}
	return "[" + strings.Join(decl, ", ") + "]", "[" + strings.Join(args, ", ") + "]"
}
