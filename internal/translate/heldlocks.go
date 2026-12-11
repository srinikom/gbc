package translate

import (
	"go/ast"
	"go/types"
)

// No second lock path (docs/design/0047-deferred-references-and-held-
// guards.md decision 6). A mutex the translator infers (no
// //gbc:guards) is locked implicitly around each access to its data
// outside a lock region (mutex.go, outsideGuard). Go takes no lock there,
// so such an access reached while the same mutex is held deadlocks in
// GBC where Go runs: the "Locked" helper called from a region. It is an
// error at the call. For a mutex field the check follows methods called
// on the region's receiver (the same value: always a deadlock); for a
// package-level or local mutex (one value) every call, as relock.go does
// for //gbc:shared sync types. Explicit Lock calls are not checked: Go
// re-locks there too.

// implicitSite: where the translator would lock p implicitly: the node
// and, for a field mutex, the receiver expression it locks through.
type implicitSite struct {
	at   ast.Expr
	recv ast.Expr
}

// implicitSites lists p's implicit lock sites inside n (go statements
// excluded: they lock on another goroutine).
func (t *translator) implicitSites(p *mutexPlan, n ast.Node) []implicitSite {
	var out []implicitSite
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.GoStmt:
			return false
		case *ast.SelectorExpr:
			fv, _ := t.info.Uses[x.Sel].(*types.Var)
			if fv == nil || !fv.IsField() || t.guardedBy[fv] != p || p.kind != muField {
				return true
			}
			if r := t.inRegion(p, x.Pos()); r != nil && t.srcOf(x.X) == r.recv {
				return true
			}
			out = append(out, implicitSite{x, x.X})
		case *ast.Ident:
			v, _ := t.info.Uses[x].(*types.Var)
			if v == nil || t.guardedBy[v] != p || p.kind == muField {
				return true
			}
			if t.inRegion(p, x.Pos()) == nil {
				out = append(out, implicitSite{x, nil})
			}
		}
		return true
	})
	return out
}

// recvVar: the receiver variable of method fd, or nil.
func (t *translator) recvVar(fd *ast.FuncDecl) *types.Var {
	if fd.Recv == nil || len(fd.Recv.List) != 1 || len(fd.Recv.List[0].Names) != 1 {
		return nil
	}
	v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
	return v
}

// checkHeldLocks reports, in file fi, the calls in lock regions of
// inferred mutexes that reach an implicit lock of the same mutex.
func (t *translator) checkHeldLocks(fi int) {
	t.checkHookRelocks(fi)
	for _, p := range t.mutexList() {
		if p.declared || p.unlocked || len(p.guarded) == 0 {
			continue // //gbc:guards: unlocked accesses are errors already
		}
		var selfLocks map[*ast.FuncDecl]implicitSite
		var unitLocks map[ast.Node]bool
		if p.kind == muField {
			selfLocks = t.selfLockers(p)
		} else {
			unitLocks = t.unitLockers(p)
		}
		for _, r := range p.regions {
			if t.fileIndex(r.from) != fi {
				continue
			}
			for _, call := range t.regionCalls(r) {
				if p.kind == muField {
					se, ok := unparen(call.Fun).(*ast.SelectorExpr)
					if !ok || t.srcOf(se.X) != r.recv {
						continue
					}
					fn := t.calleeFunc(call)
					fd := t.funcs[fn]
					if fd == nil {
						continue
					}
					if s, ok := selfLocks[fd]; ok {
						t.errorf(call.Pos(), "%s.%s is locked here and %s would lock it again where it uses %s (GBC locks each access outside a lock region; Go does not lock there): mark %s //gbc:locked %s", r.recv, p.mu.Name(), t.srcOf(call.Fun), t.srcOf(s.at), fd.Name.Name, p.mu.Name())
						break
					}
					continue
				}
				for _, u := range t.callUnits(call) {
					if unitLocks[u] {
						t.errorf(call.Pos(), "%s is locked here and this call may lock it again (GBC locks each access to %s outside a lock region; Go does not lock there): read or write %s in the locked statements instead", p.mu.Name(), t.guardedNames(p), t.guardedNames(p))
						break
					}
				}
			}
		}
	}
}

func (t *translator) guardedNames(p *mutexPlan) string {
	s := ""
	for i, v := range p.guarded {
		if i > 0 {
			s += ", "
		}
		s += v.Name()
	}
	return s
}

// regionCalls lists the calls run while region r holds its lock, in
// source order: not in go statements, nor in defer statements unless
// the region lasts until the function returns, nor in function
// literals (they run when called).
func (t *translator) regionCalls(r *muRegion) []*ast.CallExpr {
	var out []*ast.CallExpr
	f := t.files[t.fileIndex(r.from)]
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil || n.End() <= r.from || n.Pos() >= r.to {
			return n != nil && n.Pos() < r.to
		}
		switch x := n.(type) {
		case *ast.GoStmt, *ast.FuncLit:
			return false
		case *ast.DeferStmt:
			return r.deferred || r.helper != nil // a helper's defers run while its caller holds the lock
		case *ast.CallExpr:
			if x.Pos() >= r.from {
				out = append(out, x)
			}
		}
		return true
	})
	return out
}

// selfLockers: the methods that lock p implicitly through their own
// receiver, directly or by calling such a method on it.
func (t *translator) selfLockers(p *mutexPlan) map[*ast.FuncDecl]implicitSite {
	out := map[*ast.FuncDecl]implicitSite{}
	type edge struct{ from, to *ast.FuncDecl }
	var edges []edge
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		rv := t.recvVar(fd)
		if rv == nil || fd.Body == nil {
			continue
		}
		isRecv := func(e ast.Expr) bool {
			id, ok := unparen(e).(*ast.Ident)
			return ok && t.info.Uses[id] == rv
		}
		for _, s := range t.implicitSites(p, fd.Body) {
			if isRecv(s.recv) {
				if _, ok := out[fd]; !ok {
					out[fd] = s
				}
			}
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt:
				return false
			case *ast.CallExpr:
				if se, ok := unparen(x.Fun).(*ast.SelectorExpr); ok && isRecv(se.X) {
					if to := t.funcs[t.calleeFunc(x)]; to != nil {
						edges = append(edges, edge{fd, to})
					}
				}
			}
			return true
		})
	}
	for changed := true; changed; {
		changed = false
		for _, e := range edges {
			if s, ok := out[e.to]; ok {
				if _, had := out[e.from]; !had {
					out[e.from] = s
					changed = true
				}
			}
		}
	}
	return out
}

// unitLockers: the units (relock.go) that may lock p implicitly,
// closed over the call graph.
func (t *translator) unitLockers(p *mutexPlan) map[ast.Node]bool {
	g := t.relockGraph()
	locks := map[ast.Node]bool{}
	units := t.lockUnits()
	for _, u := range units {
		var body *ast.BlockStmt
		switch u := u.(type) {
		case *ast.FuncDecl:
			body = u.Body
		case *ast.FuncLit:
			body = u.Body
		}
		if body != nil && len(t.implicitSites(p, body)) > 0 {
			locks[u] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, u := range units {
			if locks[u] {
				continue
			}
			for _, v := range g.edges[u] {
				if locks[v] {
					locks[u] = true
					changed = true
					break
				}
			}
		}
	}
	return locks
}

// lockUnits: every function declaration with a body and every function
// literal, in source order.
func (t *translator) lockUnits() []ast.Node {
	var units []ast.Node
	for _, fn := range t.funcList {
		if fd := t.funcs[fn]; fd.Body != nil {
			units = append(units, fd)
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
	return units
}

// callUnits: the units a call may run (relock.go's callees); a call
// through a function value only reaches literals and functions used as
// values.
func (t *translator) callUnits(call *ast.CallExpr) []ast.Node {
	us := t.relockGraph().calleesFn(call)
	if t.calleeFunc(call) != nil {
		return us
	}
	var out []ast.Node
	for _, u := range us {
		switch u := u.(type) {
		case *ast.FuncLit:
			out = append(out, u)
		case *ast.FuncDecl:
			if fn, _ := t.info.Defs[u.Name].(*types.Func); fn != nil && t.valueFuncs[fn] {
				out = append(out, u)
			}
		}
	}
	return out
}
