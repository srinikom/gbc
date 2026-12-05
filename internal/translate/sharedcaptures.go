package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Shared captures (M56, docs/design/0046-shared-captures.md).
//
// A Copy local that the capture-copy rule (capturecopy.go) would reject,
//
//	n := 0
//	inc := func() { n++ }       // an owning closure
//	get := func() int { return n }
//	return inc, get
//
// is shared instead when it is an integer or bool (decision 1): it
// becomes arc[atomic.T], every function literal that copies its
// captures (an owning closure, a goroutine literal) gets a clone of the
// handle declared just before the statement creating it, and every use
// becomes an atomic operation on the handle in scope (genAtomicUse):
//
//	n := arc(_new_atomic_Int64(int64(int(0))))
//	_n := clone(n)
//	inc := &func() { _n.Add(1) }
//	_n2 := clone(n)
//	get := &func() int { return int(_n2.Load()) }
//
// The handle is Send and Sync, and the GBC checker verifies it wherever
// it goes; nothing is trusted here.

// sharedCap is a captured local shared through an arc handle.
type sharedCap struct {
	v    *types.Var
	ap   *atomicPlan
	decl ast.Node       // *ast.AssignStmt or *ast.ValueSpec
	lits []*ast.FuncLit // the copying literals that use v, in source order
}

// planSharedCaptures decides, for each variable the capture-copy rule
// rejects (in source order), whether it is shared, and reports the
// rejections of the others.
func (t *translator) planSharedCaptures(order []*types.Var) {
	t.sharedCaps = map[*types.Var]*sharedCap{}
	t.sharedCapOrder = nil
	for _, v := range order {
		ap := atomicFor(v)
		if ap == nil {
			for _, r := range t.capRejects[v] {
				t.errorf(r.pos, "%s", r.msg)
			}
			continue
		}
		sc, bad := t.planSharedCap(v, ap)
		if bad {
			continue
		}
		t.sharedCaps[v] = sc
		t.sharedCapOrder = append(t.sharedCapOrder, v)
	}
}

// planSharedCap checks that v can be shared and finds its declaration and
// the copying literals that use it; it reports what prevents sharing.
func (t *translator) planSharedCap(v *types.Var, ap *atomicPlan) (*sharedCap, bool) {
	const why = "%s is captured by a function literal that outlives its statement and changed while other code uses it; GBC shares it as arc[%s], but %s"
	node, _, _ := t.declOf(v)
	ok := false
	switch d := node.(type) {
	case *ast.AssignStmt:
		ok = len(d.Lhs) == 1
	case *ast.ValueSpec:
		ok = len(d.Names) == 1
	}
	if ok {
		// a local: declared in a function body
		ok = false
		for n := t.parent[node]; n != nil; n = t.parent[n] {
			if _, ok2 := n.(*ast.BlockStmt); ok2 {
				ok = true
				break
			}
		}
	}
	if !ok {
		t.errorf(t.capRejects[v][0].pos, why, v.Name(), ap.typ, "only a local declared on its own ("+v.Name()+" := ... or var "+v.Name()+" T) can be shared: declare one and use it instead")
		return nil, true
	}
	sc := &sharedCap{v: v, ap: ap, decl: node}
	bad := false
	seen := map[*ast.FuncLit]bool{}
	for _, id := range t.uses[v] {
		if msg := t.sharedCapUseProblem(id); msg != "" {
			t.errorf(id.Pos(), why, v.Name(), ap.typ, msg)
			bad = true
			continue
		}
		for _, lit := range t.copyingLits(id, node) {
			if seen[lit] {
				continue
			}
			seen[lit] = true
			if !t.escapingLit(lit) && !t.goLit(lit) {
				t.errorf(id.Pos(), why, v.Name(), ap.typ, "a returned iterator keeps copies of what it captures and cannot hold the handle: return a closure or pass the iterator what it needs")
				bad = true
				continue
			}
			sc.lits = append(sc.lits, lit)
		}
	}
	sortByPos(sc.lits)
	return sc, bad
}

func sortByPos(lits []*ast.FuncLit) {
	for i := 1; i < len(lits); i++ {
		for j := i; j > 0 && lits[j].Pos() < lits[j-1].Pos(); j-- {
			lits[j], lits[j-1] = lits[j-1], lits[j]
		}
	}
}

// goLit reports whether lit is started by a go statement: go func(){...}().
func (t *translator) goLit(lit *ast.FuncLit) bool {
	call, ok := t.parent[lit].(*ast.CallExpr)
	if !ok || unparen(call.Fun) != ast.Expr(lit) {
		return false
	}
	_, ok = t.parent[call].(*ast.GoStmt)
	return ok
}

// copyingLits returns the function literals around n that copy their
// captures and do not contain decl, innermost first.
func (t *translator) copyingLits(n ast.Node, decl ast.Node) []*ast.FuncLit {
	var out []*ast.FuncLit
	for p := t.parent[n]; p != nil; p = t.parent[p] {
		switch l := p.(type) {
		case *ast.FuncLit:
			if l.Pos() <= decl.Pos() && decl.End() <= l.End() {
				return out
			}
			if t.copiesCaptures(l) {
				out = append(out, l)
			}
		case *ast.FuncDecl:
			return out
		}
	}
	return out
}

// sharedCapUseProblem says why a use of a shared capture cannot be
// rewritten as an atomic operation ("" when it can).
func (t *translator) sharedCapUseProblem(id *ast.Ident) string {
	var n ast.Node = id
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	switch p := t.parent[n].(type) {
	case *ast.UnaryExpr:
		if p.Op == token.AND {
			return "its address is taken here (a pointer would bypass the atomic): pass or store the value instead"
		}
	case *ast.AssignStmt:
		for _, l := range p.Lhs {
			if l != n {
				continue
			}
			if len(p.Lhs) != 1 {
				return "it is assigned together with other values here: assign it in a statement of its own"
			}
			if _, ok := t.parent[p].(*ast.CommClause); ok {
				return "it is assigned in a select case here: receive into another variable and assign it in the case body"
			}
		}
	case *ast.RangeStmt:
		if p.Key == n || p.Value == n {
			return "it is a range clause's variable here: range into another variable and assign it in the loop body"
		}
	}
	return ""
}

// genSharedCaptures rewrites the shared captures declared in one file.
func (t *translator) genSharedCaptures(f *ast.File) {
	fi := t.fileIndex(f.Pos())
	used := false
	for _, v := range t.sharedCapOrder {
		if t.fileIndex(v.Pos()) != fi {
			continue
		}
		used = true
		sc := t.sharedCaps[v]
		ap := sc.ap
		helper := t.atomicHelper(ap)
		ty := t.gbcType(v.Type())
		pre, post := "arc("+helper+"("+ty+"(", ")))"
		if ap.sconv != "" {
			pre, post = "arc("+helper+"("+ap.sconv+"("+ty+"(", "))))"
		}
		switch d := sc.decl.(type) {
		case *ast.AssignStmt:
			t.wrapNode(d.Rhs[0], pre, post, lvClone+2)
		case *ast.ValueSpec:
			if len(d.Values) == 0 {
				zero := "0"
				if ap.typ == "atomic.Bool" {
					zero = "false"
				}
				t.replaceRange(d.Names[0].End(), d.End(), " = "+pre+zero+post)
			} else {
				t.replaceRange(d.Names[0].End(), d.Values[0].Pos(), " = ")
				t.wrapNode(d.Values[0], pre, post, lvClone+2)
			}
		}
		handles := map[*ast.FuncLit]string{}
		handle := func(n ast.Node) string {
			for _, l := range t.copyingLits(n, sc.decl) {
				if h, ok := handles[l]; ok {
					return h
				}
			}
			return v.Name()
		}
		for _, lit := range sc.lits {
			src := handle(lit)
			h := t.freshName(lit, v.Name())
			st, ok := t.hoistPoint(lit)
			if !ok {
				t.errorf(lit.Pos(), "%s is shared with this function literal (arc[%s]), which needs a handle of its own declared before it: write the literal in a statement of its own", v.Name(), ap.typ)
				continue
			}
			t.insertAt(st.Pos(), h+" := clone("+src+"); ")
			handles[lit] = h
		}
		for _, id := range t.uses[v] {
			t.genAtomicUse(ap, id, handle(id))
		}
	}
	if used {
		t.ensureImport(f, "sync/atomic")
	}
}
