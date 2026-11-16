package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Index rewrite for nil-able element-pointer results
// (docs/design/0025-translator-lifetimes.md decision 4): a function whose
// pointer result is either &p[i] for one slice parameter p or nil returns
// (int, bool) instead, and its call sites
//
//	r := f(xs, …); if r != nil { *r = … }
//
// become
//
//	i, ok := f(xs[:], …); if ok { xs[i] = … }
//
// Any other use of the result is rejected.

type idxFunc struct {
	fn    *types.Func
	decl  *ast.FuncDecl
	param *types.Var // the slice parameter the result indexes
	pidx  int        // its position
	sites []*idxSite
}

type idxSite struct {
	assign *ast.AssignStmt
	call   *ast.CallExpr
	r      *types.Var // the Go result variable
	base   ast.Expr   // the slice argument, a place
	iName  string
	okName string
}

// planIdxFuncs finds the functions and checks every call site.
func (t *translator) planIdxFuncs() {
	t.idxFuncs = map[*types.Func]*idxFunc{}
	t.idxWrites = map[*types.Var]bool{}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv != nil || fd.Type.TypeParams != nil || fd.Body == nil || fd.Type.Results == nil {
			continue
		}
		res := fd.Type.Results.List
		if len(res) != 1 || len(res[0].Names) > 0 {
			continue
		}
		if !t.isBox(t.typeOf(res[0].Type)) {
			continue
		}
		var param *types.Var
		ok, nils, elems := true, 0, 0
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				if len(n.Results) != 1 {
					ok = false
					return false
				}
				r := unparen(n.Results[0])
				if isNilExpr(t, r) {
					nils++
					return true
				}
				v := t.elemAddrParam(fd, r)
				if v == nil || (param != nil && v != param) {
					ok = false
					return false
				}
				param = v
				elems++
			}
			return true
		})
		if !ok || nils == 0 || elems == 0 || t.reassignedIn(fd.Body, param) {
			continue
		}
		f := &idxFunc{fn: fn, decl: fd, param: param}
		sig := fn.Type().(*types.Signature)
		for i := 0; i < sig.Params().Len(); i++ {
			if sig.Params().At(i) == param {
				f.pidx = i
			}
		}
		t.idxFuncs[fn] = f
	}
	if len(t.idxFuncs) == 0 {
		return
	}
	taken := map[*ast.FuncDecl]map[string]bool{}
	for _, file := range t.files {
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			fn, _ := t.info.Uses[id].(*types.Func)
			f := t.idxFuncs[fn]
			if f == nil {
				return true
			}
			call, isCall := t.parent[id].(*ast.CallExpr)
			if !isCall || unparen(call.Fun) != ast.Expr(id) {
				t.errorf(id.Pos(), "%s returns nil or a pointer into %s and is translated to return an index; it cannot be used as a function value", fn.Name(), f.param.Name())
				return true
			}
			if s := t.planIdxSite(f, call, taken); s != nil {
				f.sites = append(f.sites, s)
			}
			return true
		})
	}
}

// elemAddrParam: r is &p[e] for a slice parameter p of fd.
func (t *translator) elemAddrParam(fd *ast.FuncDecl, r ast.Expr) *types.Var {
	u, ok := r.(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return nil
	}
	ix, ok := unparen(u.X).(*ast.IndexExpr)
	if !ok {
		return nil
	}
	id, ok := unparen(ix.X).(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || !t.isParamOf(v, fd) {
		return nil
	}
	if _, isSlice := v.Type().Underlying().(*types.Slice); !isSlice {
		return nil
	}
	return v
}

// reassignedIn reports whether v is assigned in body.
func (t *translator) reassignedIn(body ast.Node, v *types.Var) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || as.Tok == token.DEFINE {
			return true
		}
		for _, l := range as.Lhs {
			if id, ok := unparen(l).(*ast.Ident); ok && t.info.Uses[id] == v {
				found = true
			}
		}
		return true
	})
	return found
}

// planIdxSite checks one call site; it reports and returns nil if the
// result is used in a way an index cannot express.
func (t *translator) planIdxSite(f *idxFunc, call *ast.CallExpr, taken map[*ast.FuncDecl]map[string]bool) *idxSite {
	name := f.fn.Name()
	as, ok := t.parent[call].(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 || as.Tok != token.DEFINE {
		t.errorf(call.Pos(), "the result of %s (nil or a pointer into %s) becomes an index: assign it with r := %s(…) and use it only as *r, r.f, r == nil and r != nil", name, f.param.Name(), name)
		return nil
	}
	lid, ok := as.Lhs[0].(*ast.Ident)
	r, _ := t.info.Defs[lid].(*types.Var)
	if !ok || r == nil {
		t.errorf(as.Pos(), "the result of %s cannot be discarded or assigned to an existing variable; write r := %s(…)", name, name)
		return nil
	}
	if f.pidx >= len(call.Args) {
		return nil
	}
	base := unparen(call.Args[f.pidx])
	bv := t.rootVar(base)
	if bv == nil {
		t.errorf(base.Pos(), "%s(…) returns an index into its argument %s, which must be a variable or field (not %s)", name, f.param.Name(), t.srcOf(base))
		return nil
	}
	encl := t.enclosingFunc(call)
	good := true
	last := call.End()
	written := false
	for _, u := range t.uses[r] {
		if u.End() > last {
			last = u.End()
		}
		if t.enclosingFunc(u) != encl || t.insideFuncLit(u, encl) {
			t.errorf(u.Pos(), "%s (the result of %s, an index in GBC) cannot be captured by a closure", r.Name(), name)
			good = false
			continue
		}
		switch p := t.parent[u].(type) {
		case *ast.BinaryExpr:
			if (p.Op == token.EQL || p.Op == token.NEQ) && (isNilExpr(t, p.X) || isNilExpr(t, p.Y)) {
				continue
			}
			if p.Op == token.EQL || p.Op == token.NEQ {
				t.errorf(p.Pos(), "%s (the result of %s) is compared with another pointer; it becomes an index in GBC", r.Name(), name)
				good = false
				continue
			}
		case *ast.StarExpr:
			written = written || t.exprWritten(p)
			continue
		case *ast.SelectorExpr:
			if p.X == ast.Expr(u) {
				written = written || t.exprWritten(p) || t.ptrMethodCall(p)
				continue
			}
		case *ast.AssignStmt:
			t.errorf(u.Pos(), "%s (the result of %s) is stored; it becomes an index in GBC and can only be dereferenced or compared with nil", r.Name(), name)
			good = false
			continue
		case *ast.CallExpr:
			t.errorf(u.Pos(), "%s (the result of %s) is passed on; it becomes an index in GBC and can only be dereferenced or compared with nil", r.Name(), name)
			good = false
			continue
		}
		t.errorf(u.Pos(), "%s (the result of %s) is used as a pointer; it becomes an index in GBC and can only be dereferenced or compared with nil", r.Name(), name)
		good = false
	}
	// the slice argument must stay the same slice while the index is used
	ast.Inspect(encl, func(n ast.Node) bool {
		as2, ok := n.(*ast.AssignStmt)
		if !ok || as2.Pos() < call.End() || as2.Pos() > last {
			return true
		}
		for _, l := range as2.Lhs {
			if ls, bs := t.srcOf(unparen(l)), t.srcOf(base); ls == bs || strings.HasPrefix(bs, ls+".") {
				t.errorf(as2.Pos(), "%s is reassigned while %s (the result of %s, an index into it in GBC) is in use", t.srcOf(base), r.Name(), name)
				good = false
			}
		}
		return true
	})
	if !good {
		return nil
	}
	if written {
		t.idxWrites[bv] = true
	}
	if taken[encl] == nil {
		taken[encl] = map[string]bool{}
	}
	return &idxSite{assign: as, call: call, r: r, base: base,
		iName: t.localFresh(encl, taken[encl], "i"), okName: t.localFresh(encl, taken[encl], "ok")}
}

// rootVar returns the variable a place expression x, x.f, x.f.g is rooted
// at, or nil for anything else.
func (t *translator) rootVar(e ast.Expr) *types.Var {
	switch x := unparen(e).(type) {
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		return v
	case *ast.SelectorExpr:
		if s := t.info.Selections[x]; s == nil || s.Kind() != types.FieldVal {
			return nil
		}
		return t.rootVar(x.X)
	}
	return nil
}

func (t *translator) enclosingFunc(n ast.Node) *ast.FuncDecl {
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		if fd, ok := p.(*ast.FuncDecl); ok {
			return fd
		}
	}
	return nil
}

func (t *translator) insideFuncLit(n ast.Node, stop ast.Node) bool {
	for p := t.parent[n]; p != nil && p != stop; p = t.parent[p] {
		if _, ok := p.(*ast.FuncLit); ok {
			return true
		}
	}
	return false
}

// ptrMethodCall: r.M() calling a method with a pointer receiver (it may
// write through r).
func (t *translator) ptrMethodCall(sel *ast.SelectorExpr) bool {
	s := t.info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return false
	}
	sig, ok := s.Obj().Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	_, isPtr := sig.Recv().Type().(*types.Pointer)
	return isPtr
}

// localFresh picks base, base2, ... not used in fd, at package level or
// by an earlier rewrite in fd.
func (t *translator) localFresh(fd *ast.FuncDecl, taken map[string]bool, base string) string {
	used := map[string]bool{}
	if fd != nil {
		ast.Inspect(fd, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				used[id.Name] = true
			}
			return true
		})
	}
	for i := 1; ; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s%d", base, i)
		}
		if !used[name] && !taken[name] && t.pkg.Scope().Lookup(name) == nil {
			taken[name] = true
			return name
		}
	}
}

// genIdxFuncs rewrites the functions and their call sites.
func (t *translator) genIdxFuncs(f *ast.File) {
	for _, fn := range t.funcList {
		x := t.idxFuncs[fn]
		if x == nil {
			continue
		}
		if t.fileIndex(x.decl.Pos()) == t.fileIndex(f.Pos()) {
			t.replaceNode(x.decl.Type.Results.List[0].Type, "(int, bool)")
			ast.Inspect(x.decl.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					r := unparen(n.Results[0])
					if isNilExpr(t, r) {
						t.replaceNode(n.Results[0], "0, false")
					} else {
						ix := unparen(r.(*ast.UnaryExpr).X).(*ast.IndexExpr)
						t.replaceNode(n.Results[0], t.srcOf(ix.Index)+", true")
					}
				}
				return true
			})
		}
		for _, s := range x.sites {
			if t.fileIndex(s.assign.Pos()) != t.fileIndex(f.Pos()) {
				continue
			}
			t.replaceNode(s.assign.Lhs[0], s.iName+", "+s.okName)
			elem := t.srcOf(s.base) + "[" + s.iName + "]"
			for _, u := range t.uses[s.r] {
				t.handled[u] = true
				switch p := t.parent[u].(type) {
				case *ast.BinaryExpr:
					if p.Op == token.NEQ {
						t.replaceNode(p, s.okName)
					} else {
						t.replaceNode(p, "!"+s.okName)
					}
				case *ast.StarExpr:
					t.replaceNode(p, elem)
				case *ast.SelectorExpr:
					t.replaceNode(u, elem)
				}
			}
		}
	}
}
