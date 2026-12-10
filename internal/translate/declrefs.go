package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Reference variables declared before they are assigned
// (docs/design/0047-deferred-references.md, M60): a local "var q *T" or
// "var s []T" declared without a value, every assignment of which is a
// borrow (&place, a sub-slice of a slice or array, a call whose result
// borrows), is a reference in GBC: ref[T] / mut[T] / view[T] /
// mutview[T]. GBC's checker then proves what Go's zero value hid: no
// use before the assignment on every path ("use of possibly
// uninitialized q") and no use after the borrowed value is gone.
// A variable assigned both a borrow and an owned value cannot be
// either, and is an error naming both assignments.

// declRef is a candidate: a variable declared without a value whose
// assignments all borrow.
type declRef struct {
	v     *types.Var
	spec  *ast.ValueSpec
	typ   ast.Expr   // the declaration's type expression
	rhs   []ast.Expr // the values assigned, in source order
	slice bool       // []T (a view), else *T (a reference)
}

// planDeclRefs finds the candidates (planned once, before inference;
// whether each becomes a reference depends on its uses, decided in
// declRefModes) and the mixed assignments, reported when generating.
func (t *translator) planDeclRefs() {
	t.declRefs = map[*types.Var]*declRef{}
	t.declRefRhs = map[ast.Expr]*declRef{}
	t.declRefMixed = nil
	t.inDeclRef = map[*declRef]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			ds, ok := n.(*ast.DeclStmt)
			if !ok {
				return true
			}
			gd, ok := ds.Decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				return true
			}
			for _, sp := range gd.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok || len(vs.Values) != 0 || vs.Type == nil {
					continue
				}
				for _, nm := range vs.Names {
					if v, _ := t.info.Defs[nm].(*types.Var); v != nil {
						t.planDeclRef(v, vs)
					}
				}
			}
			return true
		})
	}
}

func (t *translator) planDeclRef(v *types.Var, vs *ast.ValueSpec) {
	dr := &declRef{v: v, spec: vs, typ: vs.Type}
	switch v.Type().(type) {
	case *types.Pointer:
		if !t.isBox(v.Type()) {
			return
		}
	case *types.Slice:
		dr.slice = true
	default:
		return // a named pointer or slice type keeps Go's meaning
	}
	if len(vs.Names) != 1 || t.sharedVars[v] != nil {
		return
	}
	home := t.enclosingUnit(vs)
	var borrow, owned ast.Expr
	for _, u := range t.uses[v] {
		if t.enclosingUnit(u) != home {
			return // used inside a function literal: left to Go's meaning
		}
		as, ok := t.parent[u].(*ast.AssignStmt)
		if !ok {
			continue
		}
		for i, l := range as.Lhs {
			if l != ast.Expr(u) {
				continue
			}
			if as.Tok != token.ASSIGN || len(as.Lhs) != len(as.Rhs) {
				return // q, ok = ... / q += ...: not a plain assignment
			}
			r := as.Rhs[i]
			switch {
			case dr.slice && t.selfResliceOf(v, r):
				// x = x[:hi]: resized in place when x is owned (0072
				// decision 8), a narrower view when it is a reference
			case t.cloneSite(r.Pos()) || t.moveSite(r.Pos()):
				owned = r // //gbc:clone / //gbc:move: an owned value
			case t.borrowExpr(r, dr.slice):
				if borrow == nil {
					borrow = r
				}
				dr.rhs = append(dr.rhs, r)
			case t.ownedExpr(r):
				if owned == nil {
					owned = r
				}
			default:
				return // not known to be either: left to GBC's types
			}
		}
	}
	if borrow == nil {
		return
	}
	if owned != nil {
		t.declRefMixed = append(t.declRefMixed, [3]ast.Node{vs.Names[0], borrow, owned})
		return
	}
	t.declRefs[v] = dr
	for _, r := range dr.rhs {
		t.declRefRhs[r] = dr
	}
}

// enclosingUnit is the innermost function declaration or literal
// containing n.
func (t *translator) enclosingUnit(n ast.Node) ast.Node {
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		switch p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return p
		}
	}
	return nil
}

// borrowExpr: &place (not of a literal), a sub-slice of a slice or an
// array (for slices), or a call of a function whose result borrows.
func (t *translator) borrowExpr(e ast.Expr, slice bool) bool {
	switch x := unparen(e).(type) {
	case *ast.UnaryExpr:
		if x.Op != token.AND || slice {
			return false
		}
		_, lit := unparen(x.X).(*ast.CompositeLit)
		return !lit && t.addressable(x.X)
	case *ast.SliceExpr:
		if !slice || x.Slice3 {
			return false
		}
		switch t.typeOf(x.X).Underlying().(type) {
		case *types.Slice, *types.Array:
			return t.addressable(x.X)
		}
	case *ast.Ident:
		// a parameter or another such variable: a reference when it is
		// one (declRefMode)
		v, _ := t.info.Uses[x].(*types.Var)
		if v == nil || !types.Identical(v.Type(), t.typeOf(e)) {
			return false
		}
		if t.isParam(v) {
			return true
		}
		_, cand := t.declRefs[v]
		return cand
	case *ast.CallExpr:
		fn := t.calleeFunc(x)
		if fn == nil {
			return false
		}
		if fd := t.funcs[fn]; fd != nil && t.resultDirs[fd] != nil {
			// //gbc:result borrows(...) (resultborrows.go)
			return fn.Type().(*types.Signature).Results().Len() == 1
		}
		if rf := t.refFuncs[fn]; rf != nil && !rf.narrowed {
			_, ok := rf.results[0]
			return ok && fn.Type().(*types.Signature).Results().Len() == 1
		}
	}
	return false
}

// ownedExpr: a value that is certainly owned: new(T), &T{...}, a
// composite literal, make, append or a conversion to []byte.
func (t *translator) ownedExpr(e ast.Expr) bool {
	switch x := unparen(e).(type) {
	case *ast.UnaryExpr:
		_, lit := unparen(x.X).(*ast.CompositeLit)
		return x.Op == token.AND && lit
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		if b, ok := t.builtinName(x); ok {
			return b == "new" || b == "make" || b == "append"
		}
	}
	return false
}

// declRefOf: the candidate that rhs e (as assigned, before unparen) is
// assigned to, or nil.
func (t *translator) declRefOf(e ast.Node) *declRef {
	if x, ok := e.(ast.Expr); ok {
		return t.declRefRhs[x]
	}
	return nil
}

// declRefMode decides a candidate's mode from its uses: nil when it
// escapes (returned, stored, sent, captured by a goroutine) or is
// compared with nil, which a reference cannot be.
func (t *translator) declRefMode(dr *declRef) (mode, bool) {
	if t.inDeclRef[dr] {
		return mRef, true // a cycle (p = q; q = p): decided by the others
	}
	t.inDeclRef[dr] = true
	defer delete(t.inDeclRef, dr)
	e := t.effects(dr.v)
	if e&(effEscape|effNil|effLocal) != 0 {
		return 0, false
	}
	for _, r := range dr.rhs {
		id, ok := unparen(r).(*ast.Ident)
		if !ok {
			continue
		}
		v, _ := t.info.Uses[id].(*types.Var)
		if t.isParam(v) {
			if m, ok := t.modes[v]; !ok || m == mOwned {
				return 0, false // an owned parameter: assigning it moves it
			}
		} else if o := t.declRefs[v]; o != nil {
			if _, ok := t.declRefMode(o); !ok {
				return 0, false
			}
		}
	}
	mut := e&effMut != 0
	switch {
	case dr.slice && mut:
		return mMutView, true
	case dr.slice:
		return mView, true
	case mut:
		return mMut, true
	}
	return mRef, true
}

// declRefModes marks the candidates that become references (infer).
func (t *translator) declRefModes() {
	t.declRefOn = map[*types.Var]mode{}
	for _, v := range sortedVars(t.declRefs) {
		dr := t.declRefs[v]
		m, ok := t.declRefMode(dr)
		if !ok {
			continue
		}
		t.declRefOn[v] = m
		t.borrowed[v] = m
		if m == mMut {
			for _, r := range dr.rhs {
				if u, ok := unparen(r).(*ast.UnaryExpr); ok {
					t.addrMut[u] = true
				}
			}
		}
	}
}

// genDeclRefs rewrites the declarations' types and mutable sub-slices,
// and reports mixed assignments.
func (t *translator) genDeclRefs(f *ast.File) {
	for _, m := range t.declRefMixed {
		if t.fileIndex(m[0].Pos()) != t.curFile {
			continue
		}
		bl := t.fset.Position(m[1].Pos()).Line
		t.errorf(m[2].Pos(), "%s is assigned a borrow (%s, line %d) and an owned value here: a variable declared without a value is a reference only when every assignment borrows (use two variables)", m[0].(*ast.Ident).Name, t.srcOf(m[1]), bl)
	}
	for _, v := range sortedVars(t.declRefs) {
		dr := t.declRefs[v]
		m, ok := t.declRefOn[v]
		if !ok || t.fileIndex(dr.typ.Pos()) != t.curFile {
			continue
		}
		t.replaceNode(dr.typ, t.paramType(m, v.Type()))
		if m == mMutView {
			for _, r := range dr.rhs {
				if _, ok := unparen(r).(*ast.SliceExpr); ok {
					t.wrapNode(r, "mut(", ")", lvAdapt)
				}
			}
		}
	}
	_ = f
}

func sortedVars[V any](m map[*types.Var]V) []*types.Var {
	out := make([]*types.Var, 0, len(m))
	for v := range m {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pos() < out[j].Pos() })
	return out
}

// selfResliceOf reports r is v[:hi] or v[0:hi]: 0066 decision 1's
// in-place resize when v is owned.
func (t *translator) selfResliceOf(v *types.Var, r ast.Expr) bool {
	se, ok := unparen(r).(*ast.SliceExpr)
	if !ok || !t.resizeForm(se) {
		return false
	}
	id, ok := unparen(se.X).(*ast.Ident)
	return ok && t.info.Uses[id] == types.Object(v)
}
