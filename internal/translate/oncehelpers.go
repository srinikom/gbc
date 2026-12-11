package translate

import (
	"go/ast"
	"go/types"
)

// Helpers of a Do function (M94 T24, x/mod/sumdb's mergeLatest,
// mergeLatestMem and checkTrees): a method with a pointer receiver of
// the struct holding the Once, called (transitively) from a function
// passed to Do, that uses the group's fields on its receiver or calls
// another such helper on it. Go reads what Do's function wrote so far
// there; GBC passes the group as a ref[G] parameter: the Do function's
// own group inside Do (its mut[G], lent shared), the caller's when one
// helper calls another, and x.o.Get() where a Do on the same variable
// dominates the call (after Do, the finished group). A call anywhere
// else is rejected, and so is a write of a group field in a helper (it
// only has the shared group). Nothing changes what the program reads,
// so -explain lists nothing for them.

// planOnceHelpers finds p's helpers.
func (t *translator) planOnceHelpers(p *oncePlan) {
	p.helpers = map[*types.Func]*onceMethod{}
	callsDo := t.onceCallsDo(p) // deadlocks from Do: checkOnceFuncs
	var cands []*types.Func
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd == nil || fd.Body == nil || !p.fromDo[fd] || p.methods[fn] != nil || callsDo[fn] || !t.recvOf(fn, p.strct) {
			continue
		}
		rv := t.recvVar(fd)
		if rv == nil {
			continue
		}
		if _, ok := rv.Type().(*types.Pointer); !ok {
			continue
		}
		cands = append(cands, fn)
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range cands {
			if p.helpers[fn] != nil {
				continue
			}
			fd := t.funcs[fn]
			rv := t.recvVar(fd)
			uses := false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if uses {
					return false
				}
				switch x := n.(type) {
				case *ast.SelectorExpr:
					if fv, _ := t.info.Uses[x.Sel].(*types.Var); p.gset[fv] && t.isVarExpr(x.X, rv) {
						uses = true
					}
				case *ast.CallExpr:
					if se, ok := unparen(x.Fun).(*ast.SelectorExpr); ok && t.isVarExpr(se.X, rv) && p.helpers[t.calleeFunc(x)] != nil {
						uses = true
					}
				}
				return true
			})
			if uses {
				p.helpers[fn] = &onceMethod{fd: fd, recv: rv}
				changed = true
			}
		}
	}
	for _, fn := range cands {
		if h := p.helpers[fn]; h != nil {
			h.guard = t.freshName(h.fd, "g")
			p.helperList = append(p.helperList, h)
		}
	}
}

// genOnceHelperCalls passes the group to the calls of p's helpers in
// file f.
func (t *translator) genOnceHelperCalls(p *oncePlan, f *ast.File) {
	if len(p.helperList) == 0 {
		return
	}
	ast.Inspect(f, func(n ast.Node) bool {
		se, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		fn, _ := t.info.Uses[se.Sel].(*types.Func)
		h := p.helpers[fn]
		if h == nil {
			return true
		}
		reads := t.groupNames(p, h.fd.Body, h.recv)
		call, ok := t.parent[se].(*ast.CallExpr)
		if !ok || call.Fun != ast.Expr(se) {
			t.errorf(se.Pos(), "%s uses %s, which %s.%s.Do sets, and is called from the function passed to Do: call it directly (GBC passes it those values)", t.srcOf(se), reads, t.srcOf(se.X), p.o.Name())
			return true
		}
		id, _ := unparen(se.X).(*ast.Ident)
		var v *types.Var
		if id != nil {
			v, _ = t.info.Uses[id].(*types.Var)
		}
		arg := ""
		switch {
		case v == nil:
		case t.onceRegionAt(p, call.Pos(), v) != nil:
			arg = t.onceRegionAt(p, call.Pos(), v).guard
		case t.onceDominated(p, call, v):
			arg = id.Name + "." + p.o.Name() + ".Get()"
		}
		if arg == "" {
			x := t.srcOf(se.X)
			t.errorf(call.Pos(), "%s uses %s, which %s.%s.Do sets, and is called from the function passed to Do: call it only there or after %s.%s.Do(...) (or a method that starts with it) on the same variable", t.srcOf(se), reads, x, p.o.Name(), x, p.o.Name())
			return true
		}
		if len(call.Args) > 0 {
			arg += ", "
		}
		t.insertAt(call.Lparen+1, arg)
		return true
	})
}
