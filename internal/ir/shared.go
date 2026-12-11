package ir

import (
	"go/ast"
	"go/token"

	"gbc/internal/types"
)

// Shared-callable closures (docs/design/0032-shared-closures.md decision
// 1). A local variable bound once to a borrowing function literal whose
// captures are all shared (the lifted function never assigns, mutably
// borrows, takes or exclusively calls them) can be called through a
// shared borrow: CallValue.Shared. Calling it is then a read of the
// variable, so closures that call it capture it shared, and wg.Go
// literals borrow it instead of moving it (decision 2; the borrow checker
// checks that its captures are Sync).

// bindFunc records that the local dst is bound to the borrowing closure
// or named function rv when dst's variable is never assigned again.
func (b *builder) bindFunc(dst Place, rv Rvalue) {
	mc, isClosure := rv.(*MakeClosure)
	_, isFunc := rv.(*FuncValue)
	if !isClosure && !isFunc || isClosure && (mc.Owned || mc.Spawn) || len(dst.Proj) != 0 {
		return
	}
	l := b.fn.Locals[dst.Local]
	if l.Kind != LocalUser {
		return
	}
	for v, id := range b.vars {
		if id == dst.Local && !b.prog.reassigned(v) {
			if isFunc {
				l.NoEnv = true
				b.prog.noEnv[v] = true
				return
			}
			l.Closure = mc
			b.prog.closureOf[v] = mc
			return
		}
	}
}

// sharedCall reports whether calling e (a function value expression) is a
// shared use: e names a variable bound once to a borrowing closure whose
// captures are all shared.
func (b *builder) sharedCall(e ast.Expr) bool {
	if t := types.Under(b.info.TypeOf(e)); t != nil && (t.Kind == types.Fn || t.Kind == types.OwnFn) && t.SyncMark {
		return true // a thread-safe function value (0048 decision 3a), owning too (0078 decision 3)
	}
	if types.IsStaticFn(b.info.TypeOf(e)) {
		return true // a code pointer: no environment (0081)
	}
	if v := b.prog.fnPtrRoot(e, 0); v != nil {
		return true // a function pointer read from a package-level variable (0013, M91)
	}
	id, ok := types.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := b.info.Uses[id].(*types.Var)
	if !ok {
		return false
	}
	return b.prog.sharedCallable(v)
}

// sharedCallable reports whether v is bound once to a named function or
// to a borrowing closure whose captures are all shared.
func (p *Program) sharedCallable(v *types.Var) bool {
	if p.noEnv[v] {
		return true // a named function: no captures (0032 decision 4)
	}
	mc := p.closureOf[v]
	if mc == nil {
		return false
	}
	for _, m := range mc.Mut {
		if m {
			return false
		}
	}
	return true
}

// syncCheck records the conversion of the variable e to a thread-safe
// function type for the borrow checker (0048 decision 3d); the type
// checker accepted only literals, named functions, method values and
// local variables, and only variables reach here.
func (b *builder) syncCheck(e ast.Expr) {
	if !b.info.SyncConvs[types.Unparen(e)] || b.tv(e).Mode != types.Variable {
		return
	}
	b.fn.SyncChecks = append(b.fn.SyncChecks, SyncCheck{Place: b.place(e), Pos: e.Pos()})
}

// reassigned reports whether v is assigned, mutably borrowed or taken
// anywhere after its declaration (in the function declaring it and the
// literals nested in it).
func (p *Program) reassigned(v *types.Var) bool {
	if v.Owner == nil || v.Global || v.Param {
		return true
	}
	if _, ok := p.scanned[v.Owner]; !ok {
		p.scanned[v.Owner] = true
		p.scanAssigns(v.Owner.Body())
	}
	return p.assigned[v]
}

func (p *Program) scanAssigns(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	mark := func(e ast.Expr) {
		if id, ok := types.Unparen(e).(*ast.Ident); ok {
			if v, ok := p.Info.Uses[id].(*types.Var); ok {
				p.assigned[v] = true
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			// with :=, only redeclared variables are uses
			for _, l := range n.Lhs {
				mark(l)
			}
		case *ast.IncDecStmt:
			mark(n.X)
		case *ast.RangeStmt:
			if n.Tok == token.ASSIGN {
				if n.Key != nil {
					mark(n.Key)
				}
				if n.Value != nil {
					mark(n.Value)
				}
			}
		case *ast.CallExpr:
			if fn, ok := types.Unparen(n.Fun).(*ast.Ident); ok && (fn.Name == "mut" || fn.Name == "take") && len(n.Args) == 1 {
				if _, isVar := p.Info.Uses[fn].(*types.Var); !isVar {
					mark(n.Args[0])
				}
			}
		}
		return true
	})
}

// fnPtrRoot returns the package-level variable e reads a function value
// from when every function value in it is a plain code pointer
// (types.Var.FnPtr): DefaultHash, ops[k], table.f, or a local defined
// once from one (f := ops[k], for _, r := range rules).
func (p *Program) fnPtrRoot(e ast.Expr, depth int) *types.Var {
	if depth > 8 {
		return nil
	}
	for {
		switch x := types.Unparen(e).(type) {
		case *ast.Ident:
			v, _ := p.Info.Uses[x].(*types.Var)
			if v == nil {
				return nil
			}
			if v.Global {
				if v.FnPtr {
					return v
				}
				return nil
			}
			if src := p.definedFrom(v); src != nil && !p.reassigned(v) {
				return p.fnPtrRoot(src, depth+1)
			}
			return nil
		case *ast.SelectorExpr:
			if v, _ := p.Info.Uses[x.Sel].(*types.Var); v != nil && v.Global {
				if v.FnPtr {
					return v // pkg.V
				}
				return nil
			}
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.UnaryExpr:
			if x.Op != token.AND {
				return nil
			}
			e = x.X
		default:
			return nil
		}
	}
}

// definedFrom returns the expression local v is declared from: the
// value of v := e, or the ranged expression of for _, v := range e.
func (p *Program) definedFrom(v *types.Var) ast.Expr {
	if v.Owner == nil || v.Owner.Body() == nil {
		return nil
	}
	var src ast.Expr
	defines := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && p.Info.Defs[id] == v
	}
	ast.Inspect(v.Owner.Body(), func(n ast.Node) bool {
		if src != nil {
			return false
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
	return src
}
