package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Borrowing structs across functions
// (docs/design/0052-owning-struct-fields.md decision 3).
//
// Parameters of type *S (S a borrowing struct) are borrowed like
// receivers (ref[S] / mut[S], lifetimes elided) and S parameters are
// values. A function whose *S result is always an &S{...} literal or a
// local box (below) returns S by value; one whose every return is a
// literal is a constructor as for //gbc:borrows (0040): the parameters
// stored into its literals take the struct's lifetime. Where Go holds a
// *S the GBC program then holds a value (a local box x := &S{...}, or a
// variable receiving such a result), so the variable is used only as
// x.f, x.M(...), *x (a copy, for a Copy S), as an argument for a *S
// parameter (lent: &x, mut(x)), or returned whole by such a function:
// any other use would not share Go's state.

// valueResult is a function returning *S that returns S by value.
type valueResult struct {
	bs    *types.TypeName
	decl  *ast.FuncDecl
	ctor  bool // every return is a literal
	field *ast.Field
}

// boxLit is the S literal of x := &S{...} if v is declared so.
func (t *translator) boxLit(v *types.Var) *ast.CompositeLit {
	node, _, init := t.declOf(v)
	as, ok := node.(*ast.AssignStmt)
	if !ok || init == nil || len(as.Lhs) != 1 {
		return nil
	}
	ue, ok := unparen(init).(*ast.UnaryExpr)
	if !ok || ue.Op != token.AND {
		return nil
	}
	cl, _ := unparen(ue.X).(*ast.CompositeLit)
	return cl
}

// ptrResultOK reports whether every return of fd's single *S result is
// &S{...} or a local box of S, and whether all are literals.
func (t *translator) ptrResultOK(fd *ast.FuncDecl, obj *types.TypeName) (ok, lits bool) {
	if fd == nil || fd.Body == nil || fd.Type.Results == nil || len(fd.Type.Results.List) != 1 {
		return false, false
	}
	if rt := t.typeOf(fd.Type.Results.List[0].Type); !isStructOf(rt, obj) || !t.isBox(rt) {
		return false, false // the result is not *S
	}
	ok, lits = true, true
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch r := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(r.Results) != 1 {
				ok = false
				return false
			}
			if t.ctorLit(r.Results[0], obj, true) != nil {
				return true
			}
			lits = false
			v := t.varOf(r.Results[0])
			if v == nil || !t.inFunc(v, fd) {
				ok = false
				return false
			}
			if cl := t.boxLit(v); cl == nil || !isStructOf(t.typeOf(cl), obj) {
				ok = false
			}
		}
		return true
	})
	return ok, lits
}

// inFunc reports whether v is declared in fd's body.
func (t *translator) inFunc(v *types.Var, fd *ast.FuncDecl) bool {
	return fd.Body != nil && v.Pos() >= fd.Body.Pos() && v.Pos() < fd.Body.End()
}

// borrowCopy reports whether values of the borrowing struct bs are Copy
// in GBC: shared borrowing fields and Copy other fields.
func (t *translator) borrowCopy(bs *borrowStruct) bool {
	st := bs.obj.Type().Underlying().(*types.Struct)
	for i := 0; i < st.NumFields(); i++ {
		if m, isB := bs.fields[i]; isB {
			if m != mView && m != mRef {
				return false
			}
			continue
		}
		if !isCopy(st.Field(i).Type()) {
			return false
		}
	}
	return true
}

// lifeNameTaken reports whether a parameter or type parameter of fd is
// named like one of obj's lifetimes (the constructor form would clash).
func (t *translator) lifeNameTaken(fd *ast.FuncDecl, obj *types.TypeName) bool {
	lists := []*ast.FieldList{fd.Type.Params, fd.Type.TypeParams, fd.Type.Results}
	for _, fl := range lists {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			for _, n := range f.Names {
				for _, l := range t.lifeNames(obj) {
					if n.Name == l {
						return true
					}
				}
			}
		}
	}
	return false
}

// planValueVars finds the functions returning S by value, the local
// boxes and the variables holding their results, and checks every use of
// those variables (after the borrowing structs are decided).
func (t *translator) planValueVars() {
	t.valueResults = map[*types.Func]*valueResult{}
	t.valueVars = map[*types.Var]*types.TypeName{}
	t.valueBoxes = map[*ast.UnaryExpr]bool{}
	t.valueDerefs = map[*ast.StarExpr]bool{}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		sig := fn.Type().(*types.Signature)
		if sig.Results().Len() != 1 || t.borrowCtors[fn] != nil {
			continue
		}
		p, ok := sig.Results().At(0).Type().(*types.Pointer)
		if !ok {
			continue
		}
		n, ok := p.Elem().(*types.Named)
		if !ok || t.borrowStructs[n.Obj()] == nil {
			continue
		}
		ok, lits := t.ptrResultOK(fd, n.Obj())
		if !ok {
			continue // reported by analyzeBorrowing
		}
		if bs := t.borrowStructs[n.Obj()]; bs != nil && len(bs.boxes) > 0 {
			lits = false // parameters stored in its box fields' literals: elided (0052 decision 5)
		}
		t.valueResults[fn] = &valueResult{bs: n.Obj(), decl: fd, ctor: lits, field: fd.Type.Results.List[0]}
		if lits && fd.Recv == nil && fd.Type.TypeParams == nil && !t.lifeNameTaken(fd, n.Obj()) {
			t.borrowCtors[fn] = &borrowCtor{bs: n.Obj(), decl: fd, ptr: true, inferred: true}
		}
	}
	okCalls := map[*ast.CallExpr]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok || as.Tok != token.DEFINE || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
				return true
			}
			id, _ := as.Lhs[0].(*ast.Ident)
			v, _ := t.info.Defs[id].(*types.Var)
			if v == nil {
				return true
			}
			switch r := unparen(as.Rhs[0]).(type) {
			case *ast.UnaryExpr:
				cl, ok := unparen(r.X).(*ast.CompositeLit)
				if !ok || r.Op != token.AND {
					return true
				}
				if nt, ok := t.typeOf(cl).(*types.Named); ok && t.borrowStructs[nt.Obj()] != nil {
					if t.callbackBoxVar(v, nt.Obj()) {
						return true // an I[_] callback argument: a box (0073 decision 7)
					}
					t.valueBoxes[r] = true
					t.valueVars[v] = nt.Obj()
				}
			case *ast.CallExpr:
				if vr := t.valueResults[t.calleeFunc(r)]; vr != nil {
					t.valueVars[v] = vr.bs
					okCalls[r] = true
				}
			}
			return true
		})
	}
	// calls of value-result functions elsewhere
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || okCalls[call] {
				return true
			}
			vr := t.valueResults[t.calleeFunc(call)]
			if vr == nil {
				return true
			}
			switch p := t.parent[call].(type) {
			case *ast.SelectorExpr:
				return true // f(...).M(), f(...).f
			case *ast.ExprStmt:
				return true
			case *ast.ReturnStmt:
				if r := t.valueResults[t.enclosingFuncObj(p)]; r != nil && r.bs == vr.bs {
					return true
				}
			}
			t.errorf(call.Pos(), "%s returns a %s by value in GBC (%s borrows): keep its result in one variable, v := %s(...), and use it as v.field, v.Method(...) or an argument for a *%s parameter", t.calleeFunc(call).Name(), vr.bs.Name(), vr.bs.Name(), t.calleeFunc(call).Name(), vr.bs.Name())
			return true
		})
	}
	var vs []*types.Var
	for v := range t.valueVars {
		vs = append(vs, v)
	}
	sortVars(vs)
	for _, v := range vs {
		obj := t.valueVars[v]
		bs := t.borrowStructs[obj]
		for _, u := range t.uses[v] {
			if t.valueUseOK(u, v, bs) {
				continue
			}
			t.errorf(u.Pos(), "%s holds a %s by value in GBC (%s borrows), where Go holds a pointer: use it only as %s.field, %s.Method(...), *%s, or an argument for a *%s parameter, so no copy has to share Go's state", v.Name(), obj.Name(), obj.Name(), v.Name(), v.Name(), v.Name(), obj.Name())
		}
	}
}

// valueUseOK checks one use of a value variable (planValueVars).
func (t *translator) valueUseOK(u *ast.Ident, v *types.Var, bs *borrowStruct) bool {
	switch p := t.parent[u].(type) {
	case *ast.SelectorExpr:
		return p.X == ast.Expr(u)
	case *ast.StarExpr:
		if t.borrowCopy(bs) {
			t.valueDerefs[p] = true
			return true
		}
	case *ast.CallExpr:
		sig, ok := t.typeOf(p.Fun).(*types.Signature)
		if !ok {
			return false
		}
		for i, a := range p.Args {
			if a == ast.Expr(u) && i < sig.Params().Len() && !(sig.Variadic() && i >= sig.Params().Len()-1) {
				return isStructOf(sig.Params().At(i).Type(), bs.obj) && t.isBox(sig.Params().At(i).Type())
			}
		}
	case *ast.ReturnStmt:
		r := t.valueResults[t.enclosingFuncObj(p)]
		return r != nil && r.bs == bs.obj && len(p.Results) == 1
	}
	return false
}

// genValueVars strips the & of local boxes and the * of copies of value
// variables, and gives value-result functions their S result.
func (t *translator) genValueVars(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.UnaryExpr:
			if t.valueBoxes[n] {
				t.replaceRange(n.Pos(), n.X.Pos(), "")
			}
		case *ast.StarExpr:
			if t.valueDerefs[n] {
				t.replaceRange(n.Pos(), n.X.Pos(), "")
			}
		case *ast.FuncDecl:
			fn, _ := t.info.Defs[n.Name].(*types.Func)
			vr := t.valueResults[fn]
			if vr == nil || t.borrowCtors[fn] != nil {
				return true
			}
			star := vr.field.Type.(*ast.StarExpr)
			t.replaceRange(star.Pos(), star.X.Pos(), "")
			ast.Inspect(n.Body, func(x ast.Node) bool {
				switch r := x.(type) {
				case *ast.FuncLit:
					return false
				case *ast.ReturnStmt:
					if u, ok := unparen(r.Results[0]).(*ast.UnaryExpr); ok && u.Op == token.AND {
						t.replaceRange(u.Pos(), u.X.Pos(), "")
					}
				}
				return true
			})
		}
		return true
	})
}

// enclosingFuncObj is the declared function containing n.
func (t *translator) enclosingFuncObj(n ast.Node) *types.Func {
	fd := t.enclosingFunc(n)
	if fd == nil {
		return nil
	}
	fn, _ := t.info.Defs[fd.Name].(*types.Func)
	return fn
}

func sortVars(vs []*types.Var) {
	sort.Slice(vs, func(i, j int) bool { return vs[i].Pos() < vs[j].Pos() })
}

// structSigOK reports whether the borrowing-struct type expression at, a
// parameter or result of fd, translates with elided lifetimes: any
// parameter, an S result, and a *S result whose returns ptrResultOK
// accepts.
func (t *translator) structSigOK(fd *ast.FuncDecl, at ast.Node, fl string, obj *types.TypeName) bool {
	if fl == "param" {
		return true
	}
	n := at
	star := false
	if s, ok := t.parent[n].(*ast.StarExpr); ok {
		n, star = s, true
	}
	field, ok := t.parent[n].(*ast.Field)
	if !ok || t.parent[field] != ast.Node(fd.Type.Results) || len(fd.Type.Results.List) != 1 || len(field.Names) > 1 {
		return false
	}
	if !star {
		return true
	}
	ok, _ = t.ptrResultOK(fd, obj)
	return ok
}

// valueBoxOK reports whether &S{...} (u) is a local box (x := &S{...})
// or returned by a function returning S by value.
func (t *translator) valueBoxOK(u *ast.UnaryExpr, obj *types.TypeName) bool {
	switch p := t.parent[u].(type) {
	case *ast.AssignStmt:
		_, isID := p.Lhs[0].(*ast.Ident)
		return p.Tok == token.DEFINE && len(p.Lhs) == 1 && len(p.Rhs) == 1 && isID
	case *ast.ReturnStmt:
		ok, _ := t.ptrResultOK(t.enclosingFunc(u), obj)
		return ok
	}
	return false
}
