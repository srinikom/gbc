package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// A captured variable moved and put back by the same statement
// (M94 T21, x/mod/module's CheckPath): a function literal that wraps a
// variable of its enclosing function,
//
//	defer func() {
//		if err != nil {
//			err = &InvalidPathError{Kind: "module", Path: path, Err: err}
//		}
//	}()
//
// moves err out of the captured variable, which GBC rejects in a
// closure ("cannot move captured variable err out of a borrowing
// closure (it may be called again)"). The statement assigns the
// variable again, so the move is written take(err): the value moves
// into the new one and the variable is left zero only until the
// assignment stores it, which every later call (and the enclosing
// function, after the closure) sees as in Go. Only `x = E` with x the
// variable itself (not a field or element of it) and x used exactly
// once in E, outside any function literal in E, qualifies; a closure
// that moves x without assigning it again keeps the error.

// putBackCapture reports whether e, the place of a rejected move out of
// a captured variable, is such a use.
func (t *translator) putBackCapture(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || t.global(v) {
		return false
	}
	// the statement around e, and the function literal around that
	var as *ast.AssignStmt
	var lit *ast.FuncLit
	for n := t.parent[id]; n != nil; n = t.parent[n] {
		if x, isAs := n.(*ast.AssignStmt); isAs && as == nil {
			as = x
		}
		if x, isLit := n.(*ast.FuncLit); isLit {
			lit = x
			break
		}
		if _, isDecl := n.(*ast.FuncDecl); isDecl {
			return false
		}
	}
	if as == nil || lit == nil || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return false
	}
	if !(as.Pos() > lit.Body.Pos() && as.End() <= lit.Body.End()) {
		return false
	}
	if v.Pos() >= lit.Pos() && v.Pos() < lit.End() {
		return false // declared in the literal: not a capture
	}
	l, ok := ast.Unparen(as.Lhs[0]).(*ast.Ident)
	if !ok || t.info.Uses[l] != types.Object(v) {
		return false
	}
	if !(id.Pos() >= as.Rhs[0].Pos() && id.End() <= as.Rhs[0].End()) {
		return false
	}
	n := 0
	nested := false
	ast.Inspect(as.Rhs[0], func(m ast.Node) bool {
		if _, isLit := m.(*ast.FuncLit); isLit {
			nested = nested || id.Pos() >= m.Pos() && id.End() <= m.End()
			ast.Inspect(m, func(k ast.Node) bool {
				if u, isID := k.(*ast.Ident); isID && t.info.Uses[u] == types.Object(v) {
					n++
				}
				return true
			})
			return false
		}
		if u, isID := m.(*ast.Ident); isID && t.info.Uses[u] == types.Object(v) {
			n++
		}
		return true
	})
	return n == 1 && !nested
}
