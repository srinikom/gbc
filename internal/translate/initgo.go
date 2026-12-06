package translate

import (
	"go/ast"
	"go/types"
)

// Goroutines started by an init that becomes an initializer
// (docs/design/0059-package-init-order.md decision 3). A goroutine
// started during package initialization is held until main starts
// (0059 decision 1), so it cannot observe when, during initialization,
// its go statement ran. The init's go statements that can move without
// changing what they start — a statement of the body's top level,
// starting a package function or a function literal that uses no local
// variable of the init, with constant arguments — move into a new
// init function after the initializer: a function the goroutine runs
// that reads the initialized variables then refers to them from an
// init (which Go's initialization order ignores), not from the
// initializer (an initialization cycle). Other go statements stay in
// the initializer.

// moveInitGos moves fd's movable go statements into an init function
// inserted after fd.
func (t *translator) moveInitGos(fd *ast.FuncDecl) {
	var moved []*ast.GoStmt
	for _, st := range fd.Body.List {
		if g, ok := st.(*ast.GoStmt); ok && t.movableGo(fd, g) {
			moved = append(moved, g)
		}
	}
	ed := t.ed[t.fileIndex(fd.Pos())]
	at := t.off(fd.End())
	for i, g := range moved {
		pre, post := "\n\t", ""
		if i == 0 {
			pre = "\n\n// goroutines of the init above (held until main, 0059)\nfunc init() {" + pre
		}
		if i == len(moved)-1 {
			post = "\n}"
		}
		// the statement with its own edits
		ed.insertCopyAt(at, 0, pre, t.off(g.Pos()), t.off(g.End()), post, true, 0)
		ed.moveOut(t.off(g.Pos()), t.off(g.End()))
	}
}

func (t *translator) movableGo(fd *ast.FuncDecl, g *ast.GoStmt) bool {
	switch f := unparen(g.Call.Fun).(type) {
	case *ast.Ident:
		fn, ok := t.info.Uses[f].(*types.Func)
		if !ok || t.funcs[fn] == nil {
			return false
		}
	case *ast.FuncLit:
		if t.usesLocalOf(f, fd) {
			return false
		}
	default:
		return false
	}
	for _, a := range g.Call.Args {
		if tv, ok := t.info.Types[a]; !ok || tv.Value == nil {
			return false
		}
	}
	return true
}

// usesLocalOf reports whether n refers to a variable declared in fd
// outside n.
func (t *translator) usesLocalOf(n ast.Node, fd *ast.FuncDecl) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && !found {
			if v, ok := t.info.Uses[id].(*types.Var); ok && v.Pos() >= fd.Pos() && v.Pos() < fd.End() && (v.Pos() < n.Pos() || v.Pos() >= n.End()) {
				found = true
			}
		}
		return !found
	})
	return found
}
