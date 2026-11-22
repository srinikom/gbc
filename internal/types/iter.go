package types

import (
	"go/ast"

	"gbc/internal/diag"
)

// Package iter (docs/design/0034-iterators.md decision 1). iter.Seq[V] and
// iter.Seq2[K, V] are built-in generic aliases of the borrowing function
// types func(yield func(V) bool) and func(yield func(K, V) bool): a type
// argument only appears in parameter position, so V may be a reference
// (iter.Seq[ref[T]], decision 2), and a function literal of the same
// signature is an iterator without conversion.

// iterType resolves iter.Seq[...] / iter.Seq2[...] (ok false: x is not
// an iter selector).
func (c *checker) iterType(e ast.Expr, x ast.Expr, idx []ast.Expr) (*Type, bool) {
	sel, ok := x.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil, false
	}
	pk, ok := c.scope.Lookup(id.Name).(*PkgName)
	if !ok || pk.Path != "iter" {
		return nil, false
	}
	c.info.Uses[id] = pk
	want := 0
	switch sel.Sel.Name {
	case "Seq":
		want = 1
	case "Seq2":
		want = 2
	default:
		c.errorf(sel.Sel.Pos(), diag.Unsupported, "iter.%s is not supported (available: Seq, Seq2; iter.Pull needs coroutines, docs/design/0034-iterators.md)", sel.Sel.Name)
		return TInvalid, true
	}
	if len(idx) != want {
		c.errorf(e.Pos(), diag.Type, "iter.%s takes %d type argument(s), have %d", sel.Sel.Name, want, len(idx))
		return TInvalid, true
	}
	var ps []*Type
	for _, ix := range idx {
		t := c.typ(ix)
		if t.Kind == Invalid {
			return TInvalid, true
		}
		ps = append(ps, t)
	}
	return IterSeq(ps), true
}

// IterSeq returns func(yield func(ps...) bool).
func IterSeq(ps []*Type) *Type {
	return NewFunc([]*Type{NewFunc(ps, TBool, false)}, TVoid, false)
}

// iterYield returns the yield function type of a range-over-func operand
// t (its single parameter: a borrowing func(...) bool), or nil.
func iterYield(t *Type) *Type {
	u := Under(t)
	if u == nil || u.Kind != Fn && u.Kind != OwnFn || len(u.Params) != 1 || !(u.Elem.Kind == Tuple && len(u.Elem.Elems) == 0) {
		return nil
	}
	y := Under(u.Params[0])
	if y == nil || y.Kind != Fn || !Identical(y.Elem, TBool) || len(y.Params) > 2 {
		return nil
	}
	return y
}
