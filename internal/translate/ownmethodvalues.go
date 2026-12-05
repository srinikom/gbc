package translate

import (
	"go/ast"
	"go/types"
)

// Owning method values (docs/design/0044-consuming-receivers.md
// decisions 4-5). A method value x.M that outlives its statement
// (escapingLit's positions: returned, stored, sent, appended) becomes
// GBC's owning method value &x.M, which moves x into the closure (copies
// a Copy x). A method value of a consuming method (//gbc:recv own) is
// rejected by GBC (each call would consume the receiver; gohints.go words
// it). go v.M(args) of a method with a Go value receiver that GBC
// borrows becomes go (&v.M)(args): Go copies the receiver at the go
// statement, the goroutine owns it in GBC.
//
// Go's value receivers copy x when the method value is created, so the
// owning copy matches. Go's pointer receivers share x: a non-Copy x
// moves (a later use is "use of moved value"), a Copy x is copied, which
// differs from Go when the method or later code writes x while both are
// used; checkMethodValueCopy rejects that, as for captures
// (capturecopy.go).

// methodValue returns the method of the method value se (not called),
// or nil.
func (t *translator) methodValue(se *ast.SelectorExpr) *types.Func {
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.MethodVal {
		return nil
	}
	if call, ok := t.parent[se].(*ast.CallExpr); ok && unparen(call.Fun) == ast.Expr(se) {
		return nil
	}
	var n ast.Node = se
	for {
		p, ok := t.parent[n].(*ast.ParenExpr)
		if !ok {
			break
		}
		n = p
	}
	if call, ok := t.parent[n].(*ast.CallExpr); ok && unparen(call.Fun) == ast.Expr(se) {
		return nil
	}
	fn, _ := sel.Obj().(*types.Func)
	return fn
}

// owningMethodValue reports whether the method value se becomes &se.
func (t *translator) owningMethodValue(se *ast.SelectorExpr) bool {
	fn := t.methodValue(se)
	if fn == nil || t.funcs[fn] == nil {
		return false // interface and library methods keep GBC's rules
	}
	if isIfaceType(t.typeOf(se.X)) {
		return false
	}
	return t.escapingLit(se)
}

// goMethodValue rewrites go v.M(args), M a method with a Go value
// receiver that GBC borrows, to go (&v.M)(args).
func (t *translator) goMethodValue(call *ast.CallExpr) {
	se, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !t.goOwnsReceiver(se) {
		return
	}
	t.wrapNode(se, "(&", ")", lvAdapt)
}

// goOwnsReceiver reports whether se, the callee of a go statement, is a
// method of this program with a Go value receiver that GBC borrows.
func (t *translator) goOwnsReceiver(se *ast.SelectorExpr) bool {
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.MethodVal {
		return false
	}
	fn, _ := sel.Obj().(*types.Func)
	if fn == nil || t.funcs[fn] == nil || t.consumesRecv(fn) || isIfaceType(t.typeOf(se.X)) {
		return false
	}
	if _, ptr := fn.Type().(*types.Signature).Recv().Type().(*types.Pointer); ptr {
		return false // Go shares *v with the goroutine: GBC's error stands
	}
	m := t.recvMode(fn)
	return m == mRef || m == mMut
}

// checkMethodValueCopy rejects the owning method value se when Go shares
// its receiver variable (a pointer receiver) and GBC's copy would be
// observable: the method or other code writes the variable while code
// after se (or another iteration's method value) also uses it. It runs
// when se is rewritten (genTypes), once the modes are known.
func (t *translator) checkMethodValueCopy(se *ast.SelectorExpr) {
	fn := t.methodValue(se)
	if fn == nil {
		return
	}
	if _, ptr := fn.Type().(*types.Signature).Recv().Type().(*types.Pointer); !ptr {
		return // a value receiver: Go copies too
	}
	v := t.rootVar(se.X)
	if v == nil || t.global(v) || !isCopy(v.Type()) {
		return
	}
	inside := func(n ast.Node, outer ast.Node) bool { return outer.Pos() <= n.Pos() && n.End() <= outer.End() }
	var loop ast.Node
	for n := t.parent[se]; n != nil; n = t.parent[n] {
		if _, ok := n.(*ast.FuncDecl); ok {
			break
		}
		if _, ok := n.(*ast.FuncLit); ok {
			break
		}
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			if !inside(posNode(v.Pos()), n) {
				loop = n
			}
		}
	}
	writes := t.recvMode(fn) == mMut
	var other ast.Node
	for _, id := range t.uses[v] {
		if inside(id, se) {
			continue
		}
		after := id.Pos() >= se.End() || loop != nil && inside(id, loop)
		if !after {
			continue
		}
		if t.useEffect(id)&effWrite != 0 {
			writes = true
		}
		if other == nil {
			other = id
		}
	}
	if loop != nil && writes && other == nil {
		other = se // another iteration's method value
	}
	if !writes || other == nil {
		return
	}
	const fix = "call %s(...) where it is needed, or keep %s in a variable only the method value uses"
	if other == ast.Node(se) {
		t.errorf(se.Pos(), "%s would be an owning method value with its own copy of %s in each iteration, where Go's method values share %s and %s changes it: "+fix, t.srcOf(se), v.Name(), v.Name(), fn.Name(), t.srcOf(se), v.Name())
		return
	}
	line := t.fset.Position(other.Pos()).Line
	t.errorf(se.Pos(), "%s would be an owning method value with its own copy of %s, where Go's method value shares %s with the code after it (line %d), and one of them changes it: "+fix, t.srcOf(se), v.Name(), v.Name(), line, t.srcOf(se), v.Name())
}
