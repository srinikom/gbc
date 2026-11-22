package types

import (
	"go/ast"

	"gbc/internal/diag"
)

// Variadic functions (M17, docs/design/0019-variadics.md). A final
// parameter ...T has type view[T]: the callee borrows the arguments. A call
// f(a, b, c) moves (or copies) the arguments into a temporary array that
// lives until the end of the statement; f(s...) borrows s.

// paramType resolves the type of a parameter field; last reports whether
// it is the final field of the list. It returns view[T] for ...T.
func (c *checker) paramType(p *ast.Field, last bool) (*Type, bool) {
	ell, ok := p.Type.(*ast.Ellipsis)
	if !ok {
		return c.typ(p.Type), false
	}
	if !last || len(p.Names) > 1 {
		c.errorf(ell.Pos(), diag.Type, "can only use ... with final parameter in list")
		return TInvalid, false
	}
	elem := c.typ(ell.Elt)
	if elem.Kind == Invalid {
		return TInvalid, false
	}
	c.noRefInside(elem, ell.Elt.Pos(), "a variadic parameter")
	return NewView(elem), true
}

// variadicArgs checks the arguments of a call of a variadic function:
// fixed parameters as usual, then either one spread argument (s..., a
// slice or view of T) or any number of arguments assignable to T.
func (c *checker) variadicArgs(e *ast.CallExpr, list []ast.Expr, params []*Var, name string) {
	nfix := len(params) - 1
	vt := params[nfix].Type
	elem := vt.Elem
	if e.Ellipsis.IsValid() {
		if len(e.Args) != len(params) {
			which := "not enough"
			if len(e.Args) > len(params) {
				which = "too many"
			}
			c.errorf(e.Rparen, diag.Type, "%s arguments in call to %s (have %d, want %d)", which, name, len(e.Args), len(params))
			c.argsOnly(e)
			return
		}
		for i := 0; i < nfix; i++ {
			pt := params[i].Type
			c.assign(e.Args[i], c.expr(e.Args[i], pt), pt, "argument to "+name)
		}
		a := e.Args[nfix]
		x := c.expr(a, nil)
		if x.Type.Kind == Invalid || !c.isValue(a, x) {
			return
		}
		st, _, _ := derefAll(x.Type)
		su := Under(st)
		if (su.Kind != Slice && su.Kind != View && su.Kind != MutView) || !Identical(su.Elem, elem) {
			c.errorf(a.Pos(), diag.Type, "cannot use %s (type %s) as []%s value in argument to %s", exprStr(a), x.Type, elem, name)
			return
		}
		if ci := c.info.Calls[e]; ci != nil {
			ci.Spread = true
		}
		return
	}
	if len(list) < nfix {
		c.errorf(e.Rparen, diag.Type, "not enough arguments in call to %s (have %d, want at least %d)", name, len(list), nfix)
		c.exprs(list)
		return
	}
	for i, a := range list {
		pt := elem
		if i < nfix {
			pt = params[i].Type
		}
		c.assign(a, c.expr(a, pt), pt, "argument to "+name)
	}
}

// IsBoxable reports whether a value of type t converts implicitly to an
// interface by boxing it: booleans, numbers and strings (including named
// types of them), which have no other way to become a box
// (docs/design/0019-variadics.md).
func IsBoxable(t *Type) bool {
	u := Under(t)
	if u == nil || IsUntyped(u) {
		return false
	}
	return IsBoolean(u) || IsNumeric(u) || IsString(u)
}

// IsVariadic reports whether the call is of a variadic function, method
// or function value.
func (ci *CallInfo) IsVariadic() bool {
	switch ci.Kind {
	case CallFunc, CallMethod:
		return ci.Func != nil && ci.Func.Variadic
	case CallValue, CallIface, CallSelf:
		return ci.Sig != nil && ci.Sig.Variadic
	}
	return false
}
