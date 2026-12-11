package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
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
	// inferred for a struct that borrows without //gbc:borrows (0052
	// decision 3, planValueVars): its callers are checked there, and its
	// parameters do not decide whether the struct borrows
	inferred bool
}

// planBorrowsDirs runs before planBorrowStructs.
func (t *translator) planBorrowsDirs() {
	t.lifeParamNames = map[*types.Var]string{}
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
		t.borrowsDir[obj] = i
		t.dirUsed[i] = true
	}
	if len(t.borrowsDir) == 0 {
		return
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv != nil || fd.Body == nil {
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
				if bs.libs[fi] {
					// parameters lent to the library constructor (0073
					// decision 4)
					for _, pv := range t.libStoreParams(v, c.decl) {
						if t.lifeParams[pv] == 0 {
							t.lifeParams[pv] = mRef
						}
						if _, ok := t.lifeParamNames[pv]; !ok {
							t.lifeParamNames[pv] = t.lifeNames(c.bs)[0]
						}
					}
					continue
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
				if _, ok := t.lifeParamNames[pv]; !ok {
					t.lifeParamNames[pv] = t.fieldLife(c.bs, fi)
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
			if c == nil || c.inferred {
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
		t.insertLifeParams(fd, t.lifeDecl(c.bs))
		res := fd.Type.Results.List[0]
		// the declared result (Iter[T] in a generic constructor), not the
		// generic type itself
		rt := fn.Type().(*types.Signature).Results().At(0).Type()
		if p, ok := rt.(*types.Pointer); ok {
			rt = p.Elem()
		}
		name, _ := t.borrowStructName(rt.(*types.Named))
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

// Named lifetimes (M53 T2, proposal P4; 0040 "Named lifetimes"):
// //gbc:borrows k v names the struct's lifetimes, S[k, v lifetime], and
// //gbc:lifetime k on each borrowing field picks one. Constructor
// parameters stored into a field, and method results that are data of
// fields with one lifetime, take that field's lifetime. Without names
// the struct has the one lifetime a (0025).

// lifeNames: the struct's lifetime names.
func (t *translator) lifeNames(obj *types.TypeName) []string {
	if i, ok := t.borrowsDir[obj]; ok && len(t.directives[i].Args) > 0 {
		return t.directives[i].Args
	}
	return []string{"a"}
}

// lifeDecl: "a lifetime", "k, v lifetime".
func (t *translator) lifeDecl(obj *types.TypeName) string {
	return strings.Join(t.lifeNames(obj), ", ") + " lifetime"
}

// fieldLife: the lifetime of field i of obj.
func (t *translator) fieldLife(obj *types.TypeName, i int) string {
	if l := t.fieldLifes[obj][i]; l != "" {
		return l
	}
	return t.lifeNames(obj)[0]
}

// planFieldLifes reads //gbc:lifetime on the fields of structs with
// named lifetimes; planBorrowStructs runs it once it has chosen the
// borrowing structs, before planning method results.
func (t *translator) planFieldLifes() {
	t.fieldLifes = map[*types.TypeName]map[int]string{}
	for i, d := range t.directives {
		if d.Name != "lifetime" {
			continue
		}
		t.dirUsed[i] = true
		fl, _ := d.Node.(*ast.Field)
		var obj *types.TypeName
		var spec *ast.TypeSpec
		for _, o := range t.borrowsObjs() {
			ts, _ := t.directives[t.borrowsDir[o]].Node.(*ast.TypeSpec)
			if st, ok := ts.Type.(*ast.StructType); ok && fl != nil && fl.Pos() >= st.Pos() && fl.End() <= st.End() {
				obj, spec = o, ts
			}
		}
		if obj == nil || len(t.directives[t.borrowsDir[obj]].Args) == 0 {
			t.dirErrorf(d, "applies to a field of a struct whose //gbc:borrows names its lifetimes (//gbc:borrows k v)")
			continue
		}
		name := d.Args[0]
		known := false
		for _, l := range t.lifeNames(obj) {
			known = known || l == name
		}
		if !known {
			t.dirErrorf(d, "%s is not a lifetime of %s (//gbc:borrows %s)", name, obj.Name(), strings.Join(t.lifeNames(obj), " "))
			// reported: the field counts as named (no second error)
			name = t.lifeNames(obj)[0]
		}
		k := 0
		for _, f := range spec.Type.(*ast.StructType).Fields.List {
			n := len(f.Names)
			if n == 0 {
				n = 1
			}
			if f == fl {
				bs := t.borrowStructs[obj]
				for j := k; j < k+n; j++ {
					if bs != nil {
						if _, isB := bs.fields[j]; !isB {
							t.dirErrorf(d, "the field does not hold borrowed data (a slice or a pointer stored from elsewhere)")
							break
						}
					}
					if t.fieldLifes[obj] == nil {
						t.fieldLifes[obj] = map[int]string{}
					}
					t.fieldLifes[obj][j] = name
				}
			}
			k += n
		}
	}
	for _, obj := range t.borrowsObjs() {
		d := t.directives[t.borrowsDir[obj]]
		bs := t.borrowStructs[obj]
		if len(d.Args) == 0 || bs == nil {
			continue
		}
		if tps := obj.Type().(*types.Named).TypeParams(); tps != nil {
			// lifetimes follow the type parameters in one list (0045 decision 1)
			for i := 0; i < tps.Len(); i++ {
				for _, l := range d.Args {
					if tps.At(i).Obj().Name() == l {
						t.dirErrorf(d, "lifetime %s is also a type parameter of %s: rename one", l, obj.Name())
					}
				}
			}
		}
		st := obj.Type().Underlying().(*types.Struct)
		for _, fi := range sortedFields(bs) {
			if t.fieldLifes[obj][fi] == "" {
				t.errs = append(t.errs, Diag{Pos: t.fset.Position(st.Field(fi).Pos()), Msg: fmt.Sprintf("%s.%s holds borrowed data: name its lifetime with //gbc:lifetime (one of %s)", obj.Name(), st.Field(fi).Name(), strings.Join(d.Args, ", "))})
			}
		}
		for _, fn := range t.funcList {
			c := t.borrowCtors[fn]
			if c == nil || c.bs != obj {
				continue
			}
			params := c.decl.Type.Params.List
			if c.decl.Type.TypeParams != nil {
				params = append(slices.Clone(c.decl.Type.TypeParams.List), params...)
			}
			for _, fl := range params {
				for _, n := range fl.Names {
					for _, l := range d.Args {
						if n.Name == l {
							t.dirErrorf(d, "lifetime %s is also a parameter of %s: rename one", l, c.decl.Name.Name)
						}
					}
				}
			}
		}
	}
}

// borrowsObjs: the structs marked //gbc:borrows, in source order.
func (t *translator) borrowsObjs() []*types.TypeName {
	var out []*types.TypeName
	for _, d := range t.directives {
		if ts, ok := d.Node.(*ast.TypeSpec); ok && d.Name == "borrows" {
			if obj, _ := t.info.Defs[ts.Name].(*types.TypeName); obj != nil {
				if _, ok := t.borrowsDir[obj]; ok {
					out = append(out, obj)
				}
			}
		}
	}
	return out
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
