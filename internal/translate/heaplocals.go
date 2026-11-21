package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Heap locals (M37): Go moves a local variable to the heap when its
// address outlives the function,
//
//	p := person{name: name}
//	p.age = 42
//	return &p
//
// GBC's equivalent is an owned box: the variable is declared as a box
// (p := &person{...}, or new(T) for var p T), return &p becomes return p,
// field accesses and method calls stay as they are (they go through the
// box), and other uses of the value become (*p). Only the shape above is
// rewritten: a struct-typed local whose address is taken only in return
// statements; any other &p keeps the usual diagnostics.

// planHeapLocals finds the locals to box.
func (t *translator) planHeapLocals() {
	t.heapLocals = map[*types.Var]bool{}
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			cands := map[*types.Var]bool{}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				r, ok := n.(*ast.ReturnStmt)
				if !ok {
					return true
				}
				for _, res := range r.Results {
					if v := t.addrOfLocal(res); v != nil {
						cands[v] = true
					}
				}
				return true
			})
			for v := range cands {
				if t.heapLocalOK(fd, v) {
					t.heapLocals[v] = true
				}
			}
		}
	}
}

// addrOfLocal returns v for &v, v a struct-typed local variable declared
// in a function body (not a parameter, result or package variable).
func (t *translator) addrOfLocal(e ast.Expr) *types.Var {
	u, ok := unparen(e).(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return nil
	}
	id, ok := unparen(u.X).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := t.info.Uses[id].(*types.Var)
	if !ok || v.IsField() || t.isParamOrResult(v) || v.Parent() == nil || v.Parent().Parent() == types.Universe {
		return nil
	}
	if v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
		return nil
	}
	if _, ok := v.Type().Underlying().(*types.Struct); !ok {
		return nil
	}
	return v
}

func (t *translator) isParamOrResult(v *types.Var) bool {
	for _, fd := range t.funcs {
		for _, fl := range []*ast.FieldList{fd.Recv, fd.Type.Params, fd.Type.Results} {
			if fl == nil {
				continue
			}
			for _, field := range fl.List {
				for _, n := range field.Names {
					if t.info.Defs[n] == v {
						return true
					}
				}
			}
		}
	}
	return false
}

// heapLocalOK checks every use of v in fd: its declaration (p := T{...}
// or var p T), field selections and method calls, &p in a return
// statement, and plain reads of the value.
func (t *translator) heapLocalOK(fd *ast.FuncDecl, v *types.Var) bool {
	ok := true
	declared := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if !ok {
			return false
		}
		id, isId := n.(*ast.Ident)
		if !isId {
			return true
		}
		if t.info.Defs[id] == v {
			switch p := t.parent[id].(type) {
			case *ast.AssignStmt:
				ok = p.Tok == token.DEFINE && len(p.Lhs) == 1 && len(p.Rhs) == 1
			case *ast.ValueSpec:
				ok = len(p.Names) == 1 && len(p.Values) == 0 && p.Type != nil
			default:
				ok = false
			}
			declared = true
			return true
		}
		if t.info.Uses[id] != v {
			return true
		}
		switch p := t.parent[id].(type) {
		case *ast.SelectorExpr:
			ok = p.X == ast.Expr(id)
		case *ast.UnaryExpr:
			if p.Op == token.AND {
				_, ret := t.parent[p].(*ast.ReturnStmt)
				ok = ret
			}
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if l == ast.Expr(id) && p.Tok != token.ASSIGN {
					ok = false // p := ... redeclaration, p += ...
				}
			}
		case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt:
			ok = false
		}
		return true
	})
	return ok && declared
}

// genHeapLocals rewrites the planned locals in one file.
func (t *translator) genHeapLocals(f *ast.File) {
	if len(t.heapLocals) == 0 {
		return
	}
	ast.Inspect(f, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if v, ok := t.info.Defs[id].(*types.Var); ok && t.heapLocals[v] {
			switch p := t.parent[id].(type) {
			case *ast.AssignStmt:
				rhs := p.Rhs[0]
				if cl, ok := unparen(rhs).(*ast.CompositeLit); ok && cl.Type != nil {
					t.wrapNode(rhs, "&", "", lvClone+1)
				} else {
					name := t.boxHelper(v.Type())
					t.wrapNode(rhs, name+"(", ")", lvClone+1)
				}
			case *ast.ValueSpec:
				t.replaceNode(p.Type, "")
				t.insertAt(p.End(), " = new("+t.gbcType(v.Type())+")")
			}
			return true
		}
		v, ok := t.info.Uses[id].(*types.Var)
		if !ok || !t.heapLocals[v] {
			return true
		}
		switch p := t.parent[id].(type) {
		case *ast.SelectorExpr:
			// p.f, p.m(): through the box
		case *ast.UnaryExpr:
			if p.Op == token.AND {
				t.replaceNode(p, id.Name) // return &p -> return p
				t.markHandled(id)
			}
		default:
			t.wrapNode(id, "(*", ")", lvAdapt-1)
		}
		return true
	})
}
