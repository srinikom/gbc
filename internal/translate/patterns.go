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
	return v != nil && !t.global(v) && !isPointer(v.Type())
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
				if v := t.varOf(se.X); v != nil && !t.global(v) {
					t.replaceNode(d, "")
				}
			}
		}
		return true
	})
	// defer w.Flush() of a *bufio.Writer: the flush moves to every exit
	// (a deferred call would hold w borrowed until the function returns)
	ast.Inspect(f, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch fn := n.(type) {
		case *ast.FuncDecl:
			body = fn.Body
		case *ast.FuncLit:
			body = fn.Body
		}
		if body == nil {
			return true
		}
		for _, st := range body.List {
			d, ok := st.(*ast.DeferStmt)
			if !ok || len(d.Call.Args) != 0 {
				continue
			}
			se, ok := unparen(d.Call.Fun).(*ast.SelectorExpr)
			if !ok || se.Sel.Name != "Flush" || !isStdType(t.typeOf(se.X), "bufio", "Writer") || t.varOf(se.X) == nil {
				continue
			}
			call := t.srcOf(d.Call)
			t.replaceNode(d, "")
			ast.Inspect(body, func(m ast.Node) bool {
				switch r := m.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					if r.Pos() > d.Pos() {
						t.insertAt(r.Pos(), call+"; ")
					}
				}
				return true
			})
			if len(body.List) == 0 {
				continue
			}
			if _, ok := body.List[len(body.List)-1].(*ast.ReturnStmt); !ok {
				t.insertAt(body.Rbrace, "\t"+call+"\n")
			}
		}
		return true
	})
	// defer g(p) with p a local pointer never written afterwards: a
	// deferred call keeps p borrowed until the function returns (0001
	// §5), so the call moves into a deferred literal, which borrows p
	// only at exit and sees the same value Go evaluated (M40 T7)
	ast.Inspect(f, func(n ast.Node) bool {
		if d, ok := n.(*ast.DeferStmt); ok && t.deferAtExit(d) {
			t.wrapNode(d.Call, "func() { ", " }()", lvClone+2)
		}
		return true
	})
	t.genInterfaces(f)
	_ = token.NoPos
}

// deferAtExit reports whether "defer g(args)" can run as "defer func()
// { g(args) }()" with Go's meaning: g a package-level function, every
// argument a constant or a variable of the enclosing function that the
// function never assigns, increments or takes the address of (so its
// value at exit is the value at the defer), at least one of them a
// pointer, and the defer not in a loop.
func (t *translator) deferAtExit(d *ast.DeferStmt) bool {
	if len(d.Call.Args) == 0 || d.Call.Ellipsis.IsValid() || t.inLoop(d) || t.deferWraps[d] != nil {
		return false
	}
	var fun *types.Func
	switch fe := unparen(d.Call.Fun).(type) {
	case *ast.Ident:
		fun, _ = t.info.Uses[fe].(*types.Func)
	case *ast.SelectorExpr:
		if x, ok := fe.X.(*ast.Ident); ok {
			if _, pkg := t.info.Uses[x].(*types.PkgName); pkg {
				fun, _ = t.info.Uses[fe.Sel].(*types.Func)
			}
		}
	}
	if fun == nil {
		return false
	}
	var encl ast.Node
	for p := t.parent[d]; p != nil && encl == nil; p = t.parent[p] {
		switch p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			encl = p
		}
	}
	if encl == nil {
		return false
	}
	ptr := false
	for _, a := range d.Call.Args {
		if tv, ok := t.info.Types[a]; ok && tv.Value != nil {
			continue // a constant
		}
		id, ok := unparen(a).(*ast.Ident)
		if !ok {
			return false
		}
		v, _ := t.info.Uses[id].(*types.Var)
		if v == nil || t.global(v) || v.Pos() < encl.Pos() || v.Pos() >= encl.End() {
			return false
		}
		switch v.Type().Underlying().(type) {
		case *types.Pointer:
			ptr = true
		case *types.Basic:
			// a string or number: only assignment changes it
		default:
			return false
		}
		for _, u := range t.uses[v] {
			switch p := t.parent[u].(type) {
			case *ast.AssignStmt:
				for _, l := range p.Lhs {
					if l == ast.Expr(u) {
						return false
					}
				}
			case *ast.IncDecStmt:
				return false
			case *ast.UnaryExpr:
				if p.Op == token.AND {
					return false
				}
			case *ast.RangeStmt:
				if p.Key == ast.Expr(u) || p.Value == ast.Expr(u) {
					return false
				}
			}
		}
	}
	return ptr
}

// isStdType reports whether ty is pkg.name or *pkg.name.
func isStdType(ty types.Type, pkg, name string) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == pkg && n.Obj().Name() == name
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
