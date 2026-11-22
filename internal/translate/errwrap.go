package translate

import (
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
			// errors.Unwrap(x) == nil: compare what the borrow designates
			for _, side := range []ast.Expr{n.X, n.Y} {
				if call, ok := unparen(side).(*ast.CallExpr); ok && t.isErrorsFunc(call, "Unwrap") && (n.Op == token.EQL || n.Op == token.NEQ) {
					t.wrapNode(side, "(*", ")", lvDeref)
				}
			}
		case *ast.CallExpr:
			if t.isErrorsFunc(n, "As") {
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
// target must be used only inside the if (or after the assignment).
func (t *translator) genErrorsAs(call *ast.CallExpr) {
	fail := func(why string) {
		t.errorf(call.Pos(), "errors.As(err, &target) is translated only right after \"var target T\" as the whole if condition or the value of ok := ...; %s (GBC: target, ok := errors.As[T](&err))", why)
	}
	if len(call.Args) != 2 {
		fail("wrong argument count")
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
	// the statement using the call, and the one before it
	var stmt ast.Stmt
	var ifs *ast.IfStmt
	var okName string
	switch p := t.parent[call].(type) {
	case *ast.IfStmt:
		if p.Cond != call || p.Init != nil {
			fail("the if has an init statement or a larger condition")
			return
		}
		stmt, ifs = p, p
	case *ast.AssignStmt:
		if p.Tok != token.DEFINE || len(p.Lhs) != 1 || len(p.Rhs) != 1 {
			fail("not ok := errors.As(...)")
			return
		}
		okID, _ := p.Lhs[0].(*ast.Ident)
		if okID == nil {
			fail("not ok := errors.As(...)")
			return
		}
		stmt, okName = p, okID.Name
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
	var decl *ast.DeclStmt
	if idx > 0 {
		decl, _ = block.List[idx-1].(*ast.DeclStmt)
	}
	declares := false
	if decl != nil {
		if gd, ok := decl.Decl.(*ast.GenDecl); ok && gd.Tok == token.VAR && len(gd.Specs) == 1 {
			vs := gd.Specs[0].(*ast.ValueSpec)
			declares = len(vs.Names) == 1 && len(vs.Values) == 0 && t.info.Defs[vs.Names[0]] == tv
		}
	}
	if !declares {
		fail("the target is not declared by the statement just before")
		return
	}
	// other uses of target: only inside the if body (if form) or after the
	// assignment (assignment form)
	bad := false
	ast.Inspect(block, func(n ast.Node) bool {
		x, ok := n.(*ast.Ident)
		if !ok || x == id || t.info.Uses[x] != tv {
			return true
		}
		if ifs != nil && !(x.Pos() >= ifs.Body.Pos() && x.End() <= ifs.Body.End()) {
			bad = true
		}
		if ifs == nil && x.Pos() < stmt.End() {
			bad = true
		}
		return true
	})
	if bad {
		fail("target is used outside the if body")
		return
	}
	ty := t.gbcType(tv.Type())
	t.replaceNode(decl, "")
	t.replaceRange(call.Fun.End(), call.Lparen+1, "["+ty+"](")
	t.replaceRange(call.Args[0].End(), call.Rparen, "")
	if ifs != nil {
		okName = t.freshName(call, "ok")
		t.insertAt(call.Pos(), id.Name+", "+okName+" := ")
		t.insertAt(call.End(), "; "+okName)
	} else {
		t.insertAt(stmt.Pos(), id.Name+", ")
	}
	_ = okName
}
