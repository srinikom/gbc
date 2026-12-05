package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Handles of //gbc:shared sync pointers captured by owning closures (M56
// T3, docs/design/0046-shared-captures.md decision 7). A pointer to a
// //gbc:shared sync type is an arc[mutex[T]] handle; an owning closure
// moves what it captures, so
//
//	c := &Counter{}
//	inc := func() { c.n++ } // stored below: an owning closure
//	get := func() int { return c.n }
//	fs := []func(){inc}
//
// used to move c into inc, and the repair of the later use cloned the
// guard of inc's statement ("cannot clone value of type guard[Counter]").
// Like a shared capture (sharedcaptures.go), the closure gets a handle
// of its own, declared before the statement that creates it:
//
//	_c := clone(c)
//	inc := &func() { _r := _c.LockChecked(); _r.n++; _r.Unlock() }
//
// Goroutine literals keep the go statement's clones (goClones).

// syncCap is a //gbc:shared sync pointer variable captured by owning
// closures and used again after them.
type syncCap struct {
	v    *types.Var
	lits []*ast.FuncLit // the owning closures needing a handle, in source order
}

// planSyncCaptures finds the owning closures that capture a local
// //gbc:shared sync pointer used again after them.
func (t *translator) planSyncCaptures() {
	t.syncCaps = nil
	byVar := map[*types.Var]*syncCap{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok || !t.escapingLit(lit) {
				return true
			}
			seen := map[*types.Var]bool{}
			ast.Inspect(lit.Body, func(m ast.Node) bool {
				id, ok := m.(*ast.Ident)
				if !ok {
					return true
				}
				v, _ := t.info.Uses[id].(*types.Var)
				if v == nil || seen[v] || v.IsField() || t.global(v) || !t.syncElem(v.Type()) || containsPos(lit, v.Pos()) {
					return true
				}
				seen[v] = true
				if !t.usedAfterLit(v, lit) {
					return true
				}
				sc := byVar[v]
				if sc == nil {
					sc = &syncCap{v: v}
					byVar[v] = sc
					t.syncCaps = append(t.syncCaps, sc)
				}
				sc.lits = append(sc.lits, lit)
				return true
			})
			return true
		})
	}
	sort.SliceStable(t.syncCaps, func(i, j int) bool { return t.syncCaps[i].v.Pos() < t.syncCaps[j].v.Pos() })
}

func containsPos(n ast.Node, p token.Pos) bool { return n.Pos() <= p && p < n.End() }

// usedAfterLit reports whether v is used after the closure lit takes it:
// later in the source outside lit, in another function literal, or at
// all when lit is created in a loop or function literal around which v
// is declared (the next closure needs it again).
func (t *translator) usedAfterLit(v *types.Var, lit *ast.FuncLit) bool {
	for n := t.parent[lit]; n != nil; n = t.parent[n] {
		if _, ok := n.(*ast.FuncDecl); ok {
			break
		}
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.FuncLit:
			if !containsPos(n, v.Pos()) {
				return true
			}
		}
	}
	for _, id := range t.uses[v] {
		if containsPos(lit, id.Pos()) {
			continue
		}
		if id.Pos() >= lit.End() || t.inOtherLit(id, lit) {
			return true
		}
	}
	return false
}

// genSyncCaptures declares the closures' handles in one file and
// records the renamed uses (t.capRename: rc.go names the guards after
// them, genCapRenames renames the other uses).
func (t *translator) genSyncCaptures(f *ast.File) {
	t.capRename = map[*ast.Ident]string{}
	fi := t.fileIndex(f.Pos())
	for _, sc := range t.syncCaps {
		if t.fileIndex(sc.v.Pos()) != fi {
			continue
		}
		handles := map[*ast.FuncLit]string{}
		handle := func(n ast.Node) string {
			for p := t.parent[n]; p != nil; p = t.parent[p] {
				if l, ok := p.(*ast.FuncLit); ok {
					if h, ok := handles[l]; ok {
						return h
					}
				}
			}
			return sc.v.Name()
		}
		for _, lit := range sc.lits {
			src := handle(lit)
			st, ok := t.hoistPoint(lit)
			if !ok {
				t.errorf(lit.Pos(), "%s is captured by this closure, which needs a handle of its own declared before it: write the function literal in a statement of its own", sc.v.Name())
				continue
			}
			h := t.freshName(lit, sc.v.Name())
			t.insertAt(st.Pos(), h+" := clone("+src+"); ")
			handles[lit] = h
		}
		for _, id := range t.uses[sc.v] {
			if h := handle(id); h != sc.v.Name() {
				t.capRename[id] = h
			}
		}
	}
}

// genCapRenames renames the uses genSyncCaptures recorded that no other
// rewrite replaced.
func (t *translator) genCapRenames(f *ast.File) {
	fi := t.fileIndex(f.Pos())
	var ids []*ast.Ident
	for id := range t.capRename {
		if t.fileIndex(id.Pos()) == fi && !t.handled[id] {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].Pos() < ids[j].Pos() })
	for _, id := range ids {
		t.replaceNode(id, t.capRename[id])
		t.handled[id] = true
	}
}

// rcRoot is the text naming the handle x in rc.go's rewrites: a renamed
// capture's handle, or x itself.
func (t *translator) rcRoot(x ast.Expr) string {
	if id, ok := unparen(x).(*ast.Ident); ok {
		if h, ok := t.capRename[id]; ok {
			return h
		}
	}
	return t.srcOf(x)
}
