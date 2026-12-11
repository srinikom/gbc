package translate

import (
	"go/ast"
	"go/types"
)

// Lock-holding package functions (docs/design/0074-globals-written-
// after-start.md decision 2): Go's helper that runs with its caller
// holding a package-level mutex (google/uuid's setNodeInterface,
// getTime, getV7Time). //gbc:locked mu on an unexported package
// function, or inferred for an unexported function every use of which
// is a direct call inside a lock region of mu or inside the body of
// another such helper (a greatest fixed point: recursion is allowed).
// Its body is a lock region without Lock or Unlock (muRegion.helper),
// so the variables it writes join mu's guarded set (planGuarded), and
// it takes its caller's guard as a hidden first parameter, as 0047
// decision 5's methods do (locked.go). An inferred helper that touches
// none of mu's data is an ordinary function again (prunePkgHelpers).
// A function called both inside and outside regions of mu is inferred
// too, so that its outside calls are reported (genLocked) rather than
// its inside ones; it is rejected either way.

// pkgCand: a package function considered for inference.
type pkgCand struct {
	fd    *ast.FuncDecl
	fn    *types.Func
	calls []*ast.CallExpr
	plan  *mutexPlan
	dead  bool
	near  bool // also called outside every region of plan (its outside calls are reported)
}

// planPkgHelpers adds the package-function helpers of package-level
// mutexes (planMutexes: after planLocked, before planGuarded).
func (t *translator) planPkgHelpers() {
	t.nearLocked = nil
	for i, d := range t.directives {
		if d.Name != "locked" {
			continue
		}
		fd, ok := d.Node.(*ast.FuncDecl)
		if !ok || fd.Body == nil || fd.Recv != nil || len(d.Args) != 1 {
			continue
		}
		t.dirUsed[i] = true
		fn, _ := t.info.Defs[fd.Name].(*types.Func)
		if fn == nil || fd.Name.IsExported() {
			continue // the directive's validation reports exported functions
		}
		if fd.Type.TypeParams != nil && fd.Type.TypeParams.NumFields() > 0 {
			t.dirErrorf(d, "a generic function cannot be a locked helper")
			continue
		}
		var mu *types.Var
		if v, ok := fn.Pkg().Scope().Lookup(d.Args[0]).(*types.Var); ok && isSyncType(v.Type(), "Mutex", "RWMutex") {
			mu = v
		}
		if mu == nil {
			t.dirErrorf(d, "%s is not a sync.Mutex or sync.RWMutex package-level variable of this package", d.Args[0])
			continue
		}
		p := t.mutexes[mu]
		if p == nil {
			t.dirErrorf(d, "%s is never locked, so no caller can hold it", d.Args[0])
			continue
		}
		t.addLockedFunc(fd, fn, p)
	}
	var plans []*mutexPlan
	for _, p := range t.mutexList() {
		if p.kind == muGlobal && len(p.regions) > 0 {
			plans = append(plans, p)
		}
	}
	if len(plans) == 0 {
		return
	}
	// candidates: unexported package functions used only by direct
	// calls (not in go or defer statements)
	byFn := map[*types.Func]*pkgCand{}
	var cands []*pkgCand
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil || fd.Recv != nil || fd.Name.IsExported() || fd.Name.Name == "init" || fd.Name.Name == "main" || t.lockedFuncs[fn] != nil {
			continue
		}
		if fd.Type.TypeParams != nil && fd.Type.TypeParams.NumFields() > 0 {
			continue
		}
		c := &pkgCand{fd: fd, fn: fn}
		byFn[fn] = c
		cands = append(cands, c)
	}
	if len(cands) == 0 {
		return
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			fn, _ := t.info.Uses[id].(*types.Func)
			c := byFn[fn]
			if c == nil || c.dead {
				return true
			}
			call, ok := t.parent[id].(*ast.CallExpr)
			if !ok || unparen(call.Fun) != ast.Expr(id) {
				c.dead = true // used as a value
				return true
			}
			switch t.parent[call].(type) {
			case *ast.GoStmt, *ast.DeferStmt:
				c.dead = true
				return true
			}
			c.calls = append(c.calls, call)
			return true
		})
	}
	// where a call runs: inside a region of a plan, in the body of a
	// candidate (whose plan decides), or outside
	type site struct {
		plan *mutexPlan
		in   *pkgCand
	}
	where := func(call *ast.CallExpr) site {
		e := t.funcAround(call)
		if e == nil {
			return site{}
		}
		var found *mutexPlan
		for _, p := range plans {
			if r := t.inRegion(p, call.Pos()); r != nil && r.from >= e.Pos() {
				if found != nil && found != p {
					return site{plan: nil, in: nil} // nested regions of two mutexes: not inferred
				}
				found = p
			}
		}
		if found != nil {
			return site{plan: found}
		}
		if fd, ok := e.(*ast.FuncDecl); ok {
			fn, _ := t.info.Defs[fd.Name].(*types.Func)
			if c := byFn[fn]; c != nil {
				return site{in: c}
			}
		}
		return site{}
	}
	sites := map[*ast.CallExpr]site{}
	for _, c := range cands {
		for _, call := range c.calls {
			sites[call] = where(call)
		}
		if len(c.calls) == 0 {
			c.dead = true
		}
	}
	// each round only adds near or dead marks, or settles a plan; the
	// bound is a guard against a cycle of plan changes
	for changed, round := true, 0; changed; round++ {
		changed = false
		if round > 4*len(cands)+4 {
			for _, c := range cands {
				c.dead = true // not inferred
			}
			break
		}
		for _, c := range cands {
			if c.dead {
				continue
			}
			var plan *mutexPlan
			conflict, outside := false, false
			for _, call := range c.calls {
				s := sites[call]
				p := s.plan
				if s.in != nil {
					switch {
					case s.in.dead || s.in.near:
						outside = true
						continue
					case s.in.plan == nil:
						continue // not decided yet
					}
					p = s.in.plan
				}
				if p == nil {
					outside = true
					continue
				}
				if plan != nil && plan != p {
					conflict = true
				}
				plan = p
			}
			switch {
			case conflict:
				c.dead, changed = true, true
			case plan != c.plan || outside != c.near:
				c.plan, c.near, changed = plan, outside, true
			}
		}
	}
	for _, c := range cands {
		switch {
		case c.dead || c.plan == nil:
		case c.near:
			t.nearLocked = append(t.nearLocked, c) // prunePkgHelpers
		default:
			h := t.addLockedFunc(c.fd, c.fn, c.plan)
			h.inferred = true
		}
	}
}

// addLockedFunc records package function fd as a helper of plan p.
func (t *translator) addLockedFunc(fd *ast.FuncDecl, fn *types.Func, p *mutexPlan) *lockedHelper {
	r := &muRegion{plan: p, helper: fd, from: fd.Body.Pos(), to: fd.Body.End()}
	p.regions = append(p.regions, r)
	h := &lockedHelper{fd: fd, fn: fn, plan: p, region: r}
	t.lockedFuncs[fn] = h
	t.lockedOrder = append(t.lockedOrder, h)
	return h
}

// funcAround: the innermost function declaration or literal around n.
func (t *translator) funcAround(n ast.Node) ast.Node {
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		switch p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return p
		}
	}
	return nil
}

// prunePkgHelpers (planGuarded, once p's guarded set is known): an
// inferred package-function helper of p that touches none of p's data,
// directly or through another helper, is an ordinary function; a
// function called both inside and outside p's regions that does touch
// it becomes a helper, whose outside calls genLocked reports.
func (t *translator) prunePkgHelpers(p *mutexPlan) {
	if p.kind != muGlobal {
		return
	}
	var hs []*lockedHelper
	for _, h := range t.lockedOrder {
		if h.plan == p && h.fd.Recv == nil {
			hs = append(hs, h)
		}
	}
	var near []*pkgCand
	for _, c := range t.nearLocked {
		if c.plan == p {
			near = append(near, c)
		}
	}
	if len(hs) == 0 && len(near) == 0 {
		return
	}
	type node struct {
		fd      *ast.FuncDecl
		touch   *types.Var
		writes  bool
		callees []*types.Func
	}
	nodes := map[*types.Func]*node{}
	var order []*types.Func
	add := func(fd *ast.FuncDecl, fn *types.Func) {
		nd := &node{fd: fd}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.Ident:
				v, _ := t.info.Uses[x].(*types.Var)
				if v != nil && p.gset[v] {
					w := t.useEffect(x)&(effMut|effLocal|effReassign|effEscape) != 0
					if nd.touch == nil || w && !nd.writes {
						nd.touch, nd.writes = v, w
					}
				}
			case *ast.CallExpr:
				if fn := t.calleeFunc(x); fn != nil {
					nd.callees = append(nd.callees, fn)
				}
			}
			return true
		})
		nodes[fn] = nd
		order = append(order, fn)
	}
	for _, h := range hs {
		add(h.fd, h.fn)
	}
	for _, c := range near {
		add(c.fd, c.fn)
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range order {
			nd := nodes[fn]
			for _, g := range nd.callees {
				to := nodes[g]
				if to == nil || to.touch == nil {
					continue
				}
				if nd.touch == nil || to.writes && !nd.writes {
					nd.touch, nd.writes = to.touch, to.writes
					changed = true
				}
			}
		}
	}
	for _, h := range hs {
		nd := nodes[h.fn]
		h.touch, h.writes = nd.touch, nd.writes
		if nd.touch != nil || !h.inferred {
			continue
		}
		// an ordinary function after all
		delete(t.lockedFuncs, h.fn)
		for i, x := range t.lockedOrder {
			if x == h {
				t.lockedOrder = append(t.lockedOrder[:i:i], t.lockedOrder[i+1:]...)
				break
			}
		}
		for i, r := range p.regions {
			if r == h.region {
				p.regions = append(p.regions[:i:i], p.regions[i+1:]...)
				break
			}
		}
	}
	// called both inside and outside p's regions: a helper when it
	// touches p's data, so that its outside calls are the errors; its
	// writes do not count for the guarded set (a variable only it writes
	// keeps its own rules)
	for _, c := range near {
		if nd := nodes[c.fn]; nd.touch != nil {
			h := t.addLockedFunc(c.fd, c.fn, p)
			h.inferred, h.touch, h.writes = true, nd.touch, nd.writes
		}
	}
}

// genLockedFuncCall rewrites a call of package-function helper h in
// file f (genLocked), or reports it.
func (t *translator) genLockedFuncCall(id *ast.Ident, h *lockedHelper, muts map[*lockedHelper]bool) {
	mu := h.plan.mu.Name()
	call, ok := t.parent[id].(*ast.CallExpr)
	if !ok || unparen(call.Fun) != ast.Expr(id) {
		t.errorf(id.Pos(), "%s runs with %s locked (//gbc:locked %s): call it directly with %s locked (not as a function value)", id.Name, mu, mu, mu)
		return
	}
	switch p := t.parent[call].(type) {
	case *ast.GoStmt, *ast.DeferStmt:
		t.errorf(p.Pos(), "%s runs with %s locked (//gbc:locked %s): a go or defer statement runs it when %s may not be locked; call it directly", id.Name, mu, mu, mu)
		return
	}
	r := t.inRegion(h.plan, call.Pos())
	if e := t.funcAround(call); r == nil || e == nil || r.from < e.Pos() {
		what := "uses " + mu + "'s data"
		if h.touch != nil {
			what = "reads " + h.touch.Name()
			if h.writes {
				what = "writes " + h.touch.Name()
			}
			what += ", which " + mu + " guards,"
		}
		t.errorf(call.Pos(), "%s %s and is called here without %s held: lock %s around the call", id.Name, what, mu, mu)
		return
	}
	mut := muts[h]
	if mut && r.read {
		t.errorf(call.Pos(), "%s writes data %s guards, but %s is only read-locked here (RLock)", id.Name, mu, mu)
		return
	}
	arg := "&*" + r.guard
	if mut {
		arg = "mut(*" + r.guard + ")"
	}
	if len(call.Args) > 0 {
		arg += ", "
	}
	t.insertAt(call.Lparen+1, arg)
}

// lockedFuncMut: whether package-function helper h writes its mutex's
// data in its own body (lockedMut closes it over calls).
func (t *translator) lockedFuncMut(h *lockedHelper) (bool, []*lockedHelper) {
	w := false
	var calls []*lockedHelper
	ast.Inspect(h.fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.Ident:
			v, _ := t.info.Uses[x].(*types.Var)
			if v != nil && t.guardedBy[v] == h.plan && t.useEffect(x)&(effMut|effLocal|effReassign|effEscape) != 0 {
				w = true
			}
		case *ast.CallExpr:
			if to := t.lockedFuncs[t.calleeFunc(x)]; to != nil && to.fd.Recv == nil && to.plan == h.plan {
				calls = append(calls, to)
			}
		}
		return true
	})
	return w, calls
}
