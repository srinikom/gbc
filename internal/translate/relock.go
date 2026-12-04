package translate

import (
	"go/ast"
	"go/types"
)

// Re-entrant locking of //gbc:shared sync values, at compile time
// (review 2026-12-03: a compile error, with LockChecked as the run-time
// backstop). A statement that locks a sync handle of type T (rc.go)
// holds the lock until it ends; a call in it that may lock a T again on
// the same goroutine would deadlock, so it is an error at the call.
//
// The call graph is followed through direct calls and methods, closures
// written in the statement, calls through a function value (every
// function and closure of the program with that signature), interface
// method calls (every method with that name and signature), and calls
// into other packages that receive a value with a method that locks T
// (fmt.Println(w) calling w.String()). go and defer statements are not
// checked: they do not run while the statement holds the lock.

// relockUnit is a function declaration or a function literal; a literal
// is also part of the unit it is written in.
type relockGraph struct {
	direct map[ast.Node]map[*types.TypeName]bool
	edges  map[ast.Node][]ast.Node
	locks  map[ast.Node]map[*types.TypeName]bool // closed over edges
	// calleesFn: the units a call may run
	calleesFn func(*ast.CallExpr) []ast.Node
}

// syncLockSite: the //gbc:shared sync type n locks in rc.go's rewrite,
// or nil.
func (t *translator) syncLockSite(n ast.Node) *types.TypeName {
	var x ast.Expr
	switch e := n.(type) {
	case *ast.SelectorExpr:
		sel := t.info.Selections[e]
		if sel == nil {
			return nil
		}
		if sel.Kind() == types.MethodVal {
			if fn, _ := sel.Obj().(*types.Func); fn != nil && t.handleMethod(fn) != "" {
				return nil
			}
		}
		x = e.X
	case *ast.StarExpr:
		if tv, ok := t.info.Types[e]; ok && tv.IsType() {
			return nil
		}
		x = e.X
	default:
		return nil
	}
	if !t.syncElem(t.typeOf(x)) || t.rcRecv(x) {
		return nil
	}
	return t.rcElem(t.typeOf(x)).Obj()
}

func (t *translator) relockGraph() *relockGraph {
	if t.relock != nil {
		return t.relock
	}
	g := &relockGraph{direct: map[ast.Node]map[*types.TypeName]bool{}, edges: map[ast.Node][]ast.Node{}}
	t.relock = g
	var units []ast.Node
	byFunc := map[*types.Func]ast.Node{}
	for _, fn := range t.funcList {
		if fd := t.funcs[fn]; fd.Body != nil {
			units = append(units, fd)
			byFunc[fn] = fd
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if fl, ok := n.(*ast.FuncLit); ok {
				units = append(units, fl)
			}
			return true
		})
	}
	sigOf := func(u ast.Node) types.Type {
		switch u := u.(type) {
		case *ast.FuncDecl:
			return t.info.Defs[u.Name].Type()
		case *ast.FuncLit:
			return t.typeOf(u)
		}
		return nil
	}
	// lockers of a value's methods (for calls into other packages)
	methodUnits := func(ty types.Type) []ast.Node {
		var out []ast.Node
		ms := types.NewMethodSet(ty)
		if _, isPtr := ty.(*types.Pointer); !isPtr {
			ms = types.NewMethodSet(types.NewPointer(ty))
		}
		for i := 0; i < ms.Len(); i++ {
			if fn, ok := ms.At(i).Obj().(*types.Func); ok && byFunc[fn.Origin()] != nil {
				out = append(out, byFunc[fn.Origin()])
			}
		}
		return out
	}
	sigUnits := func(ft types.Type) []ast.Node {
		var out []ast.Node
		for _, u := range units {
			if s := sigOf(u); s != nil && types.Identical(sigNoRecv(s), ft.Underlying()) {
				out = append(out, u)
			}
		}
		return out
	}
	g.calleesFn = func(call *ast.CallExpr) []ast.Node {
		var out []ast.Node
		fn := t.calleeFunc(call)
		switch {
		case fn != nil && byFunc[fn] != nil:
			return []ast.Node{byFunc[fn]}
		case fn != nil && isIfaceMethod(fn):
			// every method of the program with this name and signature
			for _, u := range units {
				if fd, ok := u.(*ast.FuncDecl); ok && fd.Recv != nil && fd.Name.Name == fn.Name() &&
					types.Identical(sigNoRecv(t.info.Defs[fd.Name].Type()), sigNoRecv(fn.Type())) {
					out = append(out, u)
				}
			}
			return out
		case fn != nil:
			// another package: the methods of what it receives, and the
			// functions of a function value's signature
			for _, a := range call.Args {
				at := t.typeOf(a)
				if _, isFunc := at.Underlying().(*types.Signature); isFunc {
					if _, lit := unparen(a).(*ast.FuncLit); !lit {
						out = append(out, sigUnits(at)...)
					}
					continue
				}
				out = append(out, methodUnits(at)...)
			}
			return out
		}
		if tv, ok := t.info.Types[call.Fun]; ok && (tv.IsType() || tv.IsBuiltin()) {
			return nil
		}
		if _, ok := unparen(call.Fun).(*ast.FuncLit); ok {
			return nil // the literal is part of the enclosing unit
		}
		// a function value: everything of its signature
		return sigUnits(t.typeOf(call.Fun))
	}
	for _, u := range units {
		direct := map[*types.TypeName]bool{}
		var body *ast.BlockStmt
		switch u := u.(type) {
		case *ast.FuncDecl:
			body = u.Body
		case *ast.FuncLit:
			body = u.Body
		}
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.GoStmt:
				return false // runs on another goroutine
			case *ast.CallExpr:
				g.edges[u] = append(g.edges[u], g.calleesFn(n)...)
			}
			if tn := t.syncLockSite(n); tn != nil {
				direct[tn] = true
			}
			return true
		})
		g.direct[u] = direct
	}
	// close over the edges
	g.locks = map[ast.Node]map[*types.TypeName]bool{}
	for _, u := range units {
		g.locks[u] = map[*types.TypeName]bool{}
		for tn := range g.direct[u] {
			g.locks[u][tn] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, u := range units {
			for _, v := range g.edges[u] {
				for tn := range g.locks[v] {
					if !g.locks[u][tn] {
						g.locks[u][tn] = true
						changed = true
					}
				}
			}
		}
	}
	return g
}

func isIfaceMethod(fn *types.Func) bool {
	sig, _ := fn.Type().(*types.Signature)
	return sig != nil && sig.Recv() != nil && types.IsInterface(sig.Recv().Type())
}

func sigNoRecv(ty types.Type) types.Type {
	s, ok := ty.(*types.Signature)
	if !ok {
		return ty
	}
	return types.NewSignatureType(nil, nil, nil, s.Params(), s.Results(), s.Variadic())
}

// checkRelock reports the calls in stmt that may lock tn again while
// stmt holds tn's lock through root.
func (t *translator) checkRelock(stmt ast.Node, root string, tn *types.TypeName) {
	switch stmt.(type) {
	case *ast.GoStmt, *ast.DeferStmt:
		return
	}
	g := t.relockGraph()
	var calls []*ast.CallExpr
	var lits []*ast.FuncLit
	ast.Inspect(stmt, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			calls = append(calls, n)
		case *ast.FuncLit:
			lits = append(lits, n)
		}
		return true
	})
	report := func(n ast.Node) {
		t.errorf(n.Pos(), "%s is locked for this statement (%s is //gbc:shared sync) and this code may lock a %s again (deadlock): read what it needs from %s in an earlier statement", root, tn.Name(), tn.Name(), root)
	}
	// one error per statement: at a closure written in it that locks,
	// else at the first call that may
	for _, fl := range lits {
		if g.locks[fl][tn] {
			report(fl)
			return
		}
	}
	for _, c := range calls {
		for _, u := range g.calleesFn(c) {
			if g.locks[u][tn] {
				report(c)
				return
			}
		}
	}
}
