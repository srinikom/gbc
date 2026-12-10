package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// A type assertion x.(*T) on an owned interface variable x lends a
// shared ref[T] in GBC (0005); Go code that then calls a mutating
// method through it (x.(*image.RGBA).Set(...), or p := x.(*T);
// p.Set(...)) needs the mutable assertion mut(x).(*T) (M82 T1: a
// //gbc:clone sub-image written through its concrete type). The checker
// still decides whether x may be borrowed mutably there.

// genAssertMut wraps the subject of e in mut(...) when e's result is
// written through.
func (t *translator) genAssertMut(e *ast.TypeAssertExpr) {
	if e.Type == nil || !isIfaceType(t.typeOf(e.X)) {
		return
	}
	if _, ptr := t.typeOf(e).(*types.Pointer); !ptr {
		return
	}
	id, ok := unparen(e.X).(*ast.Ident)
	if !ok {
		return
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || t.global(v) || t.isParam(v) {
		return
	}
	if !t.mutatedThrough(e, 0) {
		return
	}
	t.wrapNode(e.X, "mut(", ")", lvAdapt)
}

// mutatedThrough reports whether the pointer e is the receiver of a
// method with a mut receiver, directly or through a local it
// initializes.
func (t *translator) mutatedThrough(e ast.Expr, depth int) bool {
	if depth > 3 {
		return false
	}
	var n ast.Node = e
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	switch p := t.parent[n].(type) {
	case *ast.SelectorExpr:
		if c, ok := t.parent[p].(*ast.CallExpr); ok && c.Fun == ast.Expr(p) {
			if fn, ok := t.info.Uses[p.Sel].(*types.Func); ok {
				return t.recvMode(fn) == mMut
			}
		}
	case *ast.AssignStmt:
		if p.Tok != token.DEFINE || len(p.Lhs) != 1 || len(p.Rhs) != 1 {
			return false
		}
		id, ok := p.Lhs[0].(*ast.Ident)
		if !ok {
			return false
		}
		w, _ := t.info.Defs[id].(*types.Var)
		for _, u := range t.usesOf(w) {
			if t.mutatedThrough(u, depth+1) {
				return true
			}
		}
	}
	return false
}
