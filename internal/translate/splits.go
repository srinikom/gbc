package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
)

// Mutable sub-slices and split (M53 T2, proposal P2;
// docs/design/0040-go-source-mode.md "Split inference"). A local variable
// defined by a sub-slice (lo := xs[a:b]) is a shared view in GBC; when
// the program writes through it (lo[0] = v, or passes it where a
// mutview is expected), the definition becomes mut(xs[a:b]). Two
// adjacent halves defined by one statement and both written,
//
//	lo, hi := xs[:i], xs[i:]
//
// become one split, the only way GBC lets both halves be live while one
// of them is written (0008); one written half is enough:
//
//	lo, hi := split(mut(xs[:]), i)
//
// The bound i must not read xs (constants, variables, arithmetic, len of
// another variable), since split's arguments are evaluated while xs is
// mutably borrowed; other pairs keep two mutable borrows and GBC reports
// the conflict.

var sharedViewRe = regexp.MustCompile(`(\w+) is a shared view|^cannot use (?:shared view )?(\w+) (?:\(type view\[[^]]*\]\) )?as (?:type )?mutview\[|^cannot copy into shared view (\w+);`)

// mutSubRepair handles "cannot assign to lo[_]: lo is a shared view",
// "cannot borrow elements of lo as mutable: lo is a shared view" and
// "cannot copy into shared view lo" for lo
// a local variable defined once by a sub-slice.
func (t *translator) mutSubRepair(pos token.Pos, msg string) bool {
	m := sharedViewRe.FindStringSubmatch(msg)
	if m == nil {
		return false
	}
	name := m[1]
	if name == "" {
		name = m[2]
	}
	if name == "" {
		name = m[3] // copy(lo, src)
	}
	v := t.localNamed(pos, name)
	if v == nil {
		return false
	}
	se := t.subSliceDef(v)
	if se == nil || t.mutSubs[se] {
		return false
	}
	t.mutSubs[se] = true
	return true
}

// localNamed returns the variable named name used in the statement at
// pos.
func (t *translator) localNamed(pos token.Pos, name string) *types.Var {
	fi := t.fileIndex(pos)
	if fi < 0 {
		return nil
	}
	var stmt ast.Stmt
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if n == nil || !(n.Pos() <= pos && pos < n.End()) {
			return false
		}
		if s, ok := n.(ast.Stmt); ok {
			if _, blk := s.(*ast.BlockStmt); !blk {
				stmt = s
			}
		}
		return true
	})
	if stmt == nil {
		return nil
	}
	var v *types.Var
	ast.Inspect(stmt, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name && v == nil {
			v, _ = t.info.Uses[id].(*types.Var)
		}
		return v == nil
	})
	return v
}

// subSliceDef returns the sub-slice that defines the local variable v
// (v := s[a:b], possibly one of several names), if v is never assigned
// again.
func (t *translator) subSliceDef(v *types.Var) *ast.SliceExpr {
	se := t.subSliceDefinition(v)
	if se == nil {
		return nil
	}
	for _, u := range t.uses[v] {
		if as, ok := t.parent[u].(*ast.AssignStmt); ok {
			for _, l := range as.Lhs {
				if l == ast.Expr(u) {
					return nil // reassigned
				}
			}
		}
	}
	return se
}

// subSliceDefinition is the sub-slice that defines local v (v :=
// s[a:b]), whether or not v is assigned again.
func (t *translator) subSliceDefinition(v *types.Var) *ast.SliceExpr {
	if v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
		return nil
	}
	var se *ast.SliceExpr
	for id, obj := range t.info.Defs {
		if obj != v {
			continue
		}
		as, ok := t.parent[id].(*ast.AssignStmt)
		if !ok || as.Tok != token.DEFINE || len(as.Lhs) != len(as.Rhs) {
			return nil
		}
		for i, l := range as.Lhs {
			if l == ast.Expr(id) {
				se, _ = unparen(as.Rhs[i]).(*ast.SliceExpr)
			}
		}
	}
	if se == nil || se.Slice3 {
		return nil
	}
	if _, ok := t.typeOf(se.X).Underlying().(*types.Slice); !ok {
		if _, ok := t.typeOf(se.X).Underlying().(*types.Array); !ok {
			return nil
		}
	}
	return se
}

// planWrittenSubs marks the sub-slices whose elements are written in
// place (xs[a:b][i] = v, xs[a:b][i]++, &xs[a:b][i], xs[a:b][i].f = v):
// the temporary view becomes mut(xs[a:b]) (M68 T9: the offset fields'
// views, offsetfields.go, are written this way).
func (t *translator) planWrittenSubs() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			ie, ok := n.(*ast.IndexExpr)
			if !ok {
				return true
			}
			se, ok := unparen(ie.X).(*ast.SliceExpr)
			if !ok || se.Slice3 {
				return true
			}
			switch t.typeOf(se.X).Underlying().(type) {
			case *types.Slice, *types.Array, *types.Pointer:
			default:
				return true // a string
			}
			if t.writtenPlace(ie) {
				t.mutSubs[se] = true
			}
			return true
		})
	}
}

// writtenPlace reports whether the place e (an element, a field of one)
// is assigned, incremented or borrowed with &.
func (t *translator) writtenPlace(e ast.Expr) bool {
	var n ast.Node = e
	for {
		p := t.parent[n]
		switch p := p.(type) {
		case *ast.ParenExpr:
			n = p
			continue
		case *ast.SelectorExpr:
			if sel := t.info.Selections[p]; p.X == n && sel != nil && sel.Kind() == types.FieldVal {
				if _, ptr := t.typeOf(p.X).Underlying().(*types.Pointer); !ptr {
					n = p // a field of the element
					continue
				}
			}
			return false
		case *ast.IndexExpr:
			if _, arr := t.typeOf(p.X).Underlying().(*types.Array); p.X == n && arr {
				n = p // an element of an array element
				continue
			}
			return false
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l == n {
					return true
				}
			}
			return false
		case *ast.IncDecStmt:
			return p.X == n
		case *ast.UnaryExpr:
			return p.Op == token.AND
		}
		return false
	}
}

// genMutSubs writes the mutable sub-slices of file f: a split for a
// pair of adjacent halves, mut(...) otherwise.
func (t *translator) genMutSubs(f *ast.File) {
	done := map[*ast.SliceExpr]bool{}
	for _, se := range sortedByPos(t.mutSubs) {
		if t.fileIndex(se.Pos()) != t.fileIndex(f.Pos()) || done[se] {
			continue
		}
		if as, ok := t.parent[se].(*ast.AssignStmt); ok && len(as.Rhs) == 2 {
			a, _ := unparen(as.Rhs[0]).(*ast.SliceExpr)
			b, _ := unparen(as.Rhs[1]).(*ast.SliceExpr)
			if a != nil && b != nil && (t.mutSubs[a] || t.mutSubs[b]) {
				if call := t.splitOf(as, a, b); call != "" {
					t.replaceRange(as.Rhs[0].Pos(), as.Rhs[1].End(), call)
					done[a], done[b] = true, true
					continue
				}
			}
		}
		t.wrapNode(se, "mut(", ")", lvAdapt)
	}
}

// splitOf returns "split(mut(s[A:B]), mid)" for a = s[A:i] and
// b = s[i:B] in statement as, or "" when they are not adjacent halves
// or a bound has side effects. A mid that reads s (len(s)/2) is
// evaluated into a fresh variable before the statement.
func (t *translator) splitOf(as *ast.AssignStmt, a, b *ast.SliceExpr) string {
	base := t.srcOf(a.X)
	if base != t.srcOf(b.X) || a.High == nil || b.Low == nil || t.srcOf(a.High) != t.srcOf(b.Low) {
		return ""
	}
	switch x := unparen(a.X).(type) {
	case *ast.Ident:
	case *ast.SelectorExpr:
		if _, ok := x.X.(*ast.Ident); !ok {
			return ""
		}
	default:
		return ""
	}
	for _, e := range []ast.Expr{a.Low, a.High, b.High} {
		if e != nil && !t.splitBound(e, "") {
			return "" // side effects
		}
	}
	lo, hi, mid := "", "", t.srcOf(a.High)
	if a.Low != nil {
		lo = t.srcOf(a.Low)
		mid = "(" + mid + ") - (" + lo + ")"
	}
	if !t.splitBound(a.High, base) || a.Low != nil && !t.splitBound(a.Low, base) {
		// mid reads s: evaluate it before s is borrowed
		if _, ok := t.parent[as].(*ast.BlockStmt); !ok {
			return ""
		}
		name := t.freshName(as, "mid")
		t.insertAt(as.Pos(), name+" := "+mid+"; ")
		mid = name
	}
	if b.High != nil {
		hi = t.srcOf(b.High)
	}
	return "split(mut(" + base + "[" + lo + ":" + hi + "]), " + mid + ")"
}

// splitBound: e has no side effects and does not read the sliced value
// base ("" for any): constants, variables, arithmetic, and len or cap of
// a variable (0008: split's arguments are evaluated while base is
// mutably borrowed).
func (t *translator) splitBound(e ast.Expr, base string) bool {
	if tv, ok := t.info.Types[e]; ok && tv.Value != nil {
		return true
	}
	switch x := unparen(e).(type) {
	case *ast.Ident:
		return x.Name != base && t.varOf(x) != nil
	case *ast.BinaryExpr:
		return t.splitBound(x.X, base) && t.splitBound(x.Y, base)
	case *ast.UnaryExpr:
		return x.Op == token.SUB && t.splitBound(x.X, base)
	case *ast.CallExpr:
		if b, ok := t.builtinName(x); ok && (b == "len" || b == "cap") && len(x.Args) == 1 {
			id, ok := unparen(x.Args[0]).(*ast.Ident)
			return ok && id.Name != base
		}
	}
	return false
}

// subSliceEffect: the effect on a slice variable of being sliced into
// one of several variables (lo, hi := v[:i], v[i:]) or aliased whole
// (rest := out): mutable when the variable it defines is written
// through and only narrowed (v = v[a:b], v = tail), so v becomes a
// mutview and the definition mut(...) or a split.
func (t *translator) subSliceEffect(p *ast.AssignStmt, n ast.Node, proj bool) (effect, bool) {
	if p.Tok != token.DEFINE || len(p.Lhs) != len(p.Rhs) {
		return 0, false
	}
	if _, ok := t.typeOf(n.(ast.Expr)).Underlying().(*types.Slice); !ok {
		return 0, false
	}
	for i, r := range p.Rhs {
		if r != n {
			continue
		}
		if proj && len(p.Rhs) == 1 {
			return 0, false // v := x[a:b] alone: the existing rule
		}
		id, ok := p.Lhs[i].(*ast.Ident)
		if !ok {
			return 0, false
		}
		if v, _ := t.info.Defs[id].(*types.Var); v != nil && t.writtenView(v) {
			return effMut, true
		}
	}
	return 0, false
}

// writtenView: v (a slice variable) is written through and otherwise
// only read, narrowed in place, or sliced into variables of the same
// kind.
func (t *translator) writtenView(v *types.Var) bool {
	if t.inMut == nil {
		t.inMut = map[*types.Var]bool{}
	}
	if t.inMut[v] {
		return false
	}
	t.inMut[v] = true
	defer delete(t.inMut, v)
	e := t.effects(v)
	return e&effMut != 0 && e&(effEscape|effReassign|effLocal) == 0
}

// derivedSub: e is a local variable defined by a sub-slice of v, or of
// a variable so derived from v (rest := hi[:n-2]; hi := v[1:]).
func (t *translator) derivedSub(e ast.Expr, v *types.Var, depth int) bool {
	w := t.varOf(e)
	if v == nil || w == nil || depth > 4 {
		return false
	}
	se := t.subSliceDef(w)
	if se == nil {
		return false
	}
	if x := t.varOf(se.X); x == v || t.derivedSub(se.X, v, depth+1) {
		return true
	}
	return false
}
