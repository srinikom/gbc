package types

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"

	"gbc/internal/diag"
)

// errors.As[T](err ref[error]) (ref[T], bool) (docs/design/0028-error-wrapping.md
// decision 5) is rewritten, in a two-value assignment, to
//
//	errors.__gbc_asWalk(err, func(e ref[error]) bool {
//		switch e.(type) { case T: return true }; return false
//	}).(T)
//
// a prelude walk to the first error in the chain whose dynamic type is T
// (or the static nil error), then a borrowing comma-ok assertion (0005),
// whose zero-value rule is the one 0028 asks for.

const asTemplate = `PKG_.__gbc_asWalk(ERR_, func(__gbc_e ref[error]) bool {
	switch __gbc_e.(type) {
	case T_:
		return true
	}
	return false
}).(T_)`

// errorsAsCall returns the call, its type argument and its operand when e
// is errors.As[T](x).
func (c *checker) errorsAsCall(e ast.Expr) (*ast.CallExpr, ast.Expr, bool) {
	call, targ, _, ok := c.errorsAsCall1(e)
	return call, targ, ok
}

func (c *checker) errorsAsCall1(e ast.Expr) (*ast.CallExpr, ast.Expr, *ast.Ident, bool) {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return nil, nil, nil, false
	}
	ix, ok := call.Fun.(*ast.IndexExpr)
	if !ok {
		return nil, nil, nil, false
	}
	sel, ok := ix.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "As" && sel.Sel.Name != "AsType" { // AsType: Go 1.26's name (0033 decision 4)
		return nil, nil, nil, false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil, nil, nil, false
	}
	if pk, ok := c.scope.Lookup(id.Name).(*PkgName); !ok || pk.Path != "errors" {
		return nil, nil, nil, false
	}
	return call, ix.Index, id, true
}

// rewriteErrorsAs replaces *slot (errors.As[T](x)) with its lowering,
// after checking T. It reports false (with a diagnostic) when T is not a
// valid target.
func (c *checker) rewriteErrorsAs(slot *ast.Expr) bool {
	call, targ, pkgID, _ := c.errorsAsCall1(*slot)
	if len(call.Args) != 1 {
		c.errorf(call.Pos(), diag.Type, "errors.As[T] takes one argument (a ref[error]), have %d", len(call.Args))
		c.argsOnly(call)
		return false
	}
	t := c.typ(targ)
	if t.Kind == Invalid {
		c.argsOnly(call)
		return false
	}
	st := stripBoxes(t)
	if !IsIface(st) && !Zeroable(st) {
		c.errorf(targ.Pos(), diag.Type, "errors.As: %s has no zero value (the result refers to a static zero %s when nothing matches)", t, t)
		c.argsOnly(call)
		return false
	}
	x, err := parser.ParseExpr(asTemplate)
	if err != nil {
		panic(err)
	}
	pos := call.Pos()
	setPos(reflect.ValueOf(x), pos)
	n := 0
	ast.Inspect(x, func(nd ast.Node) bool {
		switch v := nd.(type) {
		case *ast.SelectorExpr:
			if id, ok := v.X.(*ast.Ident); ok && id.Name == "PKG_" {
				v.X = &ast.Ident{NamePos: pkgID.Pos(), Name: pkgID.Name}
				n++
			}
		case *ast.CallExpr:
			if len(v.Args) == 2 {
				if id, ok := v.Args[0].(*ast.Ident); ok && id.Name == "ERR_" {
					v.Args[0] = call.Args[0]
					n++
				}
			}
		case *ast.CaseClause:
			if len(v.List) == 1 {
				v.List[0] = cloneAST(targ)
				n++
			}
		case *ast.TypeAssertExpr:
			if id, ok := v.Type.(*ast.Ident); ok && id.Name == "T_" {
				v.Type = targ
				n++
			}
		}
		return true
	})
	if n != 4 {
		panic("errors.As template")
	}
	*slot = x
	return true
}

var posType = reflect.TypeOf(token.Pos(0))

// setPos sets every position in a freshly parsed tree to p, so
// diagnostics about the rewritten code point at the original call.
func setPos(v reflect.Value, p token.Pos) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			setPos(v.Elem(), p)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			switch {
			case f.Type() == posType && f.CanSet():
				if f.Int() != 0 {
					f.SetInt(int64(p))
				}
			case f.Type() == cmtPtr, f.Type() == objPtr, f.Type() == scopePtr:
			case f.CanSet() || f.Kind() == reflect.Pointer || f.Kind() == reflect.Slice || f.Kind() == reflect.Interface:
				setPos(f, p)
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			setPos(v.Index(i), p)
		}
	}
}
