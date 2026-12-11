package translate

import (
	"go/ast"
	"go/types"
)

// //gbc:locked mu on a method (docs/design/0047-deferred-references-and-
// held-guards.md decision 5): Go's "Locked" helper, which runs with its
// caller holding the receiver's mutex. Its body is a lock region of mu
// without Lock or Unlock (muRegion.helper), so the fields mu guards are
// reached through a guard; the guard is the caller's, passed as a hidden
// first parameter (_g mut[SMuGuarded], or ref[...] when the helper only
// reads them): s.helperLocked() in a region of s.mu becomes
// s.helperLocked(mut(*_g)). It may only be called that way: directly,
// on the receiver of an enclosing region of the same mutex (or of
// another helper), never as a method value or in a go or defer
// statement, and it never locks mu itself.

type lockedHelper struct {
	fd     *ast.FuncDecl
	fn     *types.Func
	plan   *mutexPlan
	region *muRegion
	recv   *types.Var // nil: a package function (lockedpkg.go)
	// package functions: inferred (not //gbc:locked), and the first
	// guarded variable the helper reaches (a write first)
	inferred bool
	touch    *types.Var
	writes   bool
}

// planLocked records the helpers and adds their regions (planMutexes,
// before planGuarded).
func (t *translator) planLocked() {
	t.lockedFuncs = map[*types.Func]*lockedHelper{}
	t.lockedOrder = nil
	for i, d := range t.directives {
		if d.Name != "locked" {
			continue
		}
		fd, ok := d.Node.(*ast.FuncDecl)
		if !ok || fd.Body == nil || len(d.Args) != 1 || fd.Recv == nil {
			continue // package functions: lockedpkg.go
		}
		t.dirUsed[i] = true
		rv := t.recvVar(fd)
		if rv == nil {
			t.dirErrorf(d, "the method needs a named receiver")
			continue
		}
		var mu *types.Var
		ty := rv.Type()
		if p, ok := ty.(*types.Pointer); ok {
			ty = p.Elem()
		}
		if st, ok := ty.Underlying().(*types.Struct); ok {
			for j := 0; j < st.NumFields(); j++ {
				if f := st.Field(j); f.Name() == d.Args[0] && isSyncType(f.Type(), "Mutex", "RWMutex") {
					mu = f
				}
			}
		}
		if mu == nil {
			t.dirErrorf(d, "%s has no sync.Mutex or sync.RWMutex field %s", types.TypeString(ty, func(*types.Package) string { return "" }), d.Args[0])
			continue
		}
		p := t.mutexes[mu]
		if p == nil {
			t.dirErrorf(d, "%s is never locked, so no caller can hold it", d.Args[0])
			continue
		}
		fn, _ := t.info.Defs[fd.Name].(*types.Func)
		r := &muRegion{plan: p, recv: rv.Name(), helper: fd, from: fd.Body.Pos(), to: fd.Body.End()}
		p.regions = append(p.regions, r)
		h := &lockedHelper{fd: fd, fn: fn, plan: p, region: r, recv: rv}
		t.lockedFuncs[fn] = h
		t.lockedOrder = append(t.lockedOrder, h)
	}
}

// lockedMut: the helpers that write the data their mutex guards
// (directly through the receiver, or by calling such a helper on it).
func (t *translator) lockedMut() map[*lockedHelper]bool {
	out := map[*lockedHelper]bool{}
	type edge struct{ from, to *lockedHelper }
	var edges []edge
	for _, h := range t.lockedOrder {
		if h.recv == nil {
			w, calls := t.lockedFuncMut(h)
			if w {
				out[h] = true
			}
			for _, to := range calls {
				edges = append(edges, edge{h, to})
			}
			continue
		}
		ast.Inspect(h.fd.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				fv, _ := t.info.Uses[x.Sel].(*types.Var)
				if fv != nil && t.guardedBy[fv] == h.plan && t.isVarExpr(x.X, h.recv) &&
					t.placeEffect(x, x.Sel)&(effMut|effLocal|effReassign|effEscape) != 0 {
					out[h] = true
				}
			case *ast.CallExpr:
				if se, ok := unparen(x.Fun).(*ast.SelectorExpr); ok && t.isVarExpr(se.X, h.recv) {
					if to := t.lockedFuncs[t.calleeFunc(x)]; to != nil {
						edges = append(edges, edge{h, to})
					}
				}
			}
			return true
		})
	}
	for changed := true; changed; {
		changed = false
		for _, e := range edges {
			if out[e.to] && !out[e.from] {
				out[e.from] = true
				changed = true
			}
		}
	}
	return out
}

func (t *translator) isVarExpr(e ast.Expr, v *types.Var) bool {
	id, ok := unparen(e).(*ast.Ident)
	return ok && v != nil && t.info.Uses[id] == v
}

// genLocked writes the helpers' guard parameters and their callers'
// guard arguments, and reports misuse.
func (t *translator) genLocked(f *ast.File) {
	if len(t.lockedOrder) == 0 {
		return
	}
	fi := t.fileIndex(f.Pos())
	muts := t.lockedMut()
	for _, h := range t.lockedOrder {
		if t.fileIndex(h.fd.Pos()) != fi || len(h.plan.guarded) == 0 || h.plan.tname == "" && h.recv != nil {
			continue
		}
		w := "ref["
		if muts[h] {
			w = "mut["
		}
		sep := ""
		if h.fd.Type.Params.NumFields() > 0 {
			sep = ", "
		}
		tname := h.plan.tname
		if tname == "" {
			tname = t.gbcType(h.plan.guarded[0].Type()) // a package-level mutex guarding one variable
		}
		t.insertAt(h.fd.Type.Params.Opening+1, h.region.guard+" "+w+tname+"]"+sep)
		if h.recv == nil {
			for _, r := range h.plan.regions {
				if r.helper == nil && h.fd.Body.Pos() <= r.from && r.from < h.fd.Body.End() {
					t.errorf(r.lock.Pos(), "%s runs with %s locked (its callers hold it): locking it again deadlocks", h.fd.Name.Name, h.plan.mu.Name())
				}
			}
			continue
		}
		// a helper that locks its own mutex again
		for _, r := range h.plan.regions {
			if r.helper == nil && r.recv == h.recv.Name() && h.fd.Body.Pos() <= r.from && r.from < h.fd.Body.End() {
				t.errorf(r.lock.Pos(), "%s runs with %s.%s locked (//gbc:locked %s): locking it again deadlocks", h.fd.Name.Name, h.recv.Name(), h.plan.mu.Name(), h.plan.mu.Name())
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			fn, _ := t.info.Uses[id].(*types.Func)
			if h := t.lockedFuncs[fn]; h != nil && h.recv == nil && len(h.plan.guarded) > 0 {
				t.genLockedFuncCall(id, h, muts)
			}
			return true
		}
		se, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		fn, _ := t.info.Uses[se.Sel].(*types.Func)
		h := t.lockedFuncs[fn]
		if h == nil {
			return true
		}
		call, ok := t.parent[se].(*ast.CallExpr)
		if !ok || unparen(call.Fun) != ast.Expr(se) {
			t.errorf(se.Pos(), "%s is //gbc:locked %s: call it directly with %s.%s locked (not as a method value)", t.srcOf(se), h.plan.mu.Name(), t.srcOf(se.X), h.plan.mu.Name())
			return true
		}
		switch p := t.parent[call].(type) {
		case *ast.GoStmt, *ast.DeferStmt:
			t.errorf(p.Pos(), "%s is //gbc:locked %s: a go or defer statement runs it when %s.%s may not be locked; call it directly", t.srcOf(se), h.plan.mu.Name(), t.srcOf(se.X), h.plan.mu.Name())
			return true
		}
		r := t.inRegion(h.plan, call.Pos())
		if r == nil || r.recv != t.srcOf(se.X) {
			t.errorf(call.Pos(), "%s is //gbc:locked %s: %s.%s is not locked here (call it between %s.%s.Lock() and Unlock(), or from another //gbc:locked %s method of %s)", t.srcOf(se), h.plan.mu.Name(), t.srcOf(se.X), h.plan.mu.Name(), t.srcOf(se.X), h.plan.mu.Name(), h.plan.mu.Name(), t.srcOf(se.X))
			return true
		}
		if v := t.rootVar(se.X); v == nil || t.effects(v)&effReassign != 0 {
			t.errorf(call.Pos(), "%s is //gbc:locked %s: its receiver must be a variable this function never reassigns", t.srcOf(se), h.plan.mu.Name())
			return true
		}
		mut := muts[h]
		if mut && r.read {
			t.errorf(call.Pos(), "%s writes data %s.%s guards, but %s.%s is only read-locked here (RLock)", t.srcOf(se), t.srcOf(se.X), h.plan.mu.Name(), t.srcOf(se.X), h.plan.mu.Name())
			return true
		}
		arg := "&*" + r.guard
		if mut {
			arg = "mut(*" + r.guard + ")"
		}
		if len(call.Args) > 0 {
			arg += ", "
		}
		t.insertAt(call.Lparen+1, arg)
		return true
	})
}
