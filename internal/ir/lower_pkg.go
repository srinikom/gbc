package ir

import (
	"go/ast"
	"go/token"

	"gbc/internal/types"
)

// Packages and package-level variables (docs/design/0013-packages.md).

// unq strips parentheses and turns a qualified identifier pkg.Name (a
// package of the program) into the identifier Name, whose object the
// checker recorded.
func (b *builder) unq(e ast.Expr) ast.Expr {
	e = types.Unparen(e)
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			if pk, ok := b.info.Uses[id].(*types.PkgName); ok && pk.Pkg != nil {
				return sel.Sel
			}
		}
	}
	return e
}

// globalPlace returns *t for a fresh temporary t referring to the
// package-level variable v. The temporary is never destroyed (its storage
// lives to the end of the function): the reference carries no loan, and
// borrows through it are 'static.
func (b *builder) globalPlace(v *types.Var, mut bool, pos token.Pos) Place {
	t := b.newLocalNoScope("", types.NewRawRef(v.Type, mut), pos, LocalTemp)
	b.fn.Locals[t].Global = v.QualName()
	if b.fn.Src != nil && b.fn.Src.Pkg == v.Pkg {
		b.fn.Locals[t].Global = v.Name // as written in its own package
	}
	b.fn.Locals[t].Registry = v.Registry
	b.assign(Place{Local: t}, &GlobalRef{Var: v, Mut: mut}, true, pos)
	return Place{Local: t}.WithProj(Proj{Kind: ProjDeref})
}

// constPlace returns *t for a fresh temporary t referring to static
// storage holding the constant e (&"literal", docs/design/0014-stdlib.md):
// like a global, it carries no loan.
func (b *builder) constPlace(e ast.Expr) Place {
	tv := b.tv(e)
	t := b.newLocalNoScope("", types.NewRawRef(tv.Type, false), e.Pos(), LocalTemp)
	b.fn.Locals[t].Global = "constant " + types.ExprString(e)
	b.assign(Place{Local: t}, &ConstRef{Op: constOp(tv.Val, tv.Type)}, true, e.Pos())
	return Place{Local: t}.WithProj(Proj{Kind: ProjDeref})
}

// buildPkgInit lowers a package's initialization function: the variable
// initializers in initialization order, then the init functions.
func buildPkgInit(prog *Program, info *types.Info, p *types.Package) *Func {
	for _, gi := range p.InitOrder {
		for _, v := range gi.Vars {
			if v != nil {
				prog.Globals = append(prog.Globals, v)
			}
		}
	}
	if len(p.InitOrder) == 0 && len(p.Inits) == 0 {
		return nil
	}
	b := newBuilder(prog, info)
	pos, end := token.NoPos, token.NoPos
	if len(p.InitOrder) > 0 {
		pos, end = p.InitOrder[0].Spec.Pos(), p.InitOrder[len(p.InitOrder)-1].Spec.End()
	} else {
		pos, end = p.Inits[0].Decl.Pos(), p.Inits[len(p.Inits)-1].Decl.End()
	}
	fn := &Func{Name: p.VarInit.FullName(), Src: p.VarInit, Ret: -1, RetType: types.TVoid, Pos: pos, End: end}
	b.fn = fn
	b.cur = b.newBlock()
	b.pushScope()
	for _, gi := range p.InitOrder {
		vs := gi.Spec
		b.withTemps(vs.End(), func() { b.globalSpec(gi) })
	}
	for _, f := range p.Inits {
		b.emit(&Eval{Src: &Call{Func: f}, P: f.Decl.Pos()})
	}
	b.exit(end)
	b.finishLandings(end)
	return fn
}

// globalSpec stores the initial values of one package-level var spec.
func (b *builder) globalSpec(gi *types.GlobalInit) {
	vs := gi.Spec
	if len(vs.Values) == 0 {
		for i, v := range gi.Vars {
			if v != nil && types.Zeroable(v.Type) {
				b.assign(b.globalPlace(v, true, vs.Names[i].Pos()), &Use{Op: zeroOp(v.Type)}, true, vs.Names[i].Pos())
			}
		}
		return
	}
	if len(vs.Values) == 1 && len(vs.Names) > 1 {
		rhs := vs.Values[0]
		tt := b.typeOf(rhs)
		tmp := b.temp(tt, rhs.Pos())
		b.assign(Place{Local: tmp}, b.rvalue(rhs), true, rhs.Pos())
		for i, v := range gi.Vars {
			if v == nil {
				continue // destroyed with the temporary
			}
			src := Place{Local: tmp}.WithProj(Proj{Kind: ProjField, Field: i})
			b.assign(b.globalPlace(v, true, vs.Names[i].Pos()), &Use{Op: placeOp(src, tt.Elems[i])}, true, vs.Names[i].Pos())
		}
		return
	}
	ops := b.multiRHS(vs.Values, func(i int) *types.Type {
		if v := gi.Vars[i]; v != nil {
			return v.Type
		}
		return nil
	})
	for i, v := range gi.Vars {
		if v == nil {
			b.discard(ops[i], vs.Names[i].Pos())
			continue
		}
		b.assignOperandOrExpr(b.globalPlace(v, true, vs.Names[i].Pos()), ops[i], vs.Values[i], v.Type, true)
	}
}

// sentinel returns the sentinel error global e names, if any.
func (b *builder) sentinel(e ast.Expr) *types.Var {
	if id, ok := b.unq(e).(*ast.Ident); ok {
		if v, ok := b.info.Uses[id].(*types.Var); ok && v.Sentinel {
			return v
		}
	}
	return nil
}

// sentinelCopy makes a copy of sentinel error v (used by value) carrying
// its identity (docs/design/0014-stdlib.md).
func (b *builder) sentinelCopy(e ast.Expr, v *types.Var) Rvalue {
	ref := b.temp(types.NewRef(v.Type), e.Pos())
	b.assign(Place{Local: ref}, &Ref{Place: b.globalPlace(v, false, e.Pos()), Pos: e.Pos()}, true, e.Pos())
	return &Call{Func: b.info.ErrorCopy, Args: []Operand{placeOp(Place{Local: ref}, types.NewRef(v.Type))}}
}
