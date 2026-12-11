package translate

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
)

// In-place delete, insert and truncation of an owned slice (docs/design/
// 0072-translator-corpus-gaps-4.md decision 12 (B)). Go changes a slice
// through a window of itself; GBC writes the same operations as
// slices.Delete and slices.Insert statements on the owned slice (the
// checker's sliceInPlace), for any element type:
//
//	s = append(s[:i], s[j:]...)                         s = slices.Delete(s, i, j)
//	s = append(s[:i], append([]T{v, w}, s[i:]...)...)   s = slices.Insert(s, i, v, w)
//	s = s[:hi]  (elements that own memory)              s = slices.Delete(s, hi, len(s))
//	return s[:hi]                                       s = slices.Delete(s, hi, len(s)); return s
//
// The delete form needs j >= i evident (the same expression, or the same
// base plus a larger constant); for j < i Go duplicates elements and the
// statement keeps GBC's "cannot append to a view". s is a variable or a
// field path (no index or call), the same on both sides. The delete and
// insert forms are planned from the syntax (their Go translation never
// type-checks in GBC); a truncation is a repair of GBC's "cannot use
// s[:hi] (type view[T]) as type []T" (an owned s), so a view keeps its
// re-slice. Elements removed are destroyed once, inserted values move
// in; growing an owning-element slice past its length stays rejected
// (slices.Delete panics for hi > len).

// sliceOp is a planned delete or insert.
type sliceOp struct {
	insert bool
	call   *ast.CallExpr // the outer append
}

// planSliceOps finds the delete and insert forms.
func (t *translator) planSliceOps() {
	t.sliceOps = map[*ast.AssignStmt]*sliceOp{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
				return true
			}
			if op := t.sliceOpOf(as); op != nil && t.slicesName(as.Pos()) != "" {
				t.sliceOps[as] = op
			}
			return true
		})
	}
}

// sliceOpOf matches as against the delete and insert forms.
func (t *translator) sliceOpOf(as *ast.AssignStmt) *sliceOp {
	call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok || len(call.Args) != 2 || !call.Ellipsis.IsValid() {
		return nil
	}
	if b, ok := t.builtinName(call); !ok || b != "append" {
		return nil
	}
	if _, ok := t.typeOf(as.Lhs[0]).Underlying().(*types.Slice); !ok || !pathExpr(as.Lhs[0]) {
		return nil
	}
	lhs := t.srcOf(unparen(as.Lhs[0]))
	head, ok := unparen(call.Args[0]).(*ast.SliceExpr)
	if !ok || !t.prefixOf(head, lhs) {
		return nil
	}
	switch a := unparen(call.Args[1]).(type) {
	case *ast.SliceExpr:
		// append(s[:i], s[j:]...)
		if !t.suffixOf(a, lhs) || !t.evidentOrder(head.High, a.Low) {
			return nil
		}
		return &sliceOp{call: call}
	case *ast.CallExpr:
		// append(s[:i], append([]T{v...}, s[i:]...)...)
		if len(a.Args) != 2 || !a.Ellipsis.IsValid() {
			return nil
		}
		if b, ok := t.builtinName(a); !ok || b != "append" {
			return nil
		}
		lit, ok := unparen(a.Args[0]).(*ast.CompositeLit)
		tail, ok2 := unparen(a.Args[1]).(*ast.SliceExpr)
		if !ok || !ok2 || !t.suffixOf(tail, lhs) || t.srcOf(tail.Low) != t.srcOf(head.High) {
			return nil
		}
		if lt, ok := t.typeOf(lit).Underlying().(*types.Slice); !ok || !types.Identical(t.typeOf(lit), t.typeOf(as.Lhs[0])) && !types.Identical(lt, t.typeOf(as.Lhs[0]).Underlying()) {
			return nil
		}
		if _, ok := lit.Type.(*ast.ArrayType); !ok {
			return nil
		}
		for _, el := range lit.Elts {
			if _, kv := el.(*ast.KeyValueExpr); kv {
				return nil
			}
		}
		return &sliceOp{insert: true, call: call}
	}
	return nil
}

// pathExpr: a variable or a field path (x, x.f, (*p).f), the places the
// GBC checker's in-place forms accept.
func pathExpr(e ast.Expr) bool {
	switch x := unparen(e).(type) {
	case *ast.Ident:
		return !isBlank(x)
	case *ast.SelectorExpr:
		return pathExpr(x.X)
	case *ast.StarExpr:
		return pathExpr(x.X)
	}
	return false
}

// prefixOf: se is s[:i] (or s[0:i]) with s's text lhs.
func (t *translator) prefixOf(se *ast.SliceExpr, lhs string) bool {
	return !se.Slice3 && se.High != nil && t.resizeForm(se) && t.srcOf(unparen(se.X)) == lhs
}

// suffixOf: se is s[j:] with s's text lhs.
func (t *translator) suffixOf(se *ast.SliceExpr, lhs string) bool {
	return !se.Slice3 && se.Low != nil && se.High == nil && t.srcOf(unparen(se.X)) == lhs
}

// evidentOrder reports j >= i from the syntax: the same expression, or
// the same base with a constant offset at least i's.
func (t *translator) evidentOrder(i, j ast.Expr) bool {
	bi, ci, ok1 := t.baseOffset(i)
	bj, cj, ok2 := t.baseOffset(j)
	return ok1 && ok2 && bi == bj && cj >= ci
}

// baseOffset splits e into a base expression's text and a constant
// offset (x, x+c, x-c, c).
func (t *translator) baseOffset(e ast.Expr) (string, int64, bool) {
	e = unparen(e)
	if tv, ok := t.info.Types[e]; ok && tv.Value != nil {
		c, ok := constant.Int64Val(constant.ToInt(tv.Value))
		return "", c, ok
	}
	if b, ok := e.(*ast.BinaryExpr); ok && (b.Op == token.ADD || b.Op == token.SUB) {
		if tv, ok := t.info.Types[b.Y]; ok && tv.Value != nil {
			c, ok := constant.Int64Val(constant.ToInt(tv.Value))
			if !ok {
				return "", 0, false
			}
			if b.Op == token.SUB {
				c = -c
			}
			return t.srcOf(unparen(b.X)), c, true
		}
	}
	return t.srcOf(e), 0, true
}

// slicesName returns the name the file at pos refers to package slices
// by (adding the import when it is missing), or "" when the name is
// taken by something else.
func (t *translator) slicesName(pos token.Pos) string {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return ""
	}
	f := t.files[fi]
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		name := ""
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if p == "slices" {
			if name == "_" || name == "." {
				return ""
			}
			if name == "" {
				name = "slices"
			}
			return name
		}
		if name == "slices" {
			return "" // another package named slices
		}
	}
	if sc := t.info.Scopes[f]; sc != nil && sc.Parent() != nil && sc.Parent().Lookup("slices") != nil {
		return "" // a package-level name slices
	}
	return "slices"
}

// truncRepair handles GBC's "cannot use s[:hi] (type view[T]) as type
// []T" for s = s[:hi] on an owned slice whose elements own memory, and
// for return s[:hi] of an owned local or parameter s: a truncation
// (slices.Delete(s, hi, len(s))). Elements that own nothing are resized
// (0066 decision 1); a type parameter's elements keep 0072 decision 8's
// copyable inference.
func (t *translator) truncRepair(se *ast.SliceExpr) bool {
	if se == nil || t.truncs[se] || t.clones[se] || !t.resizeForm(se) || t.slicesName(se.Pos()) == "" {
		return false
	}
	st, ok := t.typeOf(se.X).Underlying().(*types.Slice)
	if !ok || ownsNothing(st.Elem()) || !types.Identical(t.typeOf(se.X), t.typeOf(se)) {
		return false
	}
	if _, ok := st.Elem().(*types.TypeParam); ok {
		return false
	}
	if t.evidentGrowth(se) {
		return false // s[:cap(s)], s[:len(s)+1]: owning elements never grow in place
	}
	if t.selfReslice(se) {
		if !pathExpr(se.X) || t.exactClone(st.Elem()) {
			// an exact copy keeps today's translation, clone(s[:hi]):
			// it also drops the capacity, which code reusing a buffer
			// up to cap (s = s[:0]; if cap(s) < n {...}; s = s[:n])
			// relies on to take its make path
			return false
		}
		t.truncs[se] = true
		return true
	}
	ret, ok := t.parent[se].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	id, ok := unparen(se.X).(*ast.Ident)
	if !ok {
		return false
	}
	v := t.varOf(id)
	if v == nil || v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
		return false
	}
	if t.isParam(v) || t.isReceiver(v) {
		// a borrowed parameter or receiver keeps GBC's "a sub-slice
		// borrows its slice" (reslice_cap.go)
		if m, ok := t.modes[v]; !ok || m != mOwned {
			return false
		}
	} else if t.subSliceDefinition(v) != nil {
		return false
	}
	t.truncs[se] = true
	return true
}

// genSliceOps writes the planned deletes and inserts and the repaired
// truncations of file f.
func (t *translator) genSliceOps(f *ast.File) {
	used := false
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			op := t.sliceOps[n]
			if op == nil {
				return true
			}
			name := t.slicesName(n.Pos())
			used = true
			call := op.call
			head := unparen(call.Args[0]).(*ast.SliceExpr)
			if !op.insert {
				// append(s[:i], s[j:]...) -> slices.Delete(s, i, j)
				tail := unparen(call.Args[1]).(*ast.SliceExpr)
				t.replaceNode(call.Fun, name+".Delete")
				t.replaceRange(head.X.End(), head.High.Pos(), ", ")
				t.replaceRange(head.High.End(), tail.Low.Pos(), ", ")
				t.replaceRange(tail.Low.End(), call.Rparen, "")
				return true
			}
			// append(s[:i], append([]T{v...}, s[i:]...)...) ->
			// slices.Insert(s, i, v...)
			inner := unparen(call.Args[1]).(*ast.CallExpr)
			lit := unparen(inner.Args[0]).(*ast.CompositeLit)
			t.replaceNode(call.Fun, name+".Insert")
			t.replaceRange(head.X.End(), head.High.Pos(), ", ")
			sep := ", "
			if len(lit.Elts) == 0 {
				sep = ""
			}
			t.replaceRange(head.High.End(), lit.Lbrace+1, sep)
			t.replaceRange(lit.Rbrace, call.Rparen, "")
			// elements written with the type elided ([]T{{...}}) name
			// it: they become arguments
			elt := lit.Type.(*ast.ArrayType).Elt
			for _, el := range lit.Elts {
				cl, ok := el.(*ast.CompositeLit)
				if !ok || cl.Type != nil {
					continue
				}
				if st, ok := elt.(*ast.StarExpr); ok {
					t.wrapNode(cl, "&"+t.srcOf(st.X), "", lvClone)
				} else {
					t.wrapNode(cl, t.srcOf(elt), "", lvClone)
				}
			}
			return true
		case *ast.SliceExpr:
			if !t.truncs[n] {
				return true
			}
			name := t.slicesName(n.Pos())
			used = true
			x := t.srcOf(unparen(n.X))
			if ret, ok := t.parent[n].(*ast.ReturnStmt); ok {
				// return s[:hi] -> s = slices.Delete(s, hi, len(s)); return s
				t.replaceRange(ret.Pos(), n.Pos(), x+" = "+name+".Delete(")
				t.replaceRange(n.X.End(), n.High.Pos(), ", ")
				t.replaceRange(n.High.End(), n.End(), ", len("+x+")); return "+x)
				return true
			}
			t.wrapNode(n, name+".Delete(", "", lvClone)
			t.replaceRange(n.X.End(), n.High.Pos(), ", ")
			t.replaceRange(n.High.End(), n.End(), ", len("+x+"))")
		}
		return true
	})
	if used {
		t.ensureImport(f, "slices")
	}
}

// evidentGrowth reports a re-slice s[:hi] that evidently grows s: hi
// uses cap, or is len(s) plus a positive constant. It keeps GBC's
// rejection (owning elements are never exposed past the length, 0066
// decision 1); other bounds are checked when the truncation runs.
func (t *translator) evidentGrowth(se *ast.SliceExpr) bool {
	usesCap := false
	ast.Inspect(se.High, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if b, ok := t.builtinName(call); ok && b == "cap" {
				usesCap = true
			}
		}
		return !usesCap
	})
	if usesCap {
		return true
	}
	base, c, ok := t.baseOffset(se.High)
	return ok && c > 0 && base == "len("+t.srcOf(unparen(se.X))+")"
}

// deletedNext reports an element s[i] read into a variable by a
// statement (v := s[i], v = s[i]) that the next statement of its block
// deletes (s = append(s[:i], s[i+1:]...), a planned slices.Delete): the
// element is moved out with take (its zero value is what the delete
// destroys), as go-diff's bigpatch := patches[x] (patch.go:459).
func (t *translator) deletedNext(e ast.Expr) bool {
	ix, ok := unparen(e).(*ast.IndexExpr)
	if !ok || !pathExpr(ix.X) {
		return false
	}
	as, ok := t.parent[ix].(*ast.AssignStmt)
	if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 || as.Rhs[0] != ast.Expr(ix) {
		return false
	}
	blk, ok := t.parent[as].(*ast.BlockStmt)
	if !ok {
		return false
	}
	for k, st := range blk.List {
		if st != ast.Stmt(as) || k+1 >= len(blk.List) {
			continue
		}
		del, ok := blk.List[k+1].(*ast.AssignStmt)
		op := t.sliceOps[del]
		if !ok || op == nil || op.insert || t.srcOf(unparen(del.Lhs[0])) != t.srcOf(unparen(ix.X)) {
			return false
		}
		head := unparen(op.call.Args[0]).(*ast.SliceExpr)
		tail := unparen(op.call.Args[1]).(*ast.SliceExpr)
		bi, ci, ok1 := t.baseOffset(ix.Index)
		bh, ch, ok2 := t.baseOffset(head.High)
		bt, ct, ok3 := t.baseOffset(tail.Low)
		return ok1 && ok2 && ok3 && bi == bh && bh == bt && ci == ch && ct == ch+1
	}
	return false
}
