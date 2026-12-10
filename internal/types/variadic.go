package types

import (
	"go/ast"
	"go/token"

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
	if IsIfaceRef(elem) && elem.Kind == Ref {
		// ...ref[I], I an interface: shared borrows of the arguments for the call
		// (fmt function values, docs/design/0032-shared-closures.md
		// decision 4)
		return NewView(elem), true
	}
	if elem.Kind == MutRef && !elem.Raw && isEmptyIface(elem.Elem) {
		// ...mut[any]: one exclusive borrow per argument, lent for the
		// call (Scan destinations, docs/design/0076-database-sql.md
		// decision 1 (A)); a mutable view, so that the callee can
		// reborrow one element at a time
		return NewMutView(elem), true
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
		if i >= nfix && IsIfaceRef(elem) && elem.Kind == Ref {
			a = c.borrowAnyArg(e, a, false)
		} else if i < nfix && IsIfaceRef(pt) && pt.Kind == Ref {
			// a value passed for a ref[I] parameter is borrowed for the
			// call and keeps Go's value record (0043 decision 2)
			a = c.borrowAnyArg(e, a, true)
		}
		c.assign(a, c.expr(a, pt), pt, "argument to "+name)
	}
}

// borrowAnyArg implements 0032 decision 5: an argument for a ...ref[I]
// parameter (I an interface) that is not already a reference is borrowed
// for the call, like an operand of a direct fmt call: a variable or field
// becomes &x, a constant or temporary is materialized and borrowed. It
// returns the (possibly rewritten) argument.
//
// valuesOnly (a fixed ref[I] parameter, 0043 decision 2) borrows only a
// value of a concrete, non-box type: an interface or a box is passed as
// &x, as before.
func (c *checker) borrowAnyArg(e *ast.CallExpr, a ast.Expr, valuesOnly bool) ast.Expr {
	idx := -1
	for j, x := range e.Args {
		if x == a {
			idx = j
		}
	}
	if idx < 0 {
		return a // f(g()) results: checked as they are
	}
	switch unparen(a).(type) {
	case *ast.FuncLit:
		return a
	case *ast.UnaryExpr:
		if u := unparen(a).(*ast.UnaryExpr); u.Op == token.AND {
			return a // &x already
		}
	}
	if c.borrowAny == nil {
		c.borrowAny = map[ast.Expr]bool{}
	}
	if c.borrowAny[a] {
		return a
	}
	// the argument's type decides: references pass as they are
	probe := c.exprProbe(a)
	if probe == nil || containsRef(probe) {
		return a // a reference passes as it is; other borrowing values are rejected by the assignment
	}
	if valuesOnly && (IsIface(probe) || probe.Kind == Box) {
		return a
	}
	u := &ast.UnaryExpr{OpPos: a.Pos(), Op: token.AND, X: a}
	c.borrowAny[u] = true
	c.borrowAny[a] = true
	c.info.ValueBorrows[u] = true
	e.Args[idx] = u
	return u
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

// exprProbe type-checks e to learn its type (nil when invalid).
func (c *checker) exprProbe(e ast.Expr) *Type {
	x := c.expr(e, nil)
	if x.Type == nil || x.Type.Kind == Invalid {
		return nil
	}
	return x.Type
}
