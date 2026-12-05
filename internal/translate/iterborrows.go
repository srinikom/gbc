package translate

import (
	"go/ast"
	"go/types"
	"strings"

	"gbc/internal/directive"
)

// Iterators yielding borrows (docs/design/0048-func-type-directives.md
// decision 6, M58 T7): //gbc:result borrows(s) on a function whose result
// is iter.Seq[*T] or iter.Seq2[K, *V] lowers the yielded pointer to a
// borrow of s: the result becomes iter.Seq[ref[T]] (mut[T] when s is
// pinned mut/mutview), the returned function literal's yield parameter
// takes the borrowed type (a func spec, so yield(i, &s[i]) lends), and s
// is lent to the function (view/ref, or mutview/mut). GBC checks the
// rest: the iterator borrows s for its lifetime, and a yielded borrow
// lives for one call of the loop body (it cannot be kept past the
// iteration, and s cannot change while the iterator is live).

// iterBorrow is a function returning an iterator that yields borrows.
type iterBorrow struct {
	result int  // index of the iterator result
	mode   mode // mode of the yielded borrow: mRef or mMut
	lits   []*ast.FuncLit
}

// iterSeqPtr returns the type expression of the yielded pointer (the
// last type argument) of an iter.Seq[*T] / iter.Seq2[K, *V] type
// expression, or nil.
func (t *translator) iterSeqPtr(e ast.Expr) ast.Expr {
	var x ast.Expr
	var last ast.Expr
	switch ix := e.(type) {
	case *ast.IndexExpr:
		x, last = ix.X, ix.Index
	case *ast.IndexListExpr:
		x, last = ix.X, ix.Indices[len(ix.Indices)-1]
	default:
		return nil
	}
	tn, ok := t.typeOf(x).(*types.Named)
	if !ok {
		if sel, ok := x.(*ast.SelectorExpr); ok {
			if obj, ok := t.info.Uses[sel.Sel].(*types.TypeName); ok {
				tn, _ = obj.Type().(*types.Named)
			}
		}
	}
	if tn == nil {
		if obj, ok := t.objOfTypeExpr(x).(*types.TypeName); ok {
			tn, _ = obj.Type().(*types.Named)
		}
	}
	if tn == nil || tn.Obj().Pkg() == nil || tn.Obj().Pkg().Path() != "iter" || (tn.Obj().Name() != "Seq" && tn.Obj().Name() != "Seq2") {
		return nil
	}
	if _, ptr := t.typeOf(last).(*types.Pointer); !ptr {
		return nil
	}
	return last
}

// objOfTypeExpr returns the object a (possibly qualified) type name
// denotes.
func (t *translator) objOfTypeExpr(x ast.Expr) types.Object {
	switch x := x.(type) {
	case *ast.Ident:
		return t.info.Uses[x]
	case *ast.SelectorExpr:
		return t.info.Uses[x.Sel]
	}
	return nil
}

// planIterBorrows plans fd when its //gbc:result borrows(...) result is an
// iterator yielding pointers; false when it has none.
func (t *translator) planIterBorrows(fn *types.Func, fd *ast.FuncDecl, d directive.Directive, order []*types.Var, rf *refFunc) bool {
	idx := -1
	k := 0
	for _, fl := range fd.Type.Results.List {
		n := len(fl.Names)
		if n == 0 {
			n = 1
		}
		if t.iterSeqPtr(fl.Type) != nil {
			idx = k
		}
		k += n
	}
	if idx < 0 {
		return false
	}
	if k != 1 {
		t.dirErrorf(d, "an iterator yielding borrows must be the only result")
		return true
	}
	ym := mRef
	for _, src := range order {
		if m, ok := t.pinnedParam(fd, src); ok && (m == mMut || m == mMutView) {
			ym = mMut
		}
	}
	ib := &iterBorrow{result: idx, mode: ym}
	bad := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			var lit *ast.FuncLit
			if len(n.Results) == 1 {
				lit, _ = unparen(n.Results[0]).(*ast.FuncLit)
			}
			if lit == nil || len(lit.Type.Params.List) != 1 || len(lit.Type.Params.List[0].Names) != 1 {
				t.errorf(n.Pos(), "%s has //gbc:result borrows(%s): return a function literal func(yield func(...) bool) { ... }", fd.Name.Name, strings.Join(directive.BorrowSources(d.Args), ", "))
				bad = true
				return false
			}
			ib.lits = append(ib.lits, lit)
		}
		return true
	})
	if bad || len(ib.lits) == 0 {
		return true
	}
	for _, lit := range ib.lits {
		yv, _ := t.info.Defs[lit.Type.Params.List[0].Names[0]].(*types.Var)
		if yv == nil {
			return true
		}
		ysig, ok := yv.Type().Underlying().(*types.Signature)
		if !ok || ysig.Params().Len() == 0 {
			return true
		}
		ms := make([]mode, ysig.Params().Len())
		ms[len(ms)-1] = ym
		if t.fnSpecs == nil {
			t.fnSpecs = map[*types.Var]*fnSpec{}
		}
		t.fnSpecs[yv] = &fnSpec{params: ms, src: "iterator"}
	}
	for _, src := range order {
		m := mView
		if _, isPtr := src.Type().(*types.Pointer); isPtr {
			m = mRef
		}
		if ym == mMut {
			m = mutOf(m)
		}
		rf.required[src] = m
	}
	t.refFuncs[fn] = rf
	if t.iterFuncs == nil {
		t.iterFuncs = map[*types.Func]*iterBorrow{}
	}
	t.iterFuncs[fn] = ib
	return true
}

// pinnedParam reads a //gbc:param pin of v on fd before pins are planned.
func (t *translator) pinnedParam(fd *ast.FuncDecl, v *types.Var) (mode, bool) {
	for _, d := range t.directives {
		if d.Name != "param" || d.Node != ast.Node(fd) {
			continue
		}
		for _, a := range d.Args {
			name, m, ok := strings.Cut(a, "=")
			if ok && name == v.Name() {
				pm, known := pinModes[m]
				return pm, known
			}
		}
	}
	return 0, false
}

// genIterBorrows writes the borrowed yield types of the iterators planned
// by planIterBorrows: the result type and the returned literals' yield
// parameter.
func (t *translator) genIterBorrows(f *ast.File) {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		fn, _ := t.info.Defs[fd.Name].(*types.Func)
		ib := t.iterFuncs[fn]
		if ib == nil {
			continue
		}
		for _, fl := range fd.Type.Results.List {
			if p := t.iterSeqPtr(fl.Type); p != nil {
				t.replaceNode(p, t.paramType(ib.mode, t.typeOf(p)))
			}
		}
		for _, lit := range ib.lits {
			t.genFields(lit.Type.Params)
		}
	}
}
