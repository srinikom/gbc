package translate

import (
	"go/ast"
	"go/types"
)

// sync.Map (docs/design/0072-translator-corpus-gaps-4.md decision 5 (B)):
// GBC's Map holds its values in arc handles, and Load, LoadOrStore,
// LoadAndDelete and Swap return a handle (arc[any]) where Go returns the
// value. A variable holding such a result is a borrow of the value in a
// hidden handle that lives to the end of the variable's scope:
//
//	v, ok := m.Load(k)          ->  _h, ok := m.Load(&k); v := &*_h
//	v, _ = m.LoadOrStore(k, x)  ->  _h, _ = m.LoadOrStore(k, x); v = &*_h
//
// so v is a ref[any], read like errors.Unwrap's results (genUse): type
// assertions and type switches borrow the dynamic value, a comparison
// with nil tests the value (a missing key's handle holds a nil any). A
// loaded value is shared with the map and every other loader: changing
// it needs a mutex or atomics inside it, as the checker requires of
// shared borrows. Every assignment to such a variable must be one of
// these calls, in a statement of its own.

// syncMapLoads are the methods whose first result is a value handle.
var syncMapLoads = map[string]bool{"Load": true, "LoadOrStore": true, "LoadAndDelete": true, "Swap": true}

// syncMapLoad reports whether call is m.Load(...) (or another method of
// syncMapLoads) on a sync.Map.
func (t *translator) syncMapLoad(call *ast.CallExpr) bool {
	fn := t.calleeFunc(call)
	if fn == nil || !syncMapLoads[fn.Name()] {
		return false
	}
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return false
	}
	rt := sig.Recv().Type()
	if p, ok := rt.(*types.Pointer); ok {
		rt = p.Elem()
	}
	return isSyncType(rt, "Map")
}

func (t *translator) genSyncMapLoads(f *ast.File) {
	type site struct {
		as  *ast.AssignStmt
		id  *ast.Ident
		def bool
	}
	sites := map[*types.Var][]site{}
	var order []*types.Var
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Rhs) != 1 || len(as.Lhs) != 2 {
			return true
		}
		call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
		if !ok || !t.syncMapLoad(call) {
			return true
		}
		id, ok := unparen(as.Lhs[0]).(*ast.Ident)
		if !ok || isBlank(id) {
			return true
		}
		v := t.lhsVar(id)
		if v == nil {
			return true
		}
		if _, seen := sites[v]; !seen {
			order = append(order, v)
		}
		sites[v] = append(sites[v], site{as: as, id: id, def: t.info.Defs[id] != nil})
		return true
	})
	for _, v := range order {
		ss := sites[v]
		ok := true
		for _, s := range ss {
			stmt := false
			switch p := t.parent[s.as].(type) {
			case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
				stmt = true
			case *ast.IfStmt:
				// if v, ok := m.Load(k); ok { ... }: v := &*_h opens the
				// body, so v must not be used in the else branch
				stmt = p.Init == ast.Stmt(s.as) && s.def && !t.usedIn(v, p.Else)
			}
			if !stmt {
				t.errorf(s.as.Pos(), "write %s as a statement of its own: %s holds a value loaded from a sync.Map, a borrow of a shared handle in GBC (docs/design/0072-translator-corpus-gaps-4.md decision 5)", t.srcOf(s.as), v.Name())
				ok = false
			}
		}
		if !ss[0].def {
			t.errorf(ss[0].id.Pos(), "declare %s with := where it is first assigned a value loaded from a sync.Map (a borrow of a shared handle in GBC)", v.Name())
			ok = false
		}
		// every other assignment of v must be such a load
		for _, id := range t.uses[v] {
			as, isAs := t.parent[id].(*ast.AssignStmt)
			if !isAs {
				continue
			}
			isLhs, loaded := false, false
			for _, l := range as.Lhs {
				if unparen(l) == ast.Expr(id) {
					isLhs = true
				}
			}
			for _, s := range ss {
				if s.as == as {
					loaded = true
				}
			}
			if isLhs && !loaded {
				t.errorf(id.Pos(), "%s holds a value loaded from a sync.Map (a borrow of a shared handle in GBC) and is also assigned another value", v.Name())
				ok = false
			}
		}
		if !ok {
			continue
		}
		h := t.freshName(ss[0].as, "h")
		for _, s := range ss {
			t.replaceNode(s.id, h)
			if ifs, ok := t.parent[s.as].(*ast.IfStmt); ok {
				t.insertAt(ifs.Body.Lbrace+1, " "+v.Name()+" := &*"+h+";")
				continue
			}
			if s.def {
				t.insertAt(s.as.End(), "; "+v.Name()+" := &*"+h)
				continue
			}
			t.insertAt(s.as.End(), "; "+v.Name()+" = &*"+h)
		}
		t.borrowed[v] = mRef
	}
}

// usedIn reports whether v is used inside n.
func (t *translator) usedIn(v *types.Var, n ast.Node) bool {
	if n == nil {
		return false
	}
	for _, id := range t.uses[v] {
		if n.Pos() <= id.Pos() && id.Pos() < n.End() {
			return true
		}
	}
	return false
}
