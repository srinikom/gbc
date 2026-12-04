package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// //gbc:borrows on a struct type (M48 T14, docs/design/0040-go-source-mode.md
// decision 4) fixes what 0025 infers: the struct is a borrowing struct
// S[a lifetime], an error if no field ever stores borrowed data. It also
// admits constructors, which 0025 rejects ("cannot be passed to or
// returned from a function"): a function returning S or *S whose every
// return is an S literal becomes func New[a lifetime](...) S[a], returning
// the struct by value, and the parameters it stores take the lifetime
// (src view[byte, a]). A caller holds a pointer in Go and a value in GBC,
// so the result must be kept in one variable (v := New(...)) used only
// through v.f and v.M(...): a copy would not share Go's state.

type borrowCtor struct {
	bs   *types.TypeName
	decl *ast.FuncDecl
	ptr  bool // returns *S in Go
}

// planBorrowsDirs runs before planBorrowStructs.
func (t *translator) planBorrowsDirs() {
	t.borrowsDir = map[*types.TypeName]int{}
	t.borrowCtors = map[*types.Func]*borrowCtor{}
	for i, d := range t.directives {
		if d.Name != "borrows" {
			continue
		}
		ts, ok := d.Node.(*ast.TypeSpec)
		if !ok {
			continue
		}
		obj, _ := t.info.Defs[ts.Name].(*types.TypeName)
		if obj == nil {
			continue
		}
		if ts.TypeParams != nil {
			t.dirErrorf(d, "not supported on generic types")
			continue
		}
		t.borrowsDir[obj] = i
		t.dirUsed[i] = true
	}
	if len(t.borrowsDir) == 0 {
		return
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv != nil || fd.Type.TypeParams != nil || fd.Body == nil {
			continue
		}
		sig := fn.Type().(*types.Signature)
		if sig.Results().Len() != 1 {
			continue
		}
		rt := sig.Results().At(0).Type()
		ptr := false
		if p, ok := rt.(*types.Pointer); ok {
			rt, ptr = p.Elem(), true
		}
		n, ok := rt.(*types.Named)
		if !ok {
			continue
		}
		if _, has := t.borrowsDir[n.Obj()]; !has {
			continue
		}
		ok = true
		ast.Inspect(fd.Body, func(x ast.Node) bool {
			switch x := x.(type) {
			case *ast.FuncLit:
				return false
			case *ast.ReturnStmt:
				if len(x.Results) != 1 || t.ctorLit(x.Results[0], n.Obj(), ptr) == nil {
					ok = false
				}
			}
			return true
		})
		if ok {
			t.borrowCtors[fn] = &borrowCtor{bs: n.Obj(), decl: fd, ptr: ptr}
		}
	}
}

// ctorLit: the S literal e returns (&S{...} for a *S result).
func (t *translator) ctorLit(e ast.Expr, obj *types.TypeName, ptr bool) *ast.CompositeLit {
	e = unparen(e)
	if ptr {
		u, ok := e.(*ast.UnaryExpr)
		if !ok || u.Op != token.AND {
			return nil
		}
		e = unparen(u.X)
	}
	cl, ok := e.(*ast.CompositeLit)
	if !ok {
		return nil
	}
	if n, ok := t.typeOf(cl).(*types.Named); !ok || n.Obj() != obj {
		return nil
	}
	return cl
}

// ctorOf: the constructor fd is, if any.
func (t *translator) ctorOf(fd *ast.FuncDecl) *borrowCtor {
	if fd == nil {
		return nil
	}
	if fn, _ := t.info.Defs[fd.Name].(*types.Func); fn != nil {
		return t.borrowCtors[fn]
	}
	return nil
}

// ctorParamStore: v (a value stored into a borrowing field) is a
// parameter of a constructor (or a sub-slice of one): it borrows.
func (t *translator) ctorParamStore(v ast.Expr) bool {
	r := unparen(v)
	if se, ok := r.(*ast.SliceExpr); ok {
		r = unparen(se.X)
	}
	id, ok := r.(*ast.Ident)
	if !ok {
		return false
	}
	pv, _ := t.info.Uses[id].(*types.Var)
	fd := t.enclosingFunc(v)
	return pv != nil && t.ctorOf(fd) != nil && t.isParamOf(pv, fd)
}

// planCtorParams gives the constructor parameters stored into borrowing
// fields the struct's lifetime (after planBorrowStructs).
func (t *translator) planCtorParams() {
	for _, fn := range t.funcList {
		c := t.borrowCtors[fn]
		if c == nil {
			continue
		}
		bs := t.borrowStructs[c.bs]
		if bs == nil {
			delete(t.borrowCtors, fn)
			continue
		}
		ast.Inspect(c.decl.Body, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if nt, ok := t.typeOf(cl).(*types.Named); !ok || nt.Obj() != c.bs {
				return true
			}
			for i, el := range cl.Elts {
				fi, v := i, el
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					fi, v = t.fieldIndex(c.bs, kv.Key.(*ast.Ident).Name), kv.Value
				}
				m, isB := bs.fields[fi]
				if !isB || !t.ctorParamStore(v) {
					continue
				}
				r := unparen(v)
				if se, ok := r.(*ast.SliceExpr); ok {
					r = unparen(se.X)
				}
				pv := t.info.Uses[r.(*ast.Ident)].(*types.Var)
				if m == mMutView || m == mMut || t.lifeParams[pv] == 0 {
					t.lifeParams[pv] = m
				}
			}
			return true
		})
	}
	t.checkCtorCalls()
}

// checkCtorCalls: a constructor's result is kept in one variable used
// only through fields and methods.
func (t *translator) checkCtorCalls() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn := t.calleeFunc(call)
			c := t.borrowCtors[fn]
			if c == nil {
				return true
			}
			name := fn.Name()
			bad := func(pos token.Pos) {
				t.errorf(pos, "%s returns a %s by value in GBC (%s is //gbc:borrows): keep its result in one variable, v := %s(...), and use it only as v.field and v.Method(...)", name, c.bs.Name(), c.bs.Name(), name)
			}
			if se, ok := t.parent[call].(*ast.SelectorExpr); ok && se.X == ast.Expr(call) {
				return true // New(...).M() / New(...).f
			}
			as, ok := t.parent[call].(*ast.AssignStmt)
			if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 {
				bad(call.Pos())
				return true
			}
			id, _ := as.Lhs[0].(*ast.Ident)
			v, _ := t.info.Defs[id].(*types.Var)
			if v == nil {
				bad(call.Pos())
				return true
			}
			for _, u := range t.uses[v] {
				if se, ok := t.parent[u].(*ast.SelectorExpr); ok && se.X == ast.Expr(u) {
					continue
				}
				bad(u.Pos())
			}
			return true
		})
	}
}

// genCtors rewrites the constructors of borrowing structs.
func (t *translator) genCtors(f *ast.File) {
	for _, fn := range t.funcList {
		c := t.borrowCtors[fn]
		if c == nil || t.fileIndex(c.decl.Pos()) != t.fileIndex(f.Pos()) {
			continue
		}
		if t.borrowStructs[c.bs] == nil {
			continue // no longer a borrowing struct (an error was reported)
		}
		fd := c.decl
		t.insertAt(fd.Name.End(), "[a lifetime]")
		res := fd.Type.Results.List[0]
		name, _ := t.borrowStructName(t.borrowStructs[c.bs].obj.Type().(*types.Named))
		t.replaceNode(res.Type, name)
		if !c.ptr {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if r, ok := n.(*ast.ReturnStmt); ok {
				if u, ok := unparen(r.Results[0]).(*ast.UnaryExpr); ok && u.Op == token.AND {
					t.replaceRange(u.Pos(), u.X.Pos(), "")
				}
			}
			return true
		})
	}
}

func (t *translator) hasBorrowsDir(obj *types.TypeName) bool {
	_, ok := t.borrowsDir[obj]
	return ok
}

// enclosingFuncType: the declaration whose signature contains n.
func (t *translator) enclosingFuncType(n ast.Node) *ast.FuncDecl {
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		switch p := p.(type) {
		case *ast.FuncDecl:
			return p
		case *ast.BlockStmt, *ast.FuncLit:
			return nil
		}
	}
	return nil
}
