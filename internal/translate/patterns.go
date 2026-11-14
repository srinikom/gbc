package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// isWaitGroup reports whether ty is sync.WaitGroup (or a pointer to it).
func isWaitGroup(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sync" && n.Obj().Name() == "WaitGroup"
}

// wgDone returns the WaitGroup expression of "defer wg.Done()".
func (t *translator) wgDone(s ast.Stmt) ast.Expr {
	d, ok := s.(*ast.DeferStmt)
	if !ok {
		return nil
	}
	se, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
	if !ok || se.Sel.Name != "Done" || len(d.Call.Args) != 0 || !isWaitGroup(t.typeOf(se.X)) {
		return nil
	}
	return se.X
}

// isWGGo recognizes "go func(...) { defer wg.Done(); ... }(args)" with a
// local WaitGroup: it becomes wg.Go(func() { ... }) (0010).
func (t *translator) isWGGo(call *ast.CallExpr) bool {
	lit, ok := unparen(call.Fun).(*ast.FuncLit)
	if !ok || len(lit.Body.List) == 0 {
		return false
	}
	if _, ok := t.parent[call].(*ast.GoStmt); !ok {
		return false
	}
	wg := t.wgDone(lit.Body.List[0])
	if wg == nil {
		return false
	}
	id, ok := unparen(wg).(*ast.Ident)
	if !ok {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	return v != nil && v.Parent() != t.pkg.Scope() && !isPointer(v.Type())
}

// genPatterns applies the pattern rewrites of 0016 to one file.
func (t *translator) genPatterns(f *ast.File) {
	wgs := map[*types.Var]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		g, ok := n.(*ast.GoStmt)
		if !ok || !t.isWGGo(g.Call) {
			return true
		}
		lit := unparen(g.Call.Fun).(*ast.FuncLit)
		wg := t.wgDone(lit.Body.List[0])
		wgs[t.varOf(wg)] = true
		var binds []string
		i := 0
		for _, fl := range lit.Type.Params.List {
			for _, nm := range fl.Names {
				if i < len(g.Call.Args) && nm.Name != "_" {
					binds = append(binds, fmt.Sprintf(" %s := %s;", nm.Name, t.srcOf(g.Call.Args[i])))
				}
				i++
			}
		}
		t.replaceRange(g.Pos(), lit.Body.Lbrace+1, t.srcOf(wg)+".Go(func() {"+strings.Join(binds, ""))
		t.replaceNode(lit.Body.List[0], "")
		t.replaceRange(lit.Body.Rbrace+1, g.Call.End(), ")")
		return true
	})
	// remove wg.Add(n) of rewritten WaitGroups; any other Add/Done
	// cannot be expressed with wg.Go
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		se, ok := unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || !isWaitGroup(t.typeOf(se.X)) || (se.Sel.Name != "Add" && se.Sel.Name != "Done") {
			return true
		}
		v := t.varOf(se.X)
		if se.Sel.Name == "Add" && wgs[v] {
			if es, ok := t.parent[call].(*ast.ExprStmt); ok {
				t.replaceNode(es, "")
				return true
			}
		}
		if se.Sel.Name == "Done" {
			if d, ok := t.parent[call].(*ast.DeferStmt); ok {
				if lit, ok := t.parent[t.parent[d]].(*ast.FuncLit); ok {
					if c, ok := t.parent[lit].(*ast.CallExpr); ok && t.isWGGo(c) {
						return true
					}
				}
			}
		}
		t.errorf(call.Pos(), "%s.%s: GBC WaitGroups only run goroutines with wg.Go(func() { ... }); write the goroutine as go func() { defer %s.Done(); ... }() right after the Add", t.srcOf(se.X), se.Sel.Name, t.srcOf(se.X))
		return true
	})
	// defer f.Close() of an *os.File: GBC files close when dropped
	ast.Inspect(f, func(n ast.Node) bool {
		d, ok := n.(*ast.DeferStmt)
		if !ok || len(d.Call.Args) != 0 {
			return true
		}
		se, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
		if !ok || se.Sel.Name != "Close" {
			return true
		}
		if p, ok := t.typeOf(se.X).(*types.Pointer); ok {
			if nt, ok := p.Elem().(*types.Named); ok && nt.Obj().Pkg() != nil && nt.Obj().Pkg().Path() == "os" && nt.Obj().Name() == "File" {
				if v := t.varOf(se.X); v != nil && v.Parent() != t.pkg.Scope() {
					t.replaceNode(d, "")
				}
			}
		}
		return true
	})
	t.genInterfaces(f)
	_ = token.NoPos
}

// genInterfaces marks interface methods mutating ("M(mut, ...)") when an
// implementation has a mut receiver, and gives their parameters the
// modes the implementations agree on.
func (t *translator) genInterfaces(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		it, ok := n.(*ast.InterfaceType)
		if !ok {
			return true
		}
		for _, m := range it.Methods.List {
			ft, ok := m.Type.(*ast.FuncType)
			if !ok || len(m.Names) != 1 {
				continue
			}
			fn, _ := t.info.Defs[m.Names[0]].(*types.Func)
			if fn == nil {
				continue
			}
			ms := t.ifaceParamModes(fn)
			var parts []string
			changed := false
			if t.ifaceMut[fn] {
				parts = append(parts, "mut")
				changed = true
			}
			k := 0
			for _, fl := range ft.Params.List {
				ty := t.typeOf(fl.Type)
				names := fl.Names
				if len(names) == 0 {
					names = []*ast.Ident{nil}
				}
				for _, nm := range names {
					md := mOwned
					if k < len(ms) {
						md = ms[k]
					}
					if md != mOwned {
						changed = true
					}
					txt := t.paramType(md, ty)
					if md == mOwned {
						txt = t.srcOf(fl.Type)
					}
					if nm != nil {
						txt = nm.Name + " " + txt
					} else if t.ifaceMut[fn] && md != mOwned {
						txt = "_ " + txt
					}
					parts = append(parts, txt)
					k++
				}
			}
			if changed {
				t.replaceRange(ft.Params.Opening, ft.Params.Closing+1, "("+strings.Join(parts, ", ")+")")
			}
		}
		return true
	})
}
