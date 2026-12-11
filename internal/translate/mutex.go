package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// The sync.Mutex pattern (docs/design/0016-translator.md): a Go mutex
// sits next to the data it protects; GBC's mutex[T] owns it. The
// translator finds the lock regions of each mutex (Lock ... Unlock in one
// block, or Lock; defer Unlock), takes the variables (or struct fields)
// written inside them as the guarded data, moves that data into the
// mutex and rewrites accesses to go through the guard.

const (
	muLocal = iota
	muGlobal
	muField
)

type mutexPlan struct {
	kind     int
	mu       *types.Var // the mutex variable or field
	rw       bool
	strct    *types.TypeName // muField: the struct holding mu
	declared bool            // muField: guarded fields from //gbc:guards
	unlocked bool            // muField: a //gbc:guards mutex never locked
	hook     bool            // a variable's own lock (hooks.go); mu is a stand-in
	fnHook   bool            // hook: a function hook, mutex[*func(...)] (hooks.go)
	guarded  []*types.Var
	gset     map[*types.Var]bool
	tname    string // struct type holding the guarded data ("" for one variable)
	regions  []*muRegion
}

type muRegion struct {
	plan     *mutexPlan
	recv     string // muField: source of X in X.mu.Lock()
	lock     *ast.ExprStmt
	unlock   ast.Stmt
	deferred bool
	from, to token.Pos
	guard    string
	read     bool       // RLock
	early    []ast.Stmt // Unlocks in nested blocks of the region
	// helper: the body of a //gbc:locked method, which runs with its
	// caller's lock (locked.go, 0047 decision 5); lock and unlock are nil
	helper *ast.FuncDecl
}

func isSyncType(ty types.Type, names ...string) bool {
	n, ok := ty.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "sync" {
		return false
	}
	for _, s := range names {
		if n.Obj().Name() == s {
			return true
		}
	}
	return false
}

// muCall decodes "X.Lock()" style statements: the mutex object, the
// receiver source (fields) and the method name.
func (t *translator) muCall(s ast.Stmt) (*types.Var, string, string, bool) {
	var call *ast.CallExpr
	deferred := false
	switch s := s.(type) {
	case *ast.ExprStmt:
		call, _ = s.X.(*ast.CallExpr)
	case *ast.DeferStmt:
		call, deferred = s.Call, true
	}
	if call == nil || len(call.Args) != 0 {
		return nil, "", "", false
	}
	se, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil, "", "", false
	}
	switch se.Sel.Name {
	case "Lock", "Unlock", "RLock", "RUnlock":
	default:
		return nil, "", "", false
	}
	if !isSyncType(t.typeOf(se.X), "Mutex", "RWMutex") {
		return nil, "", "", false
	}
	switch x := unparen(se.X).(type) {
	case *ast.Ident:
		v, _ := t.info.Uses[x].(*types.Var)
		return v, "", se.Sel.Name, deferred
	case *ast.SelectorExpr:
		if sel := t.info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal {
			v, _ := sel.Obj().(*types.Var)
			return v, t.srcOf(x.X), se.Sel.Name, deferred
		}
	}
	return nil, "", "", false
}

// planMutexes finds every mutex and its regions and guarded data.
func (t *translator) planMutexes() {
	t.mutexes = map[*types.Var]*mutexPlan{}
	t.guardedBy = map[*types.Var]*mutexPlan{}
	t.muRegions = map[*ast.ExprStmt]*muRegion{}
	t.muStmts = map[ast.Stmt]bool{}
	var order []*mutexPlan
	paired := map[ast.Stmt]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			var list []ast.Stmt
			var end token.Pos
			switch b := n.(type) {
			case *ast.BlockStmt:
				list, end = b.List, b.Rbrace
			case *ast.CaseClause:
				list, end = b.Body, b.End()
			case *ast.CommClause:
				list, end = b.Body, b.End()
			default:
				return true
			}
			for i, s := range list {
				mu, recv, name, deferred := t.muCall(s)
				if mu == nil || deferred || (name != "Lock" && name != "RLock") {
					continue
				}
				p := t.mutexes[mu]
				if p == nil {
					p = &mutexPlan{mu: mu, gset: map[*types.Var]bool{}}
					p.rw = isSyncType(mu.Type(), "RWMutex")
					switch {
					case mu.IsField():
						p.kind = muField
					case t.global(mu):
						p.kind = muGlobal
					default:
						p.kind = muLocal
					}
					t.mutexes[mu] = p
					order = append(order, p)
				}
				r := &muRegion{plan: p, recv: recv, lock: s.(*ast.ExprStmt), read: name == "RLock"}
				want := "Unlock"
				if r.read {
					want = "RUnlock"
				}
				// defer m.Unlock() immediately followed by m.Lock() is the
				// region m.Lock(); defer m.Unlock() (0074 decision 1)
				if i > 0 && !paired[list[i-1]] {
					if mu0, recv0, name0, def0 := t.muCall(list[i-1]); mu0 == mu && recv0 == recv && name0 == want && def0 {
						r.unlock, r.deferred = list[i-1], true
						paired[list[i-1]] = true
						r.from, r.to = s.End(), end
						if !t.isFuncBody(n) {
							m := t.srcOf(list[i-1].(*ast.DeferStmt).Call.Fun.(*ast.SelectorExpr).X)
							t.errorf(list[i-1].Pos(), "defer %s.%s() in a nested block holds %s until the function returns in Go, but GBC's lock ends with the block: lock in the function's top-level block, or call %s.%s() at the end of this block", m, want, m, m, want)
						}
					}
				}
				for j := i + 1; r.unlock == nil && j < len(list); j++ {
					mu2, recv2, name2, def2 := t.muCall(list[j])
					if mu2 != mu || recv2 != recv {
						continue
					}
					if name2 == want {
						r.unlock, r.deferred = list[j], def2
						paired[list[j]] = true
						if def2 {
							r.from, r.to = list[j].End(), end
							if !t.isFuncBody(n) {
								// Go unlocks when the function returns,
								// GBC's guard when its block ends (0047
								// decision 7)
								m := t.srcOf(list[j].(*ast.DeferStmt).Call.Fun.(*ast.SelectorExpr).X)
								t.errorf(list[j].Pos(), "defer %s.%s() in a nested block holds %s until the function returns in Go, but GBC's lock ends with the block: lock in the function's top-level block, or call %s.%s() at the end of this block", m, want, m, m, want)
							}
						} else {
							r.from, r.to = s.End(), list[j].Pos()
						}
						break
					}
					if name2 == "Lock" || name2 == "RLock" {
						break
					}
				}
				if r.unlock == nil {
					t.errorf(s.Pos(), "%s.%s() without a matching %s in the same block: GBC unlocks when the guard returned by Lock goes out of scope", t.srcOf(s.(*ast.ExprStmt).X.(*ast.CallExpr).Fun.(*ast.SelectorExpr).X), name, want)
					continue
				}
				p.regions = append(p.regions, r)
				t.muRegions[r.lock] = r
				t.muStmts[r.unlock] = true
			}
			return true
		})
		// unpaired Unlock calls
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(ast.Stmt); ok {
				if mu, recv, name, deferred := t.muCall(s); mu != nil && (name == "Unlock" || name == "RUnlock") && !paired[s] {
					// an early Unlock on a path that leaves the region
					// (mu.Unlock(); return): the guard's Unlock
					if t.mutexes[mu] == nil {
						t.errorf(s.Pos(), "%s without a Lock earlier in the same block", name)
						return true
					}
					if r := t.inRegion(t.mutexes[mu], s.Pos()); r != nil && r.recv == recv && !deferred && (name == "RUnlock") == r.read {
						r.early = append(r.early, s)
						t.muStmts[s] = true
						return true
					}
					t.errorf(s.Pos(), "%s without a Lock earlier in the same block", name)
				}
			}
			return true
		})
	}
	// a //gbc:guards mutex that is never locked still owns the fields it
	// names (0040 "//gbc:guards"): any access to them is an unlocked
	// access, and a program that never touches them compiles
	for _, d := range t.directives {
		fl, ok := d.Node.(*ast.Field)
		if d.Name != "guards" || !ok || len(fl.Names) != 1 {
			continue
		}
		mu, _ := t.info.Defs[fl.Names[0]].(*types.Var)
		if mu == nil || !mu.IsField() || t.mutexes[mu] != nil || !t.guardsAny(mu) {
			continue
		}
		p := &mutexPlan{mu: mu, kind: muField, unlocked: true, gset: map[*types.Var]bool{}, rw: isSyncType(mu.Type(), "RWMutex")}
		t.mutexes[mu] = p
		order = append(order, p)
	}
	t.planLocked()     // //gbc:locked helpers (locked.go)
	t.planPkgHelpers() // package functions as helpers (lockedpkg.go)
	for _, p := range order {
		t.planGuarded(p)
	}
}

// guardsAny reports whether a //gbc:guards on mu names a field.
func (t *translator) guardsAny(mu *types.Var) bool {
	for _, m := range t.guardsDir {
		if m == mu {
			return true
		}
	}
	return false
}

// inRegion returns the region of plan p (or any plan, p == nil) that
// contains pos.
func (t *translator) inRegion(p *mutexPlan, pos token.Pos) *muRegion {
	plans := []*mutexPlan{p}
	if p == nil {
		plans = nil
		for _, q := range t.mutexes {
			plans = append(plans, q)
		}
	}
	// the innermost region: a region that starts after an early unlock
	// of an enclosing one (mu.Unlock() in a branch, then mu.Lock() again
	// in a select case: M80 T4) holds pos
	var best *muRegion
	for _, q := range plans {
		for _, r := range q.regions {
			if r.from <= pos && pos < r.to && t.fileIndex(r.from) == t.fileIndex(pos) {
				if best == nil || r.from > best.from {
					best = r
				}
			}
		}
	}
	return best
}

func (t *translator) planGuarded(p *mutexPlan) {
	if len(p.regions) == 0 && !p.unlocked {
		return // its Lock calls were reported
	}
	isWrite := func(id *ast.Ident) bool {
		return t.useEffect(id)&(effMut|effLocal|effReassign|effEscape) != 0
	}
	var cands []*types.Var
	seen := map[*types.Var]bool{}
	add := func(v *types.Var) {
		if !seen[v] {
			seen[v] = true
			cands = append(cands, v)
		}
	}
	switch p.kind {
	case muField:
		// the struct declaring mu
		for _, f := range t.files {
			ast.Inspect(f, func(n ast.Node) bool {
				ts, ok := n.(*ast.TypeSpec)
				if !ok {
					return true
				}
				st, ok := ts.Type.(*ast.StructType)
				if !ok {
					return true
				}
				for _, fl := range st.Fields.List {
					for _, nm := range fl.Names {
						if t.info.Defs[nm] == p.mu {
							p.strct, _ = t.info.Defs[ts.Name].(*types.TypeName)
						}
					}
				}
				return true
			})
		}
		if p.strct == nil {
			t.errorf(p.mu.Pos(), "unsupported mutex field %s", p.mu.Name())
			return
		}
		st := p.strct.Type().Underlying().(*types.Struct)
		if t.guardsPlan(p, st) {
			cands = p.guarded
			break
		}
		for i := 0; i < st.NumFields(); i++ {
			fv := st.Field(i)
			if fv == p.mu {
				continue
			}
			if m := t.guardsDir[fv]; m != nil && m != p.mu {
				continue // //gbc:guards gives it to another mutex
			}
			written := false
			accessed := false
			for _, f := range t.files {
				ast.Inspect(f, func(n ast.Node) bool {
					se, ok := n.(*ast.SelectorExpr)
					if !ok || t.info.Uses[se.Sel] != fv {
						return true
					}
					r := t.inRegion(p, se.Pos())
					if r != nil && t.srcOf(se.X) == r.recv {
						accessed = true
					}
					if t.placeEffect(se, se.Sel)&(effMut|effLocal|effReassign|effEscape) != 0 {
						written = true
					}
					return true
				})
			}
			if accessed && (written || fv.Pos() > p.mu.Pos()) {
				add(fv)
			}
		}
	default:
		for _, r := range p.regions {
			ast.Inspect(t.files[t.fileIndex(r.from)], func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if !ok || id.Pos() < r.from || id.Pos() >= r.to {
					return true
				}
				v, _ := t.info.Uses[id].(*types.Var)
				if v == nil || v == p.mu || v.IsField() || (r.from <= v.Pos() && v.Pos() < r.to) {
					return true
				}
				if p.kind == muGlobal && !t.global(v) {
					return true
				}
				if p.kind == muLocal && t.global(v) {
					return true
				}
				if isWrite(id) {
					add(v)
				}
				return true
			})
		}
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].Pos() < cands[j].Pos() })
	p.guarded = cands
	for _, v := range cands {
		if t.syncElem(v.Type()) {
			t.errorf(v.Pos(), "%s is //gbc:shared sync, which locks it already; do not guard it with %s too", v.Name(), p.mu.Name())
		}
		p.gset[v] = true
		t.guardedBy[v] = p
	}
	t.prunePkgHelpers(p)
	if len(cands) == 0 {
		if p.mu.IsField() {
			pos := t.fset.Position(p.mu.Pos())
			fix := Fix{File: pos.Filename, Line: pos.Line, Directive: "//gbc:guards FIELD..."}
			t.errs = append(t.errs, Diag{Pos: pos, Fix: fix, Msg: fmt.Sprintf("cannot translate: cannot tell what %s protects: no variable is written while it is locked (%s, naming the fields it protects)", p.mu.Name(), fix.add(pos))})
		} else {
			t.errorf(p.mu.Pos(), "cannot tell what %s protects: no variable is written while it is locked", p.mu.Name())
		}
		return
	}
	if p.kind == muField && p.declared {
		// //gbc:guards: named after the mutex (a struct may have several)
		p.tname = t.freshTypeName(p.strct.Name() + upperFirst(p.mu.Name()) + "Guarded")
	} else if p.kind == muField {
		p.tname = t.freshTypeName(p.strct.Name() + "Guarded")
	} else if len(cands) > 1 {
		p.tname = t.freshTypeName(p.mu.Name() + "Guarded")
	}
	for _, r := range p.regions {
		if r.helper != nil {
			r.guard = t.freshName(r.helper, "g")
		} else {
			r.guard = t.freshName(r.lock, "g")
		}
	}
}

func (t *translator) freshTypeName(base string) string {
	if t.typeNames == nil {
		t.typeNames = map[string]bool{}
	}
	name := base
	for i := 2; t.declared(name) || t.usedName(name) || t.typeNames[name]; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	t.typeNames[name] = true
	return name
}

// ---- generation ----

// genMutexes rewrites declarations, regions and accesses for one file.
func (t *translator) genMutexes(f *ast.File) {
	fi := t.fileIndex(f.Pos())
	t.checkHeldLocks(fi)
	for _, p := range t.mutexList() {
		if len(p.guarded) == 0 {
			continue
		}
		for _, r := range p.regions {
			if t.fileIndex(r.from) != fi || r.helper != nil {
				continue
			}
			lock := "Lock"
			if r.read {
				lock = "RLock"
			}
			t.replaceNode(r.lock, fmt.Sprintf("%s := %s.%s()", r.guard, t.muExpr(p, r.recv), lock))
			if r.deferred {
				t.replaceNode(r.unlock, "")
			} else {
				un := "Unlock"
				if r.read {
					un = "RUnlock"
				}
				t.replaceNode(r.unlock, r.guard+"."+un+"()")
			}
			for _, s := range r.early {
				un := "Unlock"
				if r.read {
					un = "RUnlock"
				}
				t.replaceNode(s, r.guard+"."+un+"()")
			}
		}
		t.genMutexDecls(p, f)
	}
	// accesses of guarded data
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			fv, _ := t.info.Uses[x.Sel].(*types.Var)
			p := t.guardedBy[fv]
			if p == nil || p.kind != muField || fv == nil || !fv.IsField() {
				return true
			}
			if r := t.inRegion(p, x.Pos()); r != nil && t.srcOf(x.X) == r.recv {
				t.replaceNode(x, r.guard+"."+x.Sel.Name)
			} else if p.declared {
				// review 2026-12-03: an unlocked access to a field
				// //gbc:guards names is an error, not an implicit lock
				t.errorf(x.Pos(), "%s is guarded by %s (//gbc:guards); lock %s.%s first", t.srcOf(x), p.mu.Name(), t.srcOf(x.X), p.mu.Name())
			} else if g := t.outsideGuard(p, t.srcOf(x.X), x); g != "" {
				t.replaceNode(x, g+"."+x.Sel.Name)
			} else {
				t.replaceNode(x, t.srcOf(x.X)+"."+p.mu.Name()+".Lock()."+x.Sel.Name)
			}
			t.markHandled(x)
			return false
		case *ast.Ident:
			v, _ := t.info.Uses[x].(*types.Var)
			p := t.guardedBy[v]
			if p == nil || p.kind == muField || t.handled[x] {
				return true
			}
			t.handled[x] = true
			if p.fnHook {
				// assigned, called or compared with nil, each in the
				// checker's form (hooks.go checkFnHook)
				t.replaceNode(x, "(*"+x.Name+".Lock())")
				return true
			}
			r := t.inRegion(p, x.Pos())
			switch {
			case r != nil && p.tname == "":
				t.replaceNode(x, "(*"+r.guard+")")
			case r != nil:
				t.replaceNode(x, r.guard+"."+x.Name)
			default:
				g := t.outsideGuard(p, "", x)
				switch {
				case g != "" && p.tname == "":
					t.replaceNode(x, "(*"+g+")")
				case g != "":
					t.replaceNode(x, g+"."+x.Name)
				case p.tname == "":
					t.replaceNode(x, "(*"+x.Name+".Lock())")
				default:
					t.replaceNode(x, p.mu.Name()+".Lock()."+x.Name)
				}
			}
		}
		return true
	})
}

// muExpr is the mutex[T] expression a region locks.
func (t *translator) muExpr(p *mutexPlan, recv string) string {
	switch {
	case p.kind == muField:
		return recv + "." + p.mu.Name()
	case p.tname == "":
		return p.guarded[0].Name()
	}
	return p.mu.Name()
}

func (t *translator) mutexWord(p *mutexPlan) string {
	if p.rw {
		return "rwmutex"
	}
	return "mutex"
}

// declOf finds the declaring statement/spec of a variable.
func (t *translator) declOf(v *types.Var) (ast.Node, ast.Expr, ast.Expr) {
	fi := t.fileIndex(v.Pos())
	var node ast.Node
	var typ, init ast.Expr
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.ValueSpec:
			for i, nm := range s.Names {
				if t.info.Defs[nm] == v {
					node, typ = s, s.Type
					if i < len(s.Values) {
						init = s.Values[i]
					}
				}
			}
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE {
				for i, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok && t.info.Defs[id] == v && len(s.Lhs) == len(s.Rhs) {
						node, init = s, s.Rhs[i]
					}
				}
			}
		}
		return node == nil
	})
	return node, typ, init
}

// removeDecls deletes the declarations of vs (a var group whose specs
// all go is deleted as a whole). The last of the deleted declarations is
// replaced by the declaration of name = init instead, so that it is
// evaluated after everything it may refer to.
func (t *translator) removeDecls(vs []*types.Var, name, init string) bool {
	set := map[*types.Var]bool{}
	for _, v := range vs {
		set[v] = true
	}
	type unit struct {
		node ast.Node
		text string // replacement when this unit is the last
	}
	var units []unit
	seen := map[ast.Node]bool{}
	for _, v := range vs {
		node, _, _ := t.declOf(v)
		var u unit
		switch s := node.(type) {
		case *ast.ValueSpec:
			if len(s.Names) != 1 {
				return false
			}
			gd, _ := t.parent[s].(*ast.GenDecl)
			all := true
			for _, sp := range gd.Specs {
				vsp := sp.(*ast.ValueSpec)
				for _, nm := range vsp.Names {
					w, _ := t.info.Defs[nm].(*types.Var)
					all = all && set[w] && len(vsp.Names) == 1
				}
			}
			if all {
				u.node = gd
				if ds, ok := t.parent[gd].(*ast.DeclStmt); ok {
					u.node = ds
					u.text = name + " := " + init
				} else {
					u.text = "var " + name + " = " + init
				}
			} else {
				u.node, u.text = s, name+" = "+init
			}
		case *ast.AssignStmt:
			if len(s.Lhs) != 1 {
				return false
			}
			u.node, u.text = s, name+" := "+init
		default:
			return false
		}
		if !seen[u.node] {
			seen[u.node] = true
			units = append(units, u)
		}
	}
	last := 0
	for i, u := range units {
		if u.node.Pos() > units[last].node.Pos() {
			last = i
		}
	}
	for i, u := range units {
		if i == last {
			t.replaceNode(u.node, u.text)
		} else {
			t.replaceNode(u.node, "")
		}
	}
	return true
}

// removeDecl deletes the declaration of v (its whole statement or spec).
func (t *translator) removeDecl(v *types.Var) bool {
	node, _, _ := t.declOf(v)
	switch s := node.(type) {
	case *ast.ValueSpec:
		if len(s.Names) != 1 {
			return false
		}
		gd, _ := t.parent[s].(*ast.GenDecl)
		if gd != nil && len(gd.Specs) == 1 {
			if ds, ok := t.parent[gd].(*ast.DeclStmt); ok {
				t.replaceNode(ds, "")
			} else {
				t.replaceNode(gd, "")
			}
		} else {
			t.replaceNode(s, "")
		}
		return true
	case *ast.AssignStmt:
		if len(s.Lhs) != 1 {
			return false
		}
		t.replaceNode(s, "")
		return true
	}
	return false
}

func (t *translator) genMutexDecls(p *mutexPlan, f *ast.File) {
	fi := t.fileIndex(f.Pos())
	switch p.kind {
	case muField:
		t.genMutexStruct(p, fi)
		return
	}
	if t.fileIndex(p.mu.Pos()) != fi {
		return
	}
	mw := t.mutexWord(p)
	if p.tname == "" {
		v := p.guarded[0]
		node, typ, init := t.declOf(v)
		if node == nil || !p.hook && !t.removeDecl(p.mu) {
			t.errorf(v.Pos(), "unsupported declaration of %s (guarded by %s)", v.Name(), p.mu.Name())
			return
		}
		ty := t.gbcType(v.Type())
		if p.fnHook {
			// mutex[*func(...)]: an owning closure behind the lock
			// (hooks.go); a literal initializer is &func (escapingLit)
			if _, ok := v.Type().(*types.Signature); ok {
				ty = "*" + ty
			}
			if typ != nil {
				t.replaceNode(typ, mw+"["+ty+"]")
			} else {
				t.insertAt(node.(*ast.ValueSpec).Names[0].End(), " "+mw+"["+ty+"]")
			}
			t.wrapNode(init, mw+"(", ")", lvClone+2)
			return
		}
		switch {
		case init == nil:
			t.replaceNode(typ, mw+"["+ty+"]")
		case typ != nil:
			t.replaceNode(node, fmt.Sprintf("%s = %s(%s(%s))", v.Name(), mw, ty, t.srcOf(init)))
		default:
			t.wrapNode(init, mw+"(", ")", lvClone+2)
		}
		return
	}
	// several variables: a struct holding them
	var fields, inits []string
	for _, v := range p.guarded {
		node, _, init := t.declOf(v)
		if node == nil {
			t.errorf(v.Pos(), "unsupported declaration of %s (guarded by %s)", v.Name(), p.mu.Name())
			return
		}
		fields = append(fields, "\t"+v.Name()+" "+t.gbcType(v.Type()))
		if init != nil {
			inits = append(inits, v.Name()+": "+t.srcOf(init))
		}
	}
	init := fmt.Sprintf("%s(%s{%s})", mw, p.tname, strings.Join(inits, ", "))
	if !t.removeDecls(append(append([]*types.Var(nil), p.guarded...), p.mu), p.mu.Name(), init) {
		t.errorf(p.mu.Pos(), "unsupported declaration of %s or the variables it guards (declare each on its own)", p.mu.Name())
		return
	}
	lastNode, _, _ := t.declOf(p.mu)
	// the type, before the enclosing top-level declaration
	var top ast.Node = lastNode
	for {
		if _, ok := t.parent[top].(*ast.File); ok {
			break
		}
		top = t.parent[top]
	}
	t.insertAt(top.Pos(), fmt.Sprintf("type %s struct {\n%s\n}\n\n", p.tname, strings.Join(fields, "\n")))
}

// genMutexStruct moves the guarded fields of a struct into a new struct
// held by the mutex field, and rewrites composite literals.
func (t *translator) genMutexStruct(p *mutexPlan, fi int) {
	var spec *ast.TypeSpec
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		if ts, ok := n.(*ast.TypeSpec); ok && t.info.Defs[ts.Name] == p.strct {
			spec = ts
		}
		return spec == nil
	})
	if spec != nil {
		st := spec.Type.(*ast.StructType)
		var fields []string
		for _, fl := range st.Fields.List {
			n := 0
			for _, nm := range fl.Names {
				if v, _ := t.info.Defs[nm].(*types.Var); p.gset[v] {
					n++
				}
				if t.info.Defs[nm] == p.mu {
					if len(fl.Names) != 1 {
						t.errorf(nm.Pos(), "declare %s on its own line", nm.Name)
					}
					t.replaceNode(fl.Type, t.mutexWord(p)+"["+p.tname+"]")
				}
			}
			if n == 0 {
				continue
			}
			if n != len(fl.Names) {
				t.errorf(fl.Pos(), "declare the fields guarded by %s on their own lines", p.mu.Name())
				continue
			}
			for _, nm := range fl.Names {
				fields = append(fields, "\t"+nm.Name+" "+t.guardedFieldType(fl.Type))
			}
			t.replaceNode(fl, "")
		}
		gd := t.parent[spec].(*ast.GenDecl)
		t.insertAt(gd.End(), fmt.Sprintf("\n\ntype %s struct {\n%s\n}", p.tname, strings.Join(fields, "\n")))
	}
	// composite literals of the struct, once for all its mutexes (a
	// struct with several //gbc:guards mutexes moves fields into each)
	var plans []*mutexPlan
	for _, q := range t.mutexList() {
		if q.kind == muField && q.strct == p.strct && len(q.guarded) > 0 {
			plans = append(plans, q)
		}
	}
	if len(plans) == 0 || plans[0] != p {
		return
	}
	planOf := func(el ast.Expr) *mutexPlan {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		fv, _ := t.info.Uses[kv.Key.(*ast.Ident)].(*types.Var)
		for _, q := range plans {
			if q.gset[fv] {
				return q
			}
		}
		return nil
	}
	ast.Inspect(t.files[fi], func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		nt, ok := t.typeOf(cl).(*types.Named)
		if !ok || nt.Obj() != p.strct {
			return true
		}
		moved := map[*mutexPlan][]ast.Expr{}
		for _, el := range cl.Elts {
			if _, ok := el.(*ast.KeyValueExpr); !ok {
				t.errorf(cl.Pos(), "use field names in this %s literal (its guarded fields move into %s)", p.strct.Name(), p.tname)
				return true
			}
			if q := planOf(el); q != nil {
				moved[q] = append(moved[q], el)
			}
		}
		if len(moved) == 0 {
			return true
		}
		// delete the moved elements (keeping the edits of the others)
		var lastKept ast.Expr
		for i, el := range cl.Elts {
			if planOf(el) == nil {
				lastKept = el
				continue
			}
			laterKept := false
			for _, e2 := range cl.Elts[i+1:] {
				laterKept = laterKept || planOf(e2) == nil
			}
			// the element moves (its own edits move with it: a guarded
			// field read in it, 0066 decision 8); the separators go
			ed := t.ed[fi]
			switch {
			case laterKept:
				ed.moveOut(t.off(el.Pos()), t.off(el.End()))
				t.replaceRange(el.End(), cl.Elts[i+1].Pos(), "")
			case i > 0:
				t.replaceRange(cl.Elts[i-1].End(), el.Pos(), "")
				ed.moveOut(t.off(el.Pos()), t.off(el.End()))
			default:
				t.replaceRange(cl.Lbrace+1, el.Pos(), "")
				ed.moveOut(t.off(el.Pos()), t.off(el.End()))
			}
		}
		at := cl.Lbrace + 1
		sep := ""
		if lastKept != nil {
			at, sep = lastKept.End(), ", "
		}
		for _, q := range plans {
			els := moved[q]
			for k, el := range els {
				pre, post := ", ", ""
				if k == 0 {
					pre = sep + fmt.Sprintf("%s: %s(%s{", q.mu.Name(), t.mutexWord(q), q.tname)
				}
				if k == len(els)-1 {
					post = "})"
				}
				t.ed[fi].insertCopy(t.off(at), pre, t.off(el.Pos()), t.off(el.End()), post)
				sep = ", "
			}
		}
		return true
	})
}

type outKey struct {
	stmt ast.Stmt
	plan *mutexPlan
	recv string
}

// outsideGuard locks the mutex of plan p around the statement containing
// an access outside the lock regions (Go code that reads guarded data
// without the lock, e.g. after wg.Wait()): "_g := m.Lock(); stmt;
// _g.Unlock()". A guard already held by an enclosing statement is reused.
func (t *translator) outsideGuard(p *mutexPlan, recv string, at ast.Node) string {
	stmt, ok := t.hoistPoint(at)
	if !ok {
		return ""
	}
	for n := ast.Node(stmt); n != nil; n = t.parent[n] {
		if s, ok := n.(ast.Stmt); ok {
			if g, ok := t.outGuards[outKey{s, p, recv}]; ok {
				return g
			}
		}
		if _, ok := n.(*ast.FuncLit); ok {
			break
		}
	}
	g := t.freshName(stmt, "g")
	t.outGuards[outKey{stmt, p, recv}] = g
	lock := t.muExpr(p, recv) + ".Lock()"
	t.insertAt(stmt.Pos(), g+" := "+lock+"; ")
	switch stmt.(type) {
	case *ast.ReturnStmt, *ast.BranchStmt:
	default:
		t.insertAt(stmt.End(), "; "+g+".Unlock()")
	}
	return g
}

func (t *translator) mutexList() []*mutexPlan {
	var ps []*mutexPlan
	for _, p := range t.mutexes {
		ps = append(ps, p)
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].mu.Pos() < ps[j].mu.Pos() })
	return ps
}

// isFuncBody: n is the top-level block of a function declaration or
// literal.
func (t *translator) isFuncBody(n ast.Node) bool {
	switch t.parent[n].(type) {
	case *ast.FuncDecl, *ast.FuncLit:
		return true
	}
	return false
}

// guardedFieldType is the GBC text of the type of a field that moves
// into a guarded struct: its source text or, when it mentions a pointer
// to a shared type (rc, arc), its rendering, since the field leaves the
// edited text (M80 T4: a pool's []*driverConn under its mutex).
func (t *translator) guardedFieldType(e ast.Expr) string {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if s, ok := n.(*ast.StarExpr); ok {
			if tv, ok := t.info.Types[s]; ok && tv.IsType() && t.rcElem(tv.Type) != nil {
				found = true
			}
		}
		return !found
	})
	if found {
		return t.gbcType(t.typeOf(e))
	}
	return t.srcOf(e)
}
