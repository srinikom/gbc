package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Flag values (docs/design/0037-utility-packages.md, amendment, decision
// 4): Go's flag.String (and Int, Bool, ..., and the FlagSet methods)
// return a *T the flag set writes when it parses; GBC's return a
// flag.Ptr[T], a handle the flag set and the program share. A variable
// holding one is used as *p (lowered to p.Get()) or assigned through as
// *p = v (p.Set(v)); any other use is reported. A variable bound by
// flag.StringVar(&v, ...) (and the other XxxVar) is declared as a
// handle, flag.NewPtr[T](initial); its reads become v.Get(), its
// assignments v.Set(x) and &v in the XxxVar call v.Share().

// flagKinds are the flag constructors, by the name of the result kind.
var flagKinds = map[string]bool{
	"String": true, "Int": true, "Int64": true, "Uint": true, "Uint64": true,
	"Bool": true, "Float64": true, "Duration": true,
}

// flagCall reports whether call calls flag.<name> or (*flag.FlagSet).<name>
// for one of the flag kinds (var: its XxxVar form).
func (t *translator) flagCall(call *ast.CallExpr, isVar bool) bool {
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "flag" {
		return false
	}
	name := fn.Name()
	if isVar {
		base, ok := strings.CutSuffix(name, "Var")
		return ok && flagKinds[base]
	}
	return flagKinds[name]
}

// planFlagPtrs finds the handle variables (results of the flag
// constructors) and the variables XxxVar binds, before modes are
// inferred: neither is a Go pointer variable in GBC.
func (t *translator) planFlagPtrs() {
	t.flagPtrs = map[*types.Var]string{}
	t.flagBound = map[*types.Var]string{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if n.Tok != token.DEFINE || len(n.Lhs) != len(n.Rhs) {
					return true
				}
				for i, r := range n.Rhs {
					if call, ok := unparen(r).(*ast.CallExpr); ok && t.flagCall(call, false) {
						if id, ok := n.Lhs[i].(*ast.Ident); ok {
							if v, ok := t.info.Defs[id].(*types.Var); ok {
								t.flagPtrs[v] = t.calleeFunc(call).Name()
							}
						}
					}
				}
			case *ast.ValueSpec:
				if n.Type != nil || len(n.Names) != len(n.Values) {
					return true
				}
				for i, r := range n.Values {
					if call, ok := unparen(r).(*ast.CallExpr); ok && t.flagCall(call, false) {
						if v, ok := t.info.Defs[n.Names[i]].(*types.Var); ok {
							t.flagPtrs[v] = t.calleeFunc(call).Name()
						}
					}
				}
			case *ast.CallExpr:
				if !t.flagCall(n, true) || len(n.Args) == 0 {
					return true
				}
				if u, ok := unparen(n.Args[0]).(*ast.UnaryExpr); ok && u.Op == token.AND {
					if id, ok := unparen(u.X).(*ast.Ident); ok {
						if v, ok := t.info.Uses[id].(*types.Var); ok && !v.IsField() {
							t.flagBound[v] = t.calleeFunc(n).Name()
						}
					}
				}
			}
			return true
		})
	}
}

// isFlagVar reports whether v is a flag handle or a variable XxxVar
// binds (the translator leaves its uses to genFlagPtrs).
func (t *translator) isFlagVar(v *types.Var) bool {
	return v != nil && (t.flagPtrs[v] != "" || t.flagBound[v] != "")
}

// flagZero is the Go zero value of a flag variable's type.
func flagZero(ty types.Type) string {
	b, ok := ty.Underlying().(*types.Basic)
	if !ok {
		return ""
	}
	switch {
	case b.Info()&types.IsString != 0:
		return `""`
	case b.Info()&types.IsBoolean != 0:
		return "false"
	case b.Info()&types.IsNumeric != 0:
		return "0"
	}
	return ""
}

func (t *translator) genFlagPtrs(f *ast.File) {
	if len(t.flagPtrs) == 0 && len(t.flagBound) == 0 {
		return
	}
	qual := func(p *types.Package) string {
		if p == t.pkg {
			return ""
		}
		return p.Name()
	}
	// declarations of bound variables
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GenDecl:
			if n.Tok != token.VAR {
				return true
			}
			for _, s := range n.Specs {
				vs := s.(*ast.ValueSpec)
				for i, nm := range vs.Names {
					v, _ := t.info.Defs[nm].(*types.Var)
					if v == nil || t.flagBound[v] == "" {
						continue
					}
					if len(vs.Names) != 1 {
						t.errorf(nm.Pos(), "declare %s on its own: flag.%s binds it (it becomes a flag.Ptr handle in GBC)", nm.Name, t.flagBound[v])
						continue
					}
					init := flagZero(v.Type())
					if i < len(vs.Values) {
						init = t.srcOf(vs.Values[i])
					}
					if init == "" {
						t.errorf(nm.Pos(), "%s has type %s, which a flag cannot hold", nm.Name, v.Type())
						continue
					}
					t.replaceRange(vs.Pos(), vs.End(), nm.Name+" = flag.NewPtr["+types.TypeString(v.Type(), qual)+"]("+init+")")
				}
			}
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE || len(n.Lhs) != 1 || len(n.Rhs) != 1 {
				return true
			}
			id, _ := n.Lhs[0].(*ast.Ident)
			if id == nil {
				return true
			}
			if v, _ := t.info.Defs[id].(*types.Var); v != nil && t.flagBound[v] != "" {
				t.replaceRange(n.Rhs[0].Pos(), n.Rhs[0].End(), "flag.NewPtr["+types.TypeString(v.Type(), qual)+"]("+t.srcOf(n.Rhs[0])+")")
				t.handledFlag[n.Rhs[0]] = true
			}
		}
		return true
	})
	// uses
	ast.Inspect(f, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && t.handledFlag[e] {
			return false
		}
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, _ := t.info.Uses[id].(*types.Var)
		if v == nil {
			return true
		}
		switch {
		case t.flagPtrs[v] != "":
			t.genFlagPtrUse(id, t.flagPtrs[v])
		case t.flagBound[v] != "":
			t.genFlagBoundUse(id, t.flagBound[v])
		}
		return true
	})
}

// genFlagPtrUse lowers a use of a flag handle p: *p and *p = x.
func (t *translator) genFlagPtrUse(id *ast.Ident, ctor string) {
	var at ast.Node = id
	for {
		if p, ok := t.parent[at].(*ast.ParenExpr); ok {
			at = p
			continue
		}
		break
	}
	star, ok := t.parent[at].(*ast.StarExpr)
	if !ok {
		t.errorf(id.Pos(), "%s is a flag value (flag.%s returns a handle in GBC): use it only as *%s, where it is read or set", id.Name, ctor, id.Name)
		return
	}
	var outer ast.Node = star
	for {
		if p, ok := t.parent[outer].(*ast.ParenExpr); ok {
			outer = p
			continue
		}
		break
	}
	if as, ok := t.parent[outer].(*ast.AssignStmt); ok {
		for _, l := range as.Lhs {
			if l != outer {
				continue
			}
			if as.Tok != token.ASSIGN && len(as.Lhs) == 1 {
				op := strings.TrimSuffix(as.Tok.String(), "=")
				t.errorf(id.Pos(), "write *%s = *%s %s value (a flag value is set through its handle in GBC)", id.Name, id.Name, op)
				return
			}
			if as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
				t.errorf(id.Pos(), "write *%s = value as a statement of its own (a flag value is set through its handle in GBC)", id.Name)
				return
			}
			t.replaceRange(as.Pos(), as.Rhs[0].Pos(), id.Name+".Set(")
			t.insertAt(as.Rhs[0].End(), ")")
			return
		}
	}
	if inc, ok := t.parent[outer].(*ast.IncDecStmt); ok && inc.X == outer {
		t.errorf(id.Pos(), "write *%s = *%s %s 1 (a flag value is set through its handle in GBC)", id.Name, id.Name, inc.Tok.String()[:1])
		return
	}
	if u, ok := t.parent[outer].(*ast.UnaryExpr); ok && u.Op == token.AND {
		t.errorf(id.Pos(), "the address of *%s cannot be taken: a flag value is read with *%s", id.Name, id.Name)
		return
	}
	t.replaceRange(star.Pos(), star.X.Pos(), "")
	t.insertAt(star.End(), ".Get()")
}

// genFlagBoundUse lowers a use of a variable XxxVar binds.
func (t *translator) genFlagBoundUse(id *ast.Ident, fn string) {
	var at ast.Node = id
	for {
		if p, ok := t.parent[at].(*ast.ParenExpr); ok {
			at = p
			continue
		}
		break
	}
	switch p := t.parent[at].(type) {
	case *ast.UnaryExpr:
		if p.Op == token.AND {
			if call, ok := t.parent[p].(*ast.CallExpr); ok && t.flagCall(call, true) && len(call.Args) > 0 && unparen(call.Args[0]) == ast.Expr(p) {
				t.replaceRange(p.Pos(), p.End(), id.Name+".Share()")
				return
			}
			t.errorf(id.Pos(), "the address of %s cannot be taken: flag.%s binds it (a flag.Ptr handle in GBC)", id.Name, fn)
			return
		}
	case *ast.AssignStmt:
		for _, l := range p.Lhs {
			if l != at {
				continue
			}
			if p.Tok != token.ASSIGN && len(p.Lhs) == 1 {
				op := strings.TrimSuffix(p.Tok.String(), "=")
				t.errorf(id.Pos(), "write %s = %s %s value (flag.%s binds %s)", id.Name, id.Name, op, fn, id.Name)
				return
			}
			if p.Tok != token.ASSIGN || len(p.Lhs) != 1 || len(p.Rhs) != 1 {
				t.errorf(id.Pos(), "write %s = value as a statement of its own (flag.%s binds %s)", id.Name, fn, id.Name)
				return
			}
			t.replaceRange(p.Pos(), p.Rhs[0].Pos(), id.Name+".Set(")
			t.insertAt(p.Rhs[0].End(), ")")
			return
		}
	case *ast.IncDecStmt:
		t.errorf(id.Pos(), "write %s = %s %s 1 (flag.%s binds %s)", id.Name, id.Name, p.Tok.String()[:1], fn, id.Name)
		return
	}
	t.insertAt(id.End(), ".Get()")
}
