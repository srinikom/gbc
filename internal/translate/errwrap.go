package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// Error wrapping (docs/design/0028-error-wrapping.md decision 6): %w
// passes through; Unwrap() error methods returning a field become
// Unwrap() ref[error] returning a borrow of it; errors.Unwrap results are
// borrows (tested with *r == nil); errors.As(err, &target) right after
// "var target T" becomes target, ok := errors.As[T](&err).

// isErrorsFunc reports whether call calls errors.<name>.
func (t *translator) isErrorsFunc(call *ast.CallExpr, name string) bool {
	fn := t.calleeFunc(call)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "errors" && fn.Name() == name
}

// lhsVar is the variable an assignment target names (defined or used).
func (t *translator) lhsVar(e ast.Expr) *types.Var {
	if id, ok := unparen(e).(*ast.Ident); ok {
		if v, ok := t.info.Defs[id].(*types.Var); ok {
			return v
		}
	}
	return t.varOf(e)
}

func isErrorType(ty types.Type) bool {
	return ty != nil && types.Identical(ty, types.Universe.Lookup("error").Type())
}

func (t *translator) genErrWrap(f *ast.File) {
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			t.genUnwrapMethod(fd)
			t.genAsForwarder(fd)
		}
	}
	// variables holding errors.Unwrap results are borrows
	unwrapVars := map[*types.Var]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, r := range as.Rhs {
			call, ok := unparen(r).(*ast.CallExpr)
			if !ok || !t.isErrorsFunc(call, "Unwrap") {
				continue
			}
			if v := t.lhsVar(as.Lhs[i]); v != nil {
				unwrapVars[v] = true
			}
		}
		return true
	})
	// every assignment to such a variable must be an errors.Unwrap result
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			v := t.lhsVar(l)
			if v == nil || !unwrapVars[v] {
				continue
			}
			ok := len(as.Lhs) == len(as.Rhs)
			if ok {
				call, isCall := unparen(as.Rhs[i]).(*ast.CallExpr)
				ok = isCall && t.isErrorsFunc(call, "Unwrap")
			}
			if !ok {
				t.errorf(l.Pos(), "%s holds an errors.Unwrap result (a borrow of the wrapping error in GBC) and is also assigned another error", v.Name())
			}
		}
		return true
	})
	for v := range unwrapVars {
		t.borrowed[v] = mRef
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.DeclStmt:
			// errors.Unwrap results declared with var
			if gd, ok := n.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				for _, s := range gd.Specs {
					vs := s.(*ast.ValueSpec)
					for i, nm := range vs.Names {
						if i < len(vs.Values) {
							if call, ok := unparen(vs.Values[i]).(*ast.CallExpr); ok && t.isErrorsFunc(call, "Unwrap") {
								t.errorf(nm.Pos(), "declare %s with := (it holds a borrow of the wrapping error in GBC)", nm.Name)
							}
						}
					}
				}
			}
		case *ast.BinaryExpr:
			t.genErrorValueCompare(n)
			// errors.Unwrap(x) == nil: compare what the borrow designates
			for _, side := range []ast.Expr{n.X, n.Y} {
				if call, ok := unparen(side).(*ast.CallExpr); ok && (t.isErrorsFunc(call, "Unwrap") || t.unwrapMethodCall(call) && (isNilExpr(t, n.X) || isNilExpr(t, n.Y))) && (n.Op == token.EQL || n.Op == token.NEQ) {
					t.wrapNode(side, "(*", ")", lvDeref)
				}
			}
		case *ast.CallExpr:
			if t.isErrorsFunc(n, "As") && !t.inAsForwarder(n) || t.asForwarderCall(n) {
				t.genErrorsAs(n)
			}
			if t.isErrorsFunc(n, "AsType") {
				// Go's type argument is the pointer type, GBC's the boxed
				// type (0033 decision 4); the argument is borrowed
				// (argModes)
				if ix, ok := unparen(n.Fun).(*ast.IndexExpr); ok {
					if st, ok := unparen(ix.Index).(*ast.StarExpr); ok {
						t.replaceNode(ix.Index, t.srcOf(st.X))
					}
				}
			}
		}
		return true
	})
}

// genUnwrapMethod rewrites func (e *T) Unwrap() error { return e.F } on an
// error type to return a borrow of the field.
func (t *translator) genUnwrapMethod(fd *ast.FuncDecl) {
	if fd.Recv == nil || fd.Name.Name != "Unwrap" || fd.Body == nil {
		return
	}
	fn, _ := t.info.Defs[fd.Name].(*types.Func)
	if fn == nil {
		return
	}
	sig := fn.Type().(*types.Signature)
	if sig.Params().Len() != 0 || sig.Results().Len() != 1 || !isErrorType(sig.Results().At(0).Type()) {
		return
	}
	recvT := sig.Recv().Type()
	if obj, _, _ := types.LookupFieldOrMethod(recvT, true, fn.Pkg(), "Error"); obj == nil {
		return
	}
	var recv *types.Var
	if names := fd.Recv.List[0].Names; len(names) == 1 {
		recv, _ = t.info.Defs[names[0]].(*types.Var)
	}
	t.replaceNode(fd.Type.Results.List[0].Type, "ref[error]")
	asserted, okVar := t.unwrapAssert(fd, recv)
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		r, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		if len(r.Results) == 1 {
			if se, ok := unparen(r.Results[0]).(*ast.SelectorExpr); ok && recv != nil && t.varOf(se.X) == recv {
				t.wrapNode(r.Results[0], "&", "", lvAdapt)
				t.markHandled(se.X)
				return true
			}
			if asserted != nil && t.varOf(r.Results[0]) == asserted {
				return true // the borrowing assertion's result (0072 decision 7i)
			}
			if asserted != nil && isNilExpr(t, r.Results[0]) && t.failReturn(r, okVar) {
				// the assertion failed: its result refers to a nil error
				t.replaceNode(r.Results[0], asserted.Name())
				return true
			}
		}
		t.errorf(r.Pos(), "Unwrap must return a field of its receiver (GBC's Unwrap returns a borrow: func (e ref[T]) Unwrap() ref[error] { return &e.Err })")
		return true
	})
}

// genErrorsAs rewrites
//
//	var target T
//	if errors.As(err, &target) {      // or: ok := errors.As(err, &target)
//
// to
//
//	if target, ok := errors.As[T](&err); ok {
//
// when target is used only inside the if (or after the assignment).
// Otherwise (0043 decision 5) the call, negated or the leftmost operand
// of a chain of && / || in an if condition (an else-if, or after an init
// statement, too), is hoisted to "target, ok := errors.As[T](&err)"
// before the if and replaced by ok. On failure GBC's target is a zero T,
// like Go's "var target T", so target may be used after the if; a
// target with an initializer ("target := &T{}") only where the call
// succeeded.
func (t *translator) genErrorsAs(call *ast.CallExpr) {
	fail := func(why string) {
		t.errorf(call.Pos(), "errors.As(err, &target) is translated only right after \"var target T\" in an if condition (the whole condition, negated, or the first operand of && / ||) or as the value of ok := ...; %s (GBC: target, ok := errors.As[T](&err))", why)
	}
	if len(call.Args) != 2 {
		fail("wrong argument count")
		return
	}
	if isIfaceType(t.typeOf(call.Args[1])) {
		msg := fmt.Sprintf("errors.As with a target of interface type %s is not supported: GBC's errors.As[T] needs the target's type T when it is compiled (call errors.As with &target of a concrete type; a function whose whole body is return errors.As(err, target) becomes a generic forwarder, 0072 decision 10)", t.gbcType(t.typeOf(call.Args[1])))
		var fix Fix
		if fd := t.enclosingFunc(call); fd != nil && !(fd.Recv == nil && (fd.Name.Name == "main" || fd.Name.Name == "init")) {
			at := t.fset.Position(fd.Pos())
			fix = Fix{File: at.Filename, Line: at.Line, Directive: fmt.Sprintf("//gbc:unsupported %q", "uses errors.As with an interface target")}
			msg += "; if the program never calls " + fd.Name.Name + ", " + fix.add(t.fset.Position(call.Pos()))
		}
		t.errs = append(t.errs, Diag{Pos: t.fset.Position(call.Pos()), Msg: "cannot translate: " + msg, Fix: fix})
		return
	}
	u, ok := unparen(call.Args[1]).(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		fail("the target is not &variable")
		return
	}
	id, ok := unparen(u.X).(*ast.Ident)
	if !ok {
		fail("the target is not &variable")
		return
	}
	tv, _ := t.info.Uses[id].(*types.Var)
	if tv == nil {
		fail("the target is not a local variable")
		return
	}
	// the expression the call is in: parentheses and negations, then the
	// leftmost operands of && / || up to an if condition
	var top ast.Node = call
	negated := false
	for {
		switch p := t.parent[top].(type) {
		case *ast.ParenExpr:
			top = p
			continue
		case *ast.UnaryExpr:
			if p.Op == token.NOT {
				negated = !negated
				top = p
				continue
			}
		}
		break
	}
	allAnd := true
	for {
		p, ok := t.parent[top].(*ast.BinaryExpr)
		if ok && (p.Op == token.LAND || p.Op == token.LOR) && p.X == top {
			allAnd = allAnd && p.Op == token.LAND
			top = p
			for {
				pp, ok := t.parent[top].(*ast.ParenExpr)
				if !ok {
					break
				}
				top = pp
			}
			continue
		}
		break
	}
	// the statement using the call, and the one before it
	var stmt ast.Stmt
	var ifs *ast.IfStmt
	switch p := t.parent[top].(type) {
	case *ast.IfStmt:
		if p.Cond != top {
			fail("it is in the if's init statement")
			return
		}
		ifs = p
		stmt = p
		for {
			outer, ok := t.parent[stmt].(*ast.IfStmt)
			if !ok || outer.Else != stmt {
				break
			}
			stmt = outer // an else-if: the declaration precedes the first if
		}
	case *ast.AssignStmt:
		if top != ast.Node(call) || p.Tok != token.DEFINE || len(p.Lhs) != 1 || len(p.Rhs) != 1 {
			fail("not ok := errors.As(...)")
			return
		}
		if okID, _ := p.Lhs[0].(*ast.Ident); okID == nil {
			fail("not ok := errors.As(...)")
			return
		}
		stmt = p
	default:
		fail("it is used inside a larger expression")
		return
	}
	block, ok := t.parent[stmt].(*ast.BlockStmt)
	if !ok {
		fail("the statement is not in a block")
		return
	}
	idx := -1
	for i, s := range block.List {
		if s == stmt {
			idx = i
		}
	}
	var decl ast.Stmt
	if idx > 0 {
		decl = block.List[idx-1]
	}
	declares, inited := t.declaresTarget(decl, tv)
	if !declares {
		fail("the target is not declared by the statement just before")
		return
	}
	// where target may be used: the plain form inside the if body (or
	// after the assignment); the hoisted form after the call, inside the
	// if when it gets its own block (an else-if or an init statement); an
	// initialized target only where the call succeeded
	braced := ifs != nil && (ifs.Init != nil || ast.Stmt(ifs) != stmt)
	inBody := func(x ast.Node) bool {
		return ifs != nil && x.Pos() >= ifs.Body.Pos() && x.End() <= ifs.Body.End()
	}
	plainOK, hoistOK, initOK := true, true, true
	ast.Inspect(block, func(n ast.Node) bool {
		x, ok := n.(*ast.Ident)
		if !ok || x == id || t.info.Uses[x] != tv {
			return true
		}
		if ifs != nil && !inBody(x) || ifs == nil && x.Pos() < stmt.End() {
			plainOK = false
		}
		if x.Pos() < call.End() || braced && !(x.Pos() >= ifs.Pos() && x.End() <= ifs.End()) {
			hoistOK = false
		}
		success := inBody(x) || x.Pos() > call.End() && ifs != nil && x.End() <= ifs.Cond.End() && allAnd
		if negated || ifs == nil || !success {
			initOK = false
		}
		return true
	})
	ty := t.gbcType(tv.Type())
	if p, ok := tv.Type().(*types.Pointer); ok && t.asForwarderCall(call) && !isIfaceType(p.Elem()) {
		// a forwarder's T must have Error() as a type argument: the boxed
		// type (an interface holds the value; x.(*T) is x.(T) in GBC)
		ty = t.gbcType(p.Elem())
	}
	plain := ifs != nil && ast.Node(call) == ifs.Cond && ifs.Init == nil && plainOK || ifs == nil && plainOK
	switch {
	case inited && !initOK:
		fail("target has an initial value and is used where the call may have failed (GBC's target is then a zero value)")
		return
	case !plain && !hoistOK:
		fail("target is used before the call or outside the if")
		return
	}
	at, ok := anchor{}, true
	if !plain {
		if at, ok = t.hoistAnchor(call); !ok {
			fail("there is no place for it before the if")
			return
		}
	}
	t.replaceNode(decl, "")
	t.replaceRange(call.Fun.End(), call.Lparen+1, "["+ty+"](")
	t.replaceRange(call.Args[0].End(), call.Rparen, "")
	switch {
	case !plain:
		okName := t.freshName(call, "ok")
		t.orderBefore(call, at)
		t.edFor(call).hoistDecl(t.off(at.pos), at.key, t.off(call.Pos()), t.off(call.End()), okName, id.Name+", "+okName)
	case ifs != nil:
		okName := t.freshName(call, "ok")
		t.insertAt(call.Pos(), id.Name+", "+okName+" := ")
		t.insertAt(call.End(), "; "+okName)
	default:
		t.insertAt(stmt.Pos(), id.Name+", ")
	}
}

// declaresTarget reports whether statement d declares v alone, as
// "var v T" or with an initializer without effects ("v := &T{}", "var v
// = T{}", nil, a constant), and whether it has an initializer.
func (t *translator) declaresTarget(d ast.Stmt, v *types.Var) (declares, inited bool) {
	pure := func(e ast.Expr) bool {
		e = unparen(e)
		if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
			e = unparen(u.X)
		}
		switch x := e.(type) {
		case *ast.CompositeLit:
			for _, el := range x.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					el = kv.Value
				}
				if tv, ok := t.info.Types[el]; !ok || tv.Value == nil {
					return false
				}
			}
			return true
		case *ast.BasicLit:
			return true
		case *ast.Ident:
			return isNilExpr(t, x) || t.isConstIdent(x)
		}
		return false
	}
	switch d := d.(type) {
	case *ast.DeclStmt:
		gd, ok := d.Decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR || len(gd.Specs) != 1 {
			return false, false
		}
		vs := gd.Specs[0].(*ast.ValueSpec)
		if len(vs.Names) != 1 || t.info.Defs[vs.Names[0]] != v {
			return false, false
		}
		switch len(vs.Values) {
		case 0:
			return true, false
		case 1:
			return pure(vs.Values[0]), true
		}
	case *ast.AssignStmt:
		if d.Tok != token.DEFINE || len(d.Lhs) != 1 || len(d.Rhs) != 1 {
			return false, false
		}
		if id, ok := d.Lhs[0].(*ast.Ident); !ok || t.info.Defs[id] != v {
			return false, false
		}
		return pure(d.Rhs[0]), true
	}
	return false, false
}

// unwrapAssert finds, in an Unwrap method's body, the one statement
// `v, ok := recv.F.(error)` (a borrowing comma-ok assertion on a field
// of the receiver, 0005; singleflight's panicError) whose v and ok are
// not assigned again: v refers to the field's error, or to a nil error
// when the assertion fails (0072 decision 7i).
func (t *translator) unwrapAssert(fd *ast.FuncDecl, recv *types.Var) (v, ok *types.Var) {
	if recv == nil {
		return nil, nil
	}
	count := 0
	for _, st := range fd.Body.List {
		as, isAs := st.(*ast.AssignStmt)
		if !isAs || as.Tok != token.DEFINE || len(as.Lhs) != 2 || len(as.Rhs) != 1 {
			continue
		}
		ta, isTA := unparen(as.Rhs[0]).(*ast.TypeAssertExpr)
		if !isTA || ta.Type == nil || !isErrorType(t.info.TypeOf(ta.Type)) {
			continue
		}
		se, isSel := unparen(ta.X).(*ast.SelectorExpr)
		if !isSel || t.varOf(se.X) != recv {
			continue
		}
		v, _ = t.info.Defs[as.Lhs[0].(*ast.Ident)].(*types.Var)
		ok, _ = t.info.Defs[as.Lhs[1].(*ast.Ident)].(*types.Var)
		count++
	}
	if count != 1 || v == nil || ok == nil {
		return nil, nil
	}
	again := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		as, isAs := n.(*ast.AssignStmt)
		if !isAs || as.Tok == token.DEFINE {
			return true
		}
		for _, l := range as.Lhs {
			if w := t.varOf(l); w == v || w == ok {
				again = true
			}
		}
		return true
	})
	if again {
		return nil, nil
	}
	return v, ok
}

// failReturn reports whether r is the only statement of `if !ok { ... }`
// (no else), so it runs only when the assertion failed.
func (t *translator) failReturn(r *ast.ReturnStmt, ok *types.Var) bool {
	blk, isBlk := t.parent[r].(*ast.BlockStmt)
	if !isBlk || len(blk.List) != 1 {
		return false
	}
	is, isIf := t.parent[blk].(*ast.IfStmt)
	if !isIf || is.Else != nil || is.Body != blk {
		return false
	}
	u, isNot := unparen(is.Cond).(*ast.UnaryExpr)
	return isNot && u.Op == token.NOT && t.varOf(u.X) == ok
}

// unwrapMethodCall reports whether call is x.Unwrap() of a method
// genUnwrapMethod rewrites to return ref[error] (a declared Unwrap()
// error of an error type of the program).
func (t *translator) unwrapMethodCall(call *ast.CallExpr) bool {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Unwrap" || len(call.Args) != 0 {
		return false
	}
	fn, ok := t.info.Uses[sel.Sel].(*types.Func)
	if !ok || t.funcs[fn] == nil {
		return false
	}
	sig := fn.Type().(*types.Signature)
	if sig.Recv() == nil || sig.Results().Len() != 1 || !isErrorType(sig.Results().At(0).Type()) {
		return false
	}
	obj, _, _ := types.LookupFieldOrMethod(sig.Recv().Type(), true, fn.Pkg(), "Error")
	return obj != nil
}

// genErrorValueCompare converts the concrete operand of err == v (Go's
// comparison of an interface with a value of a type implementing it) to
// an error: err == error(v), which GBC compares as Go's == of two
// interfaces (gbc_err_eq). Only values of a basic underlying type are
// converted (a copy, or a clone of a string); others are left to the
// checker's "mismatched types".
func (t *translator) genErrorValueCompare(n *ast.BinaryExpr) {
	if n.Op != token.EQL && n.Op != token.NEQ {
		return
	}
	xt, yt := t.info.TypeOf(n.X), t.info.TypeOf(n.Y)
	if xt == nil || yt == nil {
		return
	}
	side, st := n.Y, yt
	if !isErrorType(xt) {
		if !isErrorType(yt) {
			return
		}
		side, st = n.X, xt
	}
	if types.IsInterface(st) {
		return
	}
	b, ok := st.Underlying().(*types.Basic)
	if !ok || b.Info()&types.IsUntyped != 0 {
		return
	}
	if b.Info()&types.IsString != 0 && t.info.Types[side].Value == nil {
		t.wrapNode(side, "error(clone(", "))", lvAdapt)
		return
	}
	t.wrapNode(side, "error(", ")", lvAdapt)
}
