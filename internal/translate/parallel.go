package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Parallel subtests (M52 T6, 0040 "Parallel tests"): Go resumes a
// subtest that calls t.Parallel() after its parent's test function has
// returned, so its function cannot borrow the parent's frame as the
// borrowing closure of GBC's T.Run does. A function literal passed to
// t.Run that calls Parallel on its own *testing.T becomes an owning
// closure passed to T.RunOwned:
//
//	t.Run(tc.name, func(t *testing.T) { t.Parallel(); check(t, tc) })
//
// becomes
//
//	t.RunOwned(&tc.name, &func(t mut[testing.T]) { t.Parallel(); check(t, tc) })
//
// Its captures move into it (an owning closure is Send: GBC rejects a
// capture that is not). Go's subtest shares them with the parent
// instead, so a capture the parent uses after the Run call (later in
// the function, or in a later iteration of a loop around the call) is
// an error unless the copy is not observable: a Copy value or one
// whose clone is exact, never assigned after the call or in the
// subtest; such a capture is cloned into the subtest
// ({ x := clone(x); t.RunOwned(...) }).

// planParallel finds the t.Run calls whose function literal calls
// t.Parallel (t.parallelRuns), and rejects such a function passed as a
// value.
func (t *translator) planParallel() {
	t.parallelRuns = map[*ast.FuncLit]*ast.CallExpr{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !t.isTestingMethod(call, "T", "Run") || len(call.Args) != 2 {
				return true
			}
			if lit, ok := unparen(call.Args[1]).(*ast.FuncLit); ok {
				if t.callsParallel(lit) {
					t.parallelRuns[lit] = call
				}
				return true
			}
			if lit := t.litOf(call.Args[1]); lit != nil && t.callsParallel(lit) {
				t.errorf(call.Args[1].Pos(), "%s calls t.Parallel: pass the function literal to t.Run directly (a parallel subtest's literal becomes an owning closure, 0040 \"Parallel tests\")", t.srcOf(call.Args[1]))
			}
			return true
		})
	}
}

// isTestingMethod reports whether call calls method name of
// testing.recv.
func (t *translator) isTestingMethod(call *ast.CallExpr, recv, name string) bool {
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "testing" || fn.Name() != name {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	ty := sig.Recv().Type()
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Name() == recv
}

// litTParam returns the *testing.T parameter of a t.Run literal.
func (t *translator) litTParam(lit *ast.FuncLit) *types.Var {
	if len(lit.Type.Params.List) != 1 || len(lit.Type.Params.List[0].Names) != 1 {
		return nil
	}
	v, _ := t.info.Defs[lit.Type.Params.List[0].Names[0]].(*types.Var)
	if v == nil || !isTestingT(v.Type()) {
		return nil
	}
	return v
}

// callsParallel reports whether the body of lit (not a nested literal)
// calls Parallel on lit's *testing.T parameter.
func (t *translator) callsParallel(lit *ast.FuncLit) bool {
	p := t.litTParam(lit)
	if p == nil {
		return false
	}
	found := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if sel, ok := unparen(n.Fun).(*ast.SelectorExpr); ok && t.isTestingMethod(n, "T", "Parallel") {
				if id, ok := unparen(sel.X).(*ast.Ident); ok && t.info.Uses[id] == p {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// parallelLitModes gives the *testing.T parameter of each parallel
// subtest literal the mode of T.RunOwned's (mut), before inference.
func (t *translator) parallelLitModes() {
	for lit := range t.parallelRuns {
		if p := t.litTParam(lit); p != nil {
			if t.litModes == nil {
				t.litModes = map[*types.Var]mode{}
			}
			t.litModes[p] = mMut
		}
	}
}

// inParallelLit reports whether id, a use of a variable declared
// outside it, is inside a parallel subtest literal: the subtest takes
// what it uses.
func (t *translator) inParallelLit(id *ast.Ident) bool {
	if len(t.parallelRuns) == 0 {
		return false
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || t.global(v) {
		return false
	}
	for n := t.parent[ast.Node(id)]; n != nil; n = t.parent[n] {
		if fl, ok := n.(*ast.FuncLit); ok && t.parallelRuns[fl] != nil && !(fl.Pos() <= v.Pos() && v.Pos() < fl.End()) {
			return true
		}
		if _, ok := n.(*ast.FuncDecl); ok {
			break
		}
	}
	return false
}

// genParallel rewrites the parallel subtests' t.Run calls of file f to
// RunOwned (genTypes makes the literal an owning closure) and checks
// their captures.
func (t *translator) genParallel(f *ast.File) {
	for _, lit := range sortedByPos(t.parallelRuns) {
		call := t.parallelRuns[lit]
		if t.fileIndex(call.Pos()) != t.fileIndex(f.Pos()) {
			continue
		}
		sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			continue
		}
		t.replaceNode(sel.Sel, "RunOwned")
		// RunOwned takes the name by value: a copy of a variable's (the
		// literal may capture it, as tc for tc.name)
		if name := call.Args[0]; t.addressable(unparen(name)) {
			if tv, ok := t.info.Types[name]; !ok || tv.Value == nil {
				t.wrapNode(name, "clone(", ")", lvClone)
			}
		}
		if clones := t.parallelCaptures(call, lit); len(clones) > 0 {
			st, ok := t.parent[call].(*ast.ExprStmt)
			if !ok {
				t.errorf(call.Pos(), "the parallel subtest's captures %s are used after t.Run, which needs a copy for the subtest: call t.Run as a statement", strings.Join(clones, ", "))
				continue
			}
			pre := "{"
			for _, n := range clones {
				pre += " " + n + " := clone(" + n + ");"
			}
			t.wrapNode(st, pre+" ", " }", lvClone+1)
		}
	}
}

// parallelCaptures checks the variables the parallel subtest literal
// lit (passed to t.Run by call) captures, reporting those it cannot
// own as Go shares them, and returns those to clone into it.
func (t *translator) parallelCaptures(call *ast.CallExpr, lit *ast.FuncLit) []string {
	var caps []*types.Var
	first := map[*types.Var]*ast.Ident{}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, _ := t.info.Uses[id].(*types.Var)
		if v == nil || v.IsField() || t.global(v) || v.Pkg() == nil || !t.local(v.Pkg()) || v.Parent() == nil {
			return true
		}
		if lit.Pos() <= v.Pos() && v.Pos() < lit.End() {
			return true // the literal's own
		}
		if _, seen := first[v]; !seen {
			first[v] = id
			caps = append(caps, v)
		}
		return true
	})
	outer := t.enclosingFunc(call)
	var clones []string
	for _, v := range caps {
		id := first[v]
		if isTestingT(v.Type()) || isTestingTB(v.Type()) {
			t.errorf(id.Pos(), "the parallel subtest uses %s, its parent test's %s: a parallel subtest runs after its parent's test function returns; use the subtest's own t", v.Name(), types.TypeString(v.Type(), types.RelativeTo(t.pkg)))
			continue
		}
		if n := t.rcElem(v.Type()); n != nil && !t.syncElem(v.Type()) {
			t.errorf(id.Pos(), "the parallel subtest captures %s (type %s), which GBC shares through rc[cell[%s]]: a parallel subtest runs on another goroutine, and rc handles are not thread-safe (mark %s //gbc:shared sync to share it through arc[mutex[%s]])", v.Name(), types.TypeString(v.Type(), types.RelativeTo(t.pkg)), n.Obj().Name(), n.Obj().Name(), n.Obj().Name())
			continue
		}
		later, loop := t.laterUses(v, call, lit, outer)
		inside := t.writtenIn(v, lit)
		if len(later) == 0 && loop == nil {
			if r := t.rangeOf(v, outer); r != nil && !isCopy(v.Type()) && (t.ranges[r] == nil || !t.ranges[r].clone) {
				t.errorf(id.Pos(), "the parallel subtest captures %s, a copy of an element of %s that shares its memory (type %s): a parallel subtest owns its captures, and GBC's copy of the element would not share it as Go's does (run with -clone to copy it, or capture only the fields the subtest needs, declared in the loop body)", v.Name(), t.srcOf(r.X), types.TypeString(v.Type(), types.RelativeTo(t.pkg)))
				continue
			}
			if m, ok := t.borrowMode(v); ok && (m == mRef || m == mMut) {
				t.errorf(id.Pos(), "the parallel subtest captures %s, which GBC borrows here: a parallel subtest owns its captures, and a copy of %s (type %s, which shares memory as Go copies it) would differ from Go's (run with -clone to copy it, or capture only the fields the subtest needs)", v.Name(), v.Name(), types.TypeString(v.Type(), types.RelativeTo(t.pkg)))
			}
			continue // moved into the subtest
		}
		// where the parent uses v after the call
		var where, hint string
		if len(later) > 0 {
			where = fmt.Sprintf("used after t.Run (line %d)", t.fset.Position(later[0].Pos()).Line)
			hint = fmt.Sprintf("stop using %s after t.Run, or capture a copy made before it", v.Name())
		} else {
			where = fmt.Sprintf("captured again by the next iteration of the loop at line %d", t.fset.Position(loop.Pos()).Line)
			hint = fmt.Sprintf("declare a copy of %s in the loop body (each subtest then owns its own) and capture that", v.Name())
		}
		if inside {
			t.errorf(id.Pos(), "the parallel subtest changes %s, which is %s: a parallel subtest gets its own copy of its captures, so the change would not be seen there as in Go", v.Name(), where)
			continue
		}
		if w := t.firstWrite(v, later); w != nil {
			t.errorf(id.Pos(), "the parallel subtest captures %s, which is changed after t.Run (line %d): a parallel subtest gets its own copy of its captures when t.Run is called, while Go's, which runs after the test function returns, sees the change; copy %s into a variable declared in the loop body or just before t.Run and capture that", v.Name(), t.fset.Position(w.Pos()).Line, v.Name())
			continue
		}
		if isCopy(v.Type()) {
			continue // copied
		}
		if !t.exactClone(v.Type()) {
			t.errorf(id.Pos(), "the parallel subtest captures %s, which is %s: a parallel subtest owns its captures (it runs after its parent's test function returns), and a copy of %s (type %s) would not share its memory as in Go; %s", v.Name(), where, v.Name(), types.TypeString(v.Type(), types.RelativeTo(t.pkg)), hint)
			continue
		}
		if m, ok := t.borrowMode(v); ok && m != mOwned {
			t.errorf(id.Pos(), "the parallel subtest captures %s, which GBC borrows here and which is %s: copy it into a variable declared just before t.Run and capture that", v.Name(), where)
			continue
		}
		clones = append(clones, v.Name())
	}
	return clones
}

// isTestingTB reports whether ty is testing.TB, *testing.B or
// *testing.F.
func isTestingTB(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	n, ok := ty.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "testing" {
		return false
	}
	switch n.Obj().Name() {
	case "TB", "B", "F":
		return true
	}
	return false
}

// laterUses returns the uses of v outside lit that may run after the
// Run call: after it in the enclosing declared function, in a loop
// around the call that v is declared outside of, or in another
// function literal (called at any time), in source order; and the
// innermost such loop (nil if none), whose next iteration captures v
// again.
func (t *translator) laterUses(v *types.Var, call *ast.CallExpr, lit *ast.FuncLit, outer *ast.FuncDecl) ([]*ast.Ident, ast.Node) {
	var loops []ast.Node
	for n := t.parent[call]; n != nil; n = t.parent[n] {
		if _, ok := n.(*ast.FuncDecl); ok {
			break
		}
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			if !(n.Pos() <= v.Pos() && v.Pos() < n.End()) {
				loops = append(loops, n)
			}
		}
	}
	var out []*ast.Ident
	for _, u := range t.uses[v] {
		if lit.Pos() <= u.Pos() && u.Pos() < lit.End() {
			continue
		}
		if outer != nil && !(outer.Pos() <= u.Pos() && u.Pos() < outer.End()) {
			continue
		}
		later := u.Pos() >= call.End()
		for _, l := range loops {
			later = later || l.Pos() <= u.Pos() && u.Pos() < l.End()
		}
		if !later && t.insideFuncLit(u, outer) && !t.encloses(u, call) {
			later = true
		}
		if later {
			out = append(out, u)
		}
	}
	if len(loops) > 0 {
		return out, loops[0]
	}
	return out, nil
}

// rangeOf returns the range statement in fd whose value variable is v.
func (t *translator) rangeOf(v *types.Var, fd *ast.FuncDecl) *ast.RangeStmt {
	if fd == nil || fd.Body == nil {
		return nil
	}
	var out *ast.RangeStmt
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		r, ok := n.(*ast.RangeStmt)
		if !ok || out != nil {
			return out == nil
		}
		if id, ok := r.Value.(*ast.Ident); ok && r.Tok == token.DEFINE && t.info.Defs[id] == v {
			out = r
		}
		return true
	})
	return out
}

// encloses reports whether the function literal around use u also
// contains call (u is in the same function as the call).
func (t *translator) encloses(u *ast.Ident, call *ast.CallExpr) bool {
	for n := t.parent[ast.Node(u)]; n != nil; n = t.parent[n] {
		if fl, ok := n.(*ast.FuncLit); ok {
			return fl.Pos() <= call.Pos() && call.End() <= fl.End()
		}
	}
	return true
}

// firstWrite returns the first of the uses that assigns or changes the
// variable (or a channel variable's handle).
func (t *translator) firstWrite(v *types.Var, uses []*ast.Ident) *ast.Ident {
	for _, u := range uses {
		if t.writes(v, u) {
			return u
		}
	}
	return nil
}

// writtenIn reports whether lit assigns or changes v.
func (t *translator) writtenIn(v *types.Var, lit *ast.FuncLit) bool {
	for _, u := range t.uses[v] {
		if lit.Pos() <= u.Pos() && u.Pos() < lit.End() && t.writes(v, u) {
			return true
		}
	}
	return false
}

// writes reports whether use u of v assigns or changes v. Operations
// on a channel use its handle, which a copy shares, so only assigning
// the variable changes it.
func (t *translator) writes(v *types.Var, u *ast.Ident) bool {
	if _, ok := v.Type().Underlying().(*types.Chan); ok {
		switch p := t.parent[ast.Node(u)].(type) {
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l == ast.Expr(u) {
					return true
				}
			}
		case *ast.UnaryExpr:
			return p.Op == token.AND
		}
		return false
	}
	return t.useEffect(u)&(effMut|effLocal|effReassign) != 0
}
