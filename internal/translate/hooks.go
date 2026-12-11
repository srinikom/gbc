package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// Replaceable hooks (docs/design/0074-globals-written-after-start.md
// decision 4 (B), the human 2026-12-09): an unexported package-level
// variable that functions of its package replace after start-up without
// a lock (samber/lo's xtime.clock, google/uuid's rander) gets a lock of
// its own: it becomes a mutex[T] global, as if a sync.Mutex guarding
// only it were declared just before it, and every access is locked for
// its statement (mutex.go's implicit statement guard, outsideGuard).
// The checker verifies every guard; the old value is dropped under the
// lock when an assignment replaces it. Its conditions: the variable is
// unexported (only its package can write it) and not in package main
// (command-line program state: 0074 decision 6, M105), its address is not taken
// (a method call on it borrows it for the statement only), and a
// function type, if it has one, is its whole type (fnHook). A borrow of
// the value cannot outlive the statement (GBC's borrow checker: the
// guard ends with the statement).
//
// A function-typed hook (google/uuid's timeNow) is an owning closure
// behind its lock, mutex[*func(...)], as flag.Usage is (0072 decision
// 7a): it may hold only plain code pointers, a named function or a
// function literal that captures nothing (the human's 2026-12-06 rule
// for function values in globals; the coordinator's restriction of
// 2026-12-11, under the human's delegation): its initializer and every
// value assigned to it must be one, and it can only be assigned, called
// or compared with nil, each use locking it for its statement
// ((*v.Lock())(...)); the checker allows only these forms
// (checkLockedFnUses). A hook that stores a closure with captures is a
// follow-up.
// A call through the variable holds its lock for the whole call, so a
// call in that statement that may use the variable again would deadlock
// where Go runs: an error at the call (checkHookRelocks). -explain lists
// the serialization (hookDivergences).

// planHook makes v, written after initialization at ids, a hook behind
// its own lock, and reports whether it did (planGlobals).
func (t *translator) planHook(v *types.Var, ids []*ast.Ident) bool {
	fn := hasFuncType(v.Type(), map[types.Type]bool{})
	if token.IsExported(v.Name()) || fn && !fnHookType(v.Type()) {
		return false
	}
	if v.Pkg().Name() == "main" {
		// a command's program state written from main and the code it
		// calls (0074 decision 6, S3) is out of M98 (M105); 0055
		// decision 6 keeps main's writes rejected
		return false
	}
	for _, id := range t.uses[v] {
		if t.isAddrOf(id) {
			t.errorf(id.Pos(), "the address of package-level variable %s is taken; it is written after initialization, so GBC locks it for each statement that uses it (docs/design/0074-globals-written-after-start.md decision 4), and no pointer to it can outlive the statement", v.Name())
			return true
		}
	}
	for _, id := range ids {
		fd, _ := t.funcAround(id).(*ast.FuncDecl)
		for n := t.funcAround(id); fd == nil && n != nil; n = t.funcAround(n) {
			fd, _ = n.(*ast.FuncDecl)
		}
		if fd == nil || fd.Recv == nil && fd.Name.Name == "init" {
			return false // initialization-time writes: 0055's rules
		}
	}
	if fn && !t.checkFnHook(v) {
		return true
	}
	mu := types.NewVar(v.Pos(), v.Pkg(), v.Name(), v.Type())
	p := &mutexPlan{kind: muGlobal, mu: mu, hook: true, fnHook: fn, guarded: []*types.Var{v}, gset: map[*types.Var]bool{v: true}}
	t.mutexes[mu] = p
	t.guardedBy[v] = p
	return true
}

// checkHookRelocks reports, in file fi, the calls in a statement that
// locks a hook which may lock the same hook again (0047 decision 6's
// call graph, interface methods and function values included).
func (t *translator) checkHookRelocks(fi int) {
	for _, p := range t.mutexList() {
		if !p.hook {
			continue
		}
		locks := t.unitLockers(p)
		done := map[ast.Stmt]bool{}
		for _, id := range t.uses[p.guarded[0]] {
			if t.fileIndex(id.Pos()) != fi {
				continue
			}
			stmt, ok := t.hoistPoint(id)
			if !ok || done[stmt] {
				continue
			}
			done[stmt] = true
			reported := false
			ast.Inspect(stmt, func(n ast.Node) bool {
				if reported {
					return false
				}
				switch x := n.(type) {
				case *ast.GoStmt, *ast.FuncLit:
					return false
				case *ast.CallExpr:
					for _, u := range t.callUnits(x) {
						if locks[u] {
							if id, ok := unparen(x.Fun).(*ast.Ident); ok && p.fnHook && t.info.Uses[id] == p.guarded[0] {
								t.errorf(x.Pos(), "%s is locked for this call through it (GBC locks %s for each statement that uses it, since it is written after initialization; Go does not lock), and the function it holds may use %s again: a deadlock where Go runs", id.Name, id.Name, id.Name)
								reported = true
								return false
							}
							t.errorf(x.Pos(), "%s is locked here and this call may lock it again (GBC locks %s for each statement that uses it, since it is written after initialization; Go does not lock): use %s in another statement than the call", p.mu.Name(), p.mu.Name(), p.mu.Name())
							reported = true
							return false
						}
					}
				}
				return true
			})
		}
	}
}

// hookDivergences: one -explain note per hook (class 2).
func (t *translator) hookDivergences() []Diag {
	var out []Diag
	for _, p := range t.mutexList() {
		if p.hook {
			v := p.guarded[0]
			out = append(out, Diag{Pos: t.fset.Position(v.Pos()), Msg: "package-level variable " + v.Name() + " is written after initialization, so it has a lock of its own (mutex[T], docs/design/0074-globals-written-after-start.md decision 4): each statement that uses it holds the lock, so calls through it from several goroutines run one after the other, and a call through it that waits for another goroutine using " + v.Name() + " deadlocks, where Go runs them at once (and races)"})
		}
	}
	return out
}

// fnHookType: ty is a function type (a signature, or a defined function
// type of the translated packages, already an owning closure type).
func fnHookType(ty types.Type) bool {
	_, ok := ty.Underlying().(*types.Signature)
	return ok
}

// checkFnHook reports the initializer and uses of function hook v that
// are not its forms (a named function or capture-free literal stored,
// a call, a comparison with nil), and whether there were none.
func (t *translator) checkFnHook(v *types.Var) bool {
	ok := true
	const why = "(docs/design/0074-globals-written-after-start.md decision 4; a function hook that holds a closure with captures is not supported yet)"
	node, _, init := t.declOf(v)
	if node == nil || init == nil || !t.fnPtrInit(init) {
		at := v.Pos()
		if init != nil {
			at = init.Pos()
		}
		t.errorf(at, "package-level variable %s holds a function and is written after initialization, so it gets a lock of its own; its initializer must be a named function or a function literal that captures nothing %s", v.Name(), why)
		ok = false
	} else if vs, isSpec := node.(*ast.ValueSpec); !isSpec || len(vs.Names) != 1 {
		t.errorf(v.Pos(), "package-level variable %s holds a function and is written after initialization, so it gets a lock of its own (docs/design/0074-globals-written-after-start.md decision 4): declare it on its own (var %s = f)", v.Name(), v.Name())
		ok = false
	}
	for _, id := range t.uses[v] {
		var n ast.Node = id
		for {
			if p, isParen := t.parent[n].(*ast.ParenExpr); isParen {
				n = p
				continue
			}
			break
		}
		switch p := t.parent[n].(type) {
		case *ast.CallExpr:
			if p.Fun == n {
				continue
			}
		case *ast.BinaryExpr:
			if (p.Op == token.EQL || p.Op == token.NEQ) && (isNilExpr(t, unparen(p.X)) || isNilExpr(t, unparen(p.Y))) {
				continue
			}
		case *ast.AssignStmt:
			i := slices.Index(p.Lhs, n.(ast.Expr))
			if i >= 0 && p.Tok == token.ASSIGN && len(p.Lhs) == len(p.Rhs) {
				if !t.fnPtrInit(p.Rhs[i]) {
					t.errorf(p.Rhs[i].Pos(), "%s holds a function and is written after initialization, so it has a lock of its own and can hold only a named function or a function literal that captures nothing %s: this value is neither; move what it captures into package-level variables, or assign a named function", v.Name(), why)
					ok = false
				}
				continue
			}
		}
		t.errorf(id.Pos(), "%s holds a function and is written after initialization, so it has a lock of its own %s: it can be assigned a named function or a function literal that captures nothing, called, or compared with nil, each in its own statement; it cannot be copied", v.Name(), why)
		ok = false
	}
	return ok
}
