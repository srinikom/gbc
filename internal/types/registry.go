package types

import (
	"go/ast"
	"go/token"

	"gbc/internal/diag"
)

// Registries (docs/design/0059-package-init-order.md decision 4): a
// package-level map or slice variable marked //gbc:registry may be
// written during package initialization by its package's registration
// functions and is read-only afterwards. This file checks rule F (the
// forms a registration function may use); rules W and R (writes only
// before main starts, reads only after) need the whole program and are
// checked on the IR (internal/borrow/registry.go).

// registryDirective reports whether a //gbc:registry line is in doc.
func registryDirective(doc *ast.CommentGroup) bool {
	if doc == nil {
		return false
	}
	for _, c := range doc.List {
		if c.Text == "//gbc:registry" {
			return true
		}
	}
	return false
}

// checkRegistryType: a registry is a map or slice.
func (c *checker) checkRegistryType(v *Var) {
	if u := Under(v.Type); u == nil || u.Kind != Map && u.Kind != Slice {
		c.errorf(v.Pos, diag.Type, "//gbc:registry applies to a package-level map or slice variable; %s has type %s", v.Name, v.Type)
	}
}

// checkRegistrations finds the registration functions among the
// package's functions (no receiver, no type parameters; init included)
// and checks rule F in each: the registry is used only as r[k] = v,
// r = append(r, ...), len(r) and _, ok := r[k] (ok = r[k]), outside
// function literals.
func (c *checker) checkRegistrations(funcs []*ast.FuncDecl) {
	var regs []*Var
	for _, gs := range c.pkgObj.specs {
		for _, v := range gs.vars {
			if v != nil && v.Registry {
				regs = append(regs, v)
			}
		}
	}
	if len(regs) == 0 {
		return
	}
	isReg := map[*Var]bool{}
	for _, v := range regs {
		isReg[v] = true
	}
	for _, fd := range funcs {
		f, ok := c.info.Defs[fd.Name].(*Func)
		if !ok || fd.Recv != nil || fd.Body == nil || fd.Type.TypeParams != nil && len(fd.Type.TypeParams.List) > 0 {
			continue
		}
		c.registrationFunc(f, fd, isReg)
	}
}

// regVar returns the registry e names, or nil.
func (c *checker) regVar(e ast.Expr, isReg map[*Var]bool) *Var {
	id, ok := Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	if v, ok := c.info.Uses[id].(*Var); ok && isReg[v] {
		return v
	}
	return nil
}

func (c *checker) registrationFunc(f *Func, fd *ast.FuncDecl, isReg map[*Var]bool) {
	// the uses of the registries that are part of an allowed form, and
	// the registries a write form writes
	ok := map[*ast.Ident]bool{}
	writes := map[*Var]bool{}
	mark := func(e ast.Expr) {
		if id, isID := Unparen(e).(*ast.Ident); isID {
			ok[id] = true
		}
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			if s.Tok == token.ASSIGN && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
				// r[k] = v
				if ix, isIx := Unparen(s.Lhs[0]).(*ast.IndexExpr); isIx {
					if v := c.regVar(ix.X, isReg); v != nil {
						mark(ix.X)
						writes[v] = true
					}
				}
				// r = append(r, ...)
				if v := c.regVar(s.Lhs[0], isReg); v != nil {
					if call, isCall := Unparen(s.Rhs[0]).(*ast.CallExpr); isCall && len(call.Args) >= 1 && c.isBuiltin(call.Fun, "append") && c.regVar(call.Args[0], isReg) == v && !call.Ellipsis.IsValid() {
						mark(s.Lhs[0])
						mark(call.Args[0])
						writes[v] = true
					}
				}
			}
			// _, ok := r[k]
			if len(s.Lhs) == 2 && len(s.Rhs) == 1 {
				if b, isID := s.Lhs[0].(*ast.Ident); isID && b.Name == "_" {
					if ix, isIx := Unparen(s.Rhs[0]).(*ast.IndexExpr); isIx {
						if v := c.regVar(ix.X, isReg); v != nil && IsMap(v.Type) {
							mark(ix.X)
						}
					}
				}
			}
		case *ast.CallExpr:
			// len(r)
			if len(s.Args) == 1 && c.isBuiltin(s.Fun, "len") && c.regVar(s.Args[0], isReg) != nil {
				mark(s.Args[0])
			}
		}
		return true
	})
	if len(writes) == 0 {
		return
	}
	for v := range writes {
		f.Registers = append(f.Registers, v)
	}
	sortVars(f.Registers)
	// every other use of a registry it writes breaks rule F
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		id, isID := n.(*ast.Ident)
		if !isID || ok[id] {
			return true
		}
		if v, isVar := c.info.Uses[id].(*Var); isVar && writes[v] {
			c.errorf(id.Pos(), diag.Mutability, "registry %s can be used by its registration function %s only as %s[k] = v, %s = append(%s, ...), len(%s) or _, ok := %s[k] (docs/design/0059-package-init-order.md)", v.Name, f.Name, v.Name, v.Name, v.Name, v.Name, v.Name)
		}
		return true
	})
}

// isBuiltin reports whether fun names the builtin name.
func (c *checker) isBuiltin(fun ast.Expr, name string) bool {
	id, ok := Unparen(fun).(*ast.Ident)
	if !ok || id.Name != name {
		return false
	}
	b, ok := c.info.Uses[id].(*Builtin)
	return ok && b.Name == name
}

func sortVars(vs []*Var) {
	for i := 1; i < len(vs); i++ {
		for j := i; j > 0 && vs[j].Pos < vs[j-1].Pos; j-- {
			vs[j], vs[j-1] = vs[j-1], vs[j]
		}
	}
}

// RegistersVar reports whether f is a registration function of registry v.
func (f *Func) RegistersVar(v *Var) bool {
	for _, r := range f.Registers {
		if r == v {
			return true
		}
	}
	return false
}
