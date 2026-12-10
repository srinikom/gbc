package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"sort"
)

// An owned slice variable assigned a view of itself (docs/design/0072-
// translator-corpus-gaps-4.md decision 8): x = x[a:b] that is not an
// in-place resize or exact copy, or "x, y = f(x, y)" whose results
// borrow their arguments (levenshtein's trimLongestCommonSuffix, tlog's
// subTreeHash). The variable is split: the owned value keeps a hidden
// name that lives to the end of x's scope, and x is a view of it from
// that assignment on:
//
//	s1 := []rune(a)                  _s1 := []rune(a)
//	s1, s2 = trim(s1, s2)       ->   s1, s2 := trim(_s1, _s2)
//
// Only when the assignment is a statement of the block that declares x,
// no function literal uses x, and x's address is not taken; every other
// variable the assignment sets is blank, declared in that block too, or
// split with it (so := declares nothing else). The GBC checker verifies
// the borrow: returning, storing or appending to x afterwards (it needs
// the owner) stays an error.

// assignViewRe: GBC's error for a view assigned to an owned slice.
var assignViewRe = regexp.MustCompile(`^cannot assign (mut)?view\[.*\] to \[\]`)

// ownerSplitRepair splits the variable a diagnostic at pos is about.
func (t *translator) ownerSplitRepair(pos token.Pos, msg string) bool {
	var as *ast.AssignStmt
	var v *types.Var
	switch {
	case assignViewRe.MatchString(msg):
		id := t.identAt(pos)
		if id == nil {
			return false
		}
		as, _ = t.parent[id].(*ast.AssignStmt)
		v, _ = t.info.Uses[id].(*types.Var)
	case viewRe.MatchString(msg):
		se := t.sliceExprAt(pos)
		if se == nil || !t.selfReslice(se) {
			return false
		}
		st, ok := t.typeOf(se).Underlying().(*types.Slice)
		if !ok || t.exactClone(st.Elem()) || t.resizeForm(se) && isCopy(st.Elem()) {
			return false // copied or resized (repair's viewRe case)
		}
		if t.truncRepair(se) {
			return true // truncated in place (sliceops.go, 0072 decision 12)
		}
		as, _ = t.parent[se].(*ast.AssignStmt)
		v = t.varOf(se.X)
	}
	if as == nil || v == nil || !t.canSplit(v, as) {
		return false
	}
	if prev := t.ownerSplits[v]; prev != nil && prev.Pos() <= as.Pos() {
		return false
	}
	// the other variables the assignment sets
	for _, l := range as.Lhs {
		id, ok := unparen(l).(*ast.Ident)
		if !ok {
			return false // a field or element: := cannot declare it
		}
		if isBlank(id) || t.info.Defs[id] != nil {
			continue
		}
		w, _ := t.info.Uses[id].(*types.Var)
		if w == nil || w.Parent() != v.Parent() {
			return false
		}
	}
	t.ownerSplits[v] = as
	return true
}

// identAt returns the identifier starting at pos.
func (t *translator) identAt(pos token.Pos) *ast.Ident {
	var found *ast.Ident
	for _, f := range t.files {
		if f.Pos() > pos || pos > f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if found != nil || n == nil || pos < n.Pos() || pos >= n.End() {
				return false
			}
			if id, ok := n.(*ast.Ident); ok && id.Pos() == pos {
				found = id
			}
			return true
		})
	}
	return found
}

// canSplit: v is a local slice variable declared, with a value, by a
// statement of the block as is a statement of, before it; no function
// literal uses v and its address is not taken.
func (t *translator) canSplit(v *types.Var, as *ast.AssignStmt) bool {
	if _, ok := v.Type().Underlying().(*types.Slice); !ok || t.isParam(v) || t.global(v) {
		return false
	}
	def := t.defIdent(v)
	if def == nil {
		return false
	}
	var decl ast.Node
	switch p := t.parent[def].(type) {
	case *ast.AssignStmt:
		if p.Tok != token.DEFINE {
			return false
		}
		decl = p
	case *ast.ValueSpec:
		if len(p.Values) == 0 {
			return false
		}
		decl = t.parent[t.parent[p]] // ValueSpec -> GenDecl -> DeclStmt
	default:
		return false
	}
	block := t.parent[as]
	switch block.(type) {
	case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
	default:
		return false
	}
	if t.parent[decl] != block || decl.Pos() >= as.Pos() {
		return false
	}
	unit := t.enclosingUnit(as)
	for _, u := range t.uses[v] {
		if t.enclosingUnit(u) != unit || t.isAddrOf(u) {
			return false
		}
	}
	return true
}

// defIdent is the identifier declaring v.
func (t *translator) defIdent(v *types.Var) *ast.Ident {
	for _, f := range t.files {
		if f.Pos() > v.Pos() || v.Pos() > f.End() {
			continue
		}
		var found *ast.Ident
		ast.Inspect(f, func(n ast.Node) bool {
			if found != nil || n == nil || v.Pos() < n.Pos() || v.Pos() >= n.End() {
				return false
			}
			if id, ok := n.(*ast.Ident); ok && t.info.Defs[id] == types.Object(v) {
				found = id
			}
			return true
		})
		return found
	}
	return nil
}

// genOwnerSplits renames each split variable's owner: its declaration
// and its uses before the split, and the split's own right-hand side;
// the split assignment declares the view (=  becomes :=).
func (t *translator) genOwnerSplits(f *ast.File) {
	var vs []*types.Var
	for v := range t.ownerSplits {
		if f.Pos() <= v.Pos() && v.Pos() < f.End() {
			vs = append(vs, v)
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Pos() < vs[j].Pos() })
	defined := map[*ast.AssignStmt]bool{}
	for _, v := range vs {
		as := t.ownerSplits[v]
		own := t.freshName(as, v.Name())
		t.replaceNode(t.defIdent(v), own)
		for _, u := range t.uses[v] {
			inRhs := len(as.Rhs) > 0 && as.Rhs[0].Pos() <= u.Pos() && u.Pos() < as.Rhs[len(as.Rhs)-1].End()
			if u.Pos() < as.Pos() || inRhs {
				t.replaceNode(u, own)
			}
		}
		if as.Tok == token.ASSIGN && !defined[as] {
			defined[as] = true
			t.replaceRange(as.TokPos, as.TokPos+1, ":=")
		}
	}
}
