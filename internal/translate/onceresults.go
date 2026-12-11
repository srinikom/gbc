package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Interface results that borrow a once group (docs/design/0072 decision
// 1e, M94 T23): errgroup's
//
//	func (g *Group) Wait() error { g.wg.Wait(); return g.err }
//
// reads g.err where no Do dominates (a Peek read, decision 1c) and
// returns it. GBC cannot copy an error out of the shared group, so the
// method returns a borrow of the receiver: its interface result becomes
// ref[error] and the return &g.errOnce.Peek().err (or Get() after a
// dominating Do). The referent cannot change while the borrow lives:
// before Do it is the static zero value, after Do the group, which only
// a mut borrow of the owner can write (1d), excluded while the result
// borrows it. Callers keep the result in a variable declared with :=
// and assigned only such results (a borrowed variable: a nil comparison
// tests *v), compare the call with nil, or pass it on; the checker
// rejects a mutable use of the group while the result is held.

// planOnceIfaceResults finds methods with a pointer receiver every
// return of whose interface result i is a field of a once group of
// that receiver, read as Get or Peek (not through GetMut).
func (t *translator) planOnceIfaceResults() {
	t.onceIfaceRes = map[*types.Func]map[int]bool{}
	t.onceIfaceRet = map[*ast.SelectorExpr]bool{}
	if len(t.onceGroup) == 0 {
		return
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil || fd.Recv == nil || fd.Type.Results == nil || t.onceHelperFunc(fn) {
			continue
		}
		rv := t.recvVar(fd)
		if rv == nil {
			continue
		}
		if _, ok := rv.Type().(*types.Pointer); !ok {
			continue
		}
		single := true
		for _, fl := range fd.Type.Results.List {
			if len(fl.Names) > 1 {
				single = false
			}
		}
		if !single {
			continue
		}
		sig := fn.Type().(*types.Signature)
		nres := sig.Results().Len()
		for i := 0; i < nres; i++ {
			if !isIfaceType(sig.Results().At(i).Type()) {
				continue
			}
			var rets []*ast.SelectorExpr
			ok := true
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					if len(n.Results) != nres {
						ok = false
						return false
					}
					se, _ := unparen(n.Results[i]).(*ast.SelectorExpr)
					if se == nil || !t.onceGroupField(se) || !t.isVarExpr(se.X, rv) || t.onceMutAccess(se) {
						ok = false
						return false
					}
					rets = append(rets, se)
				}
				return true
			})
			if !ok || len(rets) == 0 {
				continue
			}
			if t.onceIfaceRes[fn] == nil {
				t.onceIfaceRes[fn] = map[int]bool{}
			}
			t.onceIfaceRes[fn][i] = true
			for _, se := range rets {
				t.onceIfaceRet[se] = true
			}
		}
	}
}

// onceGroupField reports whether se selects a field of a once group.
func (t *translator) onceGroupField(se *ast.SelectorExpr) bool {
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.FieldVal {
		return false
	}
	fv, _ := sel.Obj().(*types.Var)
	return t.onceGroup[fv] != nil
}

// onceIfaceCall returns the result indexes of call that borrow a once
// group (planOnceIfaceResults), or nil.
func (t *translator) onceIfaceCall(e ast.Expr) map[int]bool {
	call, ok := unparen(e).(*ast.CallExpr)
	if !ok || len(t.onceIfaceRes) == 0 {
		return nil
	}
	fn := t.calleeFunc(call)
	if fn == nil {
		return nil
	}
	return t.onceIfaceRes[fn]
}

// genOnceIfaceResults rewrites the planned methods' result types in file
// f, and the variables and nil comparisons of their callers.
func (t *translator) genOnceIfaceResults(f *ast.File) {
	if len(t.onceIfaceRes) == 0 {
		return
	}
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		fn, _ := t.info.Defs[fd.Name].(*types.Func)
		res := t.onceIfaceRes[fn]
		if res == nil {
			continue
		}
		for i, fl := range fd.Type.Results.List {
			if res[i] {
				t.replaceNode(fl.Type, "ref["+t.gbcType(t.typeOf(fl.Type))+"]")
			}
		}
	}
	// variables holding such results are borrows
	vars := map[*types.Var]string{}
	var order []*types.Var
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for k, l := range as.Lhs {
			var res map[int]bool
			idx := k
			if len(as.Rhs) == len(as.Lhs) {
				res, idx = t.onceIfaceCall(as.Rhs[k]), 0
			} else if len(as.Rhs) == 1 {
				res = t.onceIfaceCall(as.Rhs[0])
			}
			if !res[idx] {
				continue
			}
			v := t.lhsVar(l)
			if v == nil {
				continue
			}
			if _, seen := vars[v]; !seen {
				order = append(order, v)
				vars[v] = t.srcOf(unparen(as.Rhs[min(k, len(as.Rhs)-1)]).(*ast.CallExpr).Fun)
			}
		}
		return true
	})
	for _, v := range order {
		if !t.onceIfaceDefined(v) {
			t.errorf(v.Pos(), "%s holds a result of %s, a borrow of a field set once by Do in GBC (0072 decision 1e): declare it with := and assign it only such results", v.Name(), vars[v])
			continue
		}
		t.borrowed[v] = mRef
	}
	// every assignment to such a variable must be such a result
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for k, l := range as.Lhs {
			v := t.lhsVar(l)
			if v == nil {
				continue
			}
			if _, held := vars[v]; !held {
				continue
			}
			var res map[int]bool
			idx := k
			if len(as.Rhs) == len(as.Lhs) {
				res, idx = t.onceIfaceCall(as.Rhs[k]), 0
			} else if len(as.Rhs) == 1 {
				res = t.onceIfaceCall(as.Rhs[0])
			}
			if !res[idx] {
				t.errorf(l.Pos(), "%s holds a result of %s, a borrow of a field set once by Do in GBC (0072 decision 1e), and is also assigned another value", v.Name(), vars[v])
			}
		}
		return true
	})
	// call() == nil: compare what the borrow designates
	ast.Inspect(f, func(n ast.Node) bool {
		be, ok := n.(*ast.BinaryExpr)
		if !ok || (be.Op != token.EQL && be.Op != token.NEQ) || !(isNilExpr(t, be.X) || isNilExpr(t, be.Y)) {
			return true
		}
		for _, side := range []ast.Expr{be.X, be.Y} {
			if res := t.onceIfaceCall(side); res[0] {
				t.wrapNode(side, "(*", ")", lvDeref)
			}
		}
		return true
	})
}

// onceIfaceDefined reports whether v is a local variable declared by :=
// (not a parameter, a result or a var declaration, whose GBC type would
// be the owned interface).
func (t *translator) onceIfaceDefined(v *types.Var) bool {
	for id, obj := range t.info.Defs {
		if obj != types.Object(v) {
			continue
		}
		as, ok := t.parent[id].(*ast.AssignStmt)
		return ok && as.Tok == token.DEFINE
	}
	return false
}

// onceHelperFunc reports whether fn is a helper of a once group
// (oncehelpers.go): its reads go through the group parameter.
func (t *translator) onceHelperFunc(fn *types.Func) bool {
	for _, p := range t.onces {
		if p.helpers[fn] != nil {
			return true
		}
	}
	return false
}
