package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Function-pointer package-level variables (docs/design/0013-packages.md,
// M91 amendment; the human's decision, 2026-12-06). A package-level
// variable holding function values (var DefaultHash Hash = Hash1, a map
// or slice of named functions) is accepted by GBC when every function
// value its initializer stores is a named function or a function literal
// that captures nothing, and it is never written: each value is then a
// plain code pointer, and calling it is a shared use. The translator
// keeps such a variable as it is (its uses are not rewritten into direct
// calls) and treats a call through it, or through a local read from it,
// as a read.

// fnPtrVar reports whether v is such a package-level variable.
func (t *translator) fnPtrVar(v *types.Var) bool {
	if v == nil || !t.global(v) || !holdsFunc(v.Type(), map[types.Type]bool{}) {
		return false
	}
	if t.fnPtrVars == nil {
		t.fnPtrVars = map[*types.Var]bool{}
		t.planFnPtrVars()
	}
	return t.fnPtrVars[v]
}

func (t *translator) planFnPtrVars() {
	for _, f := range t.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				for i, name := range vs.Names {
					v, _ := t.info.Defs[name].(*types.Var)
					if v == nil || !holdsFunc(v.Type(), map[types.Type]bool{}) {
						continue
					}
					var val ast.Expr
					if len(vs.Values) == len(vs.Names) {
						val = vs.Values[i]
					} else if len(vs.Values) != 0 {
						continue
					}
					if t.fnPtrInit(val) && !t.writtenGlobal(v) {
						t.fnPtrVars[v] = true
					}
				}
			}
		}
	}
}

// holdsFunc reports whether values of type ty contain function values.
func holdsFunc(ty types.Type, seen map[types.Type]bool) bool {
	if seen[ty] {
		return false
	}
	seen[ty] = true
	switch u := ty.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Slice:
		return holdsFunc(u.Elem(), seen)
	case *types.Array:
		return holdsFunc(u.Elem(), seen)
	case *types.Map:
		return holdsFunc(u.Key(), seen) || holdsFunc(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if holdsFunc(u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// fnPtrInit reports whether every function value initializer e stores
// is a named function or a function literal capturing nothing (no nil:
// a missing initializer, nil, a struct literal omitting a function field
// or a short array literal is not).
func (t *translator) fnPtrInit(e ast.Expr) bool {
	if e == nil {
		return false
	}
	switch x := unparen(e).(type) {
	case *ast.Ident:
		if _, ok := t.info.Uses[x].(*types.Func); ok {
			return true
		}
	case *ast.SelectorExpr:
		if _, ok := t.info.Uses[x.Sel].(*types.Func); ok {
			if s := t.info.Selections[x]; s == nil {
				return true // pkg.F
			}
		}
	case *ast.FuncLit:
		return !t.litCaptures(x)
	case *ast.CompositeLit:
		switch u := t.typeOf(x).Underlying().(type) {
		case *types.Struct:
			given := map[string]bool{}
			for i, el := range x.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok {
						given[id.Name] = true
					}
				} else if i < u.NumFields() {
					given[u.Field(i).Name()] = true
				}
			}
			for i := 0; i < u.NumFields(); i++ {
				if f := u.Field(i); !given[f.Name()] && holdsFunc(f.Type(), map[types.Type]bool{}) {
					return false
				}
			}
		case *types.Array:
			if holdsFunc(u.Elem(), map[types.Type]bool{}) && int64(len(x.Elts)) < u.Len() {
				return false
			}
		}
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if !holdsFunc(t.typeOf(el), map[types.Type]bool{}) {
				continue
			}
			if !t.fnPtrInit(el) {
				return false
			}
		}
		return true
	case *ast.CallExpr:
		if tv, ok := t.info.Types[x.Fun]; ok && tv.IsType() && len(x.Args) == 1 {
			return t.fnPtrInit(x.Args[0]) // F(f)
		}
	}
	return false
}

// litCaptures reports whether lit uses a local variable declared
// outside it.
func (t *translator) litCaptures(lit *ast.FuncLit) bool {
	found := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !found {
			if v, ok := t.info.Uses[id].(*types.Var); ok && !v.IsField() && !t.global(v) && (v.Pos() < lit.Pos() || v.Pos() >= lit.End()) {
				found = true
			}
		}
		return !found
	})
	return found
}

// writtenGlobal reports whether global v, or a part of it, is assigned,
// incremented or has its address taken anywhere.
func (t *translator) writtenGlobal(v *types.Var) bool {
	for _, id := range t.uses[v] {
		var n ast.Node = id
		for {
			p := t.parent[n]
			switch p := p.(type) {
			case *ast.SelectorExpr, *ast.IndexExpr, *ast.ParenExpr, *ast.StarExpr:
				n = p
				continue
			case *ast.AssignStmt:
				for _, l := range p.Lhs {
					if l == n {
						return true
					}
				}
			case *ast.IncDecStmt:
				return true
			case *ast.UnaryExpr:
				if p.Op == token.AND {
					return true
				}
			case *ast.RangeStmt:
				if p.Key == n || p.Value == n {
					return true
				}
			}
			break
		}
	}
	return false
}

// fnPtrRooted reports whether expression e reads a function value out of
// a function-pointer global, directly (DefaultHash, ops[k], rules[i].f)
// or through a local declared once from one (f := ops[k], for _, r :=
// range rules).
func (t *translator) fnPtrRooted(e ast.Expr) bool {
	for depth := 0; depth < 8; depth++ {
		switch x := unparen(e).(type) {
		case *ast.Ident:
			v, _ := t.info.Uses[x].(*types.Var)
			if v == nil {
				return false
			}
			if t.global(v) {
				return t.fnPtrVar(v)
			}
			src := t.declaredFrom(v)
			if src == nil {
				return false
			}
			e = src
			continue
		case *ast.SelectorExpr:
			if v, _ := t.info.Uses[x.Sel].(*types.Var); v != nil && !v.IsField() {
				return t.fnPtrVar(v)
			}
			e = x.X
			depth--
		case *ast.IndexExpr:
			e = x.X
			depth--
		case *ast.StarExpr:
			e = x.X
			depth--
		default:
			return false
		}
	}
	return false
}

// declaredFrom returns the expression a local is declared from and never
// assigned again: v := e, or for _, v := range e.
func (t *translator) declaredFrom(v *types.Var) ast.Expr {
	for _, id := range t.uses[v] {
		if as, ok := t.parent[id].(*ast.AssignStmt); ok {
			for _, l := range as.Lhs {
				if l == ast.Expr(id) {
					return nil // assigned again
				}
			}
		}
	}
	var src ast.Expr
	for _, f := range t.files {
		if f.Pos() > v.Pos() || v.Pos() >= f.End() {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if src != nil || n == nil || !(n.Pos() <= v.Pos() && v.Pos() < n.End()) {
				return false
			}
			defines := func(e ast.Expr) bool {
				id, ok := e.(*ast.Ident)
				return ok && t.info.Defs[id] == v
			}
			switch n := n.(type) {
			case *ast.AssignStmt:
				if n.Tok == token.DEFINE && len(n.Lhs) == len(n.Rhs) {
					for i, l := range n.Lhs {
						if defines(l) {
							src = n.Rhs[i]
						}
					}
				}
			case *ast.RangeStmt:
				if n.Tok == token.DEFINE && n.Value != nil && defines(n.Value) {
					src = n.X
				}
			}
			return true
		})
	}
	return src
}
