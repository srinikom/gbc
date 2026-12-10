package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Nil library pointers (maintenance fix of 2026-12-10). GBC's library
// hands most Go library pointers out as values (stdPtr: a Go
// *bufio.Writer is a bufio.Writer), and a value is never nil. A Go local
// declared without a value, var w *bufio.Writer, is nil until assigned:
// translated as it is, the GBC program would use a zero bufio.Writer
// where Go dereferences nil and panics. So such a local must be assigned
// on every path before any use (a definite-assignment scan in source
// order, conservative: a loop body may not run, a goto target is entered
// unassigned, a closure reads at its creation); any other use is
// rejected. Storing nil later (w = nil, comparisons with nil) is
// rejected by GBC's type check of the translation. Library types whose
// methods accept a nil receiver (ref[T, nil]) are stdBoxed instead, so
// nil stays nil (TestNilableStdTypesBoxed). errors.As targets are the
// errors.As rewrite's (errwrap.go).

// checkNilStdLocals rejects the uses of nil library-pointer locals.
func (t *translator) checkNilStdLocals() {
	for _, f := range t.files {
		gotos := map[string]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if b, ok := n.(*ast.BranchStmt); ok && b.Tok == token.GOTO && b.Label != nil {
				gotos[b.Label.Name] = true
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			var list []ast.Stmt
			switch b := n.(type) {
			case *ast.BlockStmt:
				list = b.List
			case *ast.CaseClause:
				list = b.Body
			case *ast.CommClause:
				list = b.Body
			default:
				return true
			}
			for i, s := range list {
				for _, v := range t.nilStdDecls(s) {
					sc := &nilScan{t: t, v: v, gotos: gotos}
					sc.stmts(list[i+1:], false)
				}
			}
			return true
		})
	}
}

// nilStdDecls are the variables of a library-pointer type that s
// declares without a value (and that are not errors.As targets).
func (t *translator) nilStdDecls(s ast.Stmt) []*types.Var {
	ds, ok := s.(*ast.DeclStmt)
	if !ok {
		return nil
	}
	gd, ok := ds.Decl.(*ast.GenDecl)
	if !ok || gd.Tok != token.VAR {
		return nil
	}
	var out []*types.Var
	for _, sp := range gd.Specs {
		vs, ok := sp.(*ast.ValueSpec)
		if !ok || len(vs.Values) > 0 {
			continue
		}
		for _, n := range vs.Names {
			v, _ := t.info.Defs[n].(*types.Var)
			if v != nil && t.stdPtr(v.Type()) && !t.errorsAsTarget(v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// errorsAsTarget reports whether &v is passed to errors.As.
func (t *translator) errorsAsTarget(v *types.Var) bool {
	for _, u := range t.uses[v] {
		ue, ok := t.parent[u].(*ast.UnaryExpr)
		if !ok || ue.Op != token.AND {
			continue
		}
		if call, ok := t.parent[ue].(*ast.CallExpr); ok && t.isErrorsFunc(call, "As") {
			return true
		}
	}
	return false
}

// nilScan follows one nil library-pointer local through the statements
// after its declaration.
type nilScan struct {
	t     *translator
	v     *types.Var
	gotos map[string]bool
	done  bool // reported (once per variable)
}

// stmts scans a statement list entered with v assigned (a) or not, and
// reports whether v is assigned when the list completes (true when it
// cannot complete normally).
func (s *nilScan) stmts(list []ast.Stmt, a bool) bool {
	for _, st := range list {
		a = s.stmt(st, a)
	}
	return a
}

func (s *nilScan) stmt(st ast.Stmt, a bool) bool {
	if l, ok := st.(*ast.LabeledStmt); ok {
		if s.gotos[l.Label.Name] {
			a = false // a goto may enter here before the assignment
		}
		return s.stmt(l.Stmt, a)
	}
	if st == nil {
		return a
	}
	if a || s.done {
		return true // assigned stays assigned: nil is never stored again
	}
	switch st := st.(type) {
	case *ast.AssignStmt:
		for _, r := range st.Rhs {
			s.reads(r)
		}
		for _, l := range st.Lhs {
			if s.isV(l) {
				a = true
				continue
			}
			s.reads(l)
		}
		return a
	case *ast.BlockStmt:
		return s.stmts(st.List, a)
	case *ast.IfStmt:
		a = s.stmt(st.Init, a)
		if a {
			return true
		}
		s.reads(st.Cond)
		then := s.stmts(st.Body.List, a)
		els := a
		if st.Else != nil {
			els = s.stmt(st.Else, a)
		}
		return then && els
	case *ast.ForStmt:
		a = s.stmt(st.Init, a)
		if a {
			return true
		}
		s.reads(st.Cond)
		s.stmt(st.Post, s.stmts(st.Body.List, a))
		return a // the body may not run
	case *ast.RangeStmt:
		s.reads(st.X)
		in := a
		if st.Tok == token.ASSIGN && (s.isV(st.Key) || s.isV(st.Value)) {
			in = true
		} else {
			s.reads(st.Key)
			s.reads(st.Value)
		}
		s.stmts(st.Body.List, in)
		return a
	case *ast.SwitchStmt:
		a = s.stmt(st.Init, a)
		if a {
			return true
		}
		s.reads(st.Tag)
		return s.clauses(st.Body, a)
	case *ast.TypeSwitchStmt:
		a = s.stmt(st.Init, a)
		if a {
			return true
		}
		s.stmt(st.Assign, a) // reads only: its target is the switch's own
		return s.clauses(st.Body, a)
	case *ast.SelectStmt:
		all := true
		for _, c := range st.Body.List {
			cc := c.(*ast.CommClause)
			in := s.stmt(cc.Comm, a)
			all = s.stmts(cc.Body, in) && all
		}
		return all
	case *ast.ReturnStmt:
		for _, r := range st.Results {
			s.reads(r)
		}
		return true
	case *ast.ExprStmt:
		s.reads(st.X)
		if call, ok := unparen(st.X).(*ast.CallExpr); ok && s.t.isBuiltinCall(call, "panic") {
			return true
		}
		return a
	default:
		s.reads(st)
		return a
	}
}

// clauses scans a switch's clauses: v is assigned after the switch if
// there is a default clause and every clause assigns it.
func (s *nilScan) clauses(body *ast.BlockStmt, a bool) bool {
	all, dflt := true, false
	for _, c := range body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			dflt = true
		}
		for _, e := range cc.List {
			s.reads(e)
		}
		all = s.stmts(cc.Body, a) && all
	}
	return dflt && all
}

func (s *nilScan) isV(e ast.Expr) bool {
	id, ok := unparen(e).(*ast.Ident)
	return ok && (s.t.info.Uses[id] == s.v || s.t.info.Defs[id] == s.v)
}

// reads reports the first use of v in n, made while v is nil in Go.
func (s *nilScan) reads(n ast.Node) {
	if n == nil || s.done {
		return
	}
	ast.Inspect(n, func(x ast.Node) bool {
		if s.done {
			return false
		}
		id, ok := x.(*ast.Ident)
		if !ok || s.t.info.Uses[id] != s.v {
			return true
		}
		s.done = true
		elem := s.v.Type().(*types.Pointer).Elem()
		s.t.errorf(id.Pos(), "%s may be nil here (it is declared without a value and not assigned on every path before this use), but GBC's library holds a %s as a value, which is never nil: assign %s before its first use or declare it with its value", s.v.Name(), s.t.gbcType(elem), s.v.Name())
		return false
	})
}
