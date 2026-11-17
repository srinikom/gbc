package types

import (
	"go/ast"

	"gbc/internal/diag"
)

// Generic built-ins (docs/design/0014-stdlib.md, 0030): slices and sort
// are GBC library packages, but the functions below are still provided by
// the compiler, their element type T inferred from the slice argument:
// their signatures depend on whether T is Copy (0030 decision 6), or the
// library code missed the performance rule (decision 5). The checker
// records CallInfo{Kind: CallBuiltin, Name: "slices.Index", ElemTyp: T,
// Params: the parameter types}.

// Element constraints.
const (
	gAny = iota
	gComparable
	gOrdered
)

type genericFn struct {
	mut    bool   // the slice is rearranged: mutview[T] (else view[T])
	cons   int    // constraint on T
	extra  string // further parameters: "less", "cmp", "pred", "val"
	result string // "", "bool", "int", "intbool", "elem"
}

var genericFns = map[string]genericFn{
	"sort.SliceStable":      {mut: true, extra: "less"},
	"slices.SortStableFunc": {mut: true, extra: "cmp"},
	"slices.BinarySearch":   {cons: gOrdered, extra: "val", result: "intbool"},
	"slices.Contains":       {cons: gComparable, extra: "val", result: "bool"},
	"slices.ContainsFunc":   {extra: "pred", result: "bool"},
	"slices.Index":          {cons: gComparable, extra: "val", result: "int"},
	"slices.IndexFunc":      {extra: "pred", result: "int"},
	"slices.Max":            {cons: gOrdered, result: "elem"},
	"slices.Min":            {cons: gOrdered, result: "elem"},
}

// isGenericBuiltin reports whether the library function name ("slices.Index")
// is provided by the compiler.
func isGenericBuiltin(name string) bool {
	_, ok := genericFns[name]
	return ok
}

// GenericParam returns the type of a value parameter of element type t:
// t itself if it is Copy, else ref[t].
func GenericParam(t *Type) *Type {
	if IsCopy(t) {
		return t
	}
	return NewRef(t)
}

// genericCall checks a call of a generic built-in (isGenericBuiltin).
func (c *checker) genericCall(e *ast.CallExpr, pkg string, sel *ast.Ident) TV {
	name := pkg + "." + sel.Name
	g := genericFns[name]
	nargs := 1
	if g.extra != "" {
		nargs = 2
	}
	if len(e.Args) != nargs {
		c.errorf(e.Pos(), diag.Type, "wrong number of arguments to %s (have %d, want %d)", name, len(e.Args), nargs)
		c.argsOnly(e)
		return invalid
	}
	a := e.Args[0]
	x := c.expr(a, nil)
	if x.Type.Kind == Invalid || !c.isValue(a, x) {
		c.argsOnly(&ast.CallExpr{Args: e.Args[1:]})
		return invalid
	}
	st := x.Type
	if !st.Raw && (st.Kind == Ref || st.Kind == MutRef) {
		st = st.Elem
	}
	u := Under(st)
	var elem *Type
	switch {
	case u.Kind == Slice || IsView(u):
		elem = u.Elem
	case u.Kind == Array:
		if g.mut {
			c.errorf(a.Pos(), diag.Type, "%s takes a slice or a view: pass mut(%s[:]) for an array", name, baseStr(a))
		} else {
			c.errorf(a.Pos(), diag.Type, "%s takes a slice or a view: pass %s[:] for an array", name, baseStr(a))
		}
	default:
		c.errorf(a.Pos(), diag.Type, "cannot use %s (type %s) as a slice in argument to %s", exprStr(a), x.Type, name)
	}
	if elem == nil {
		c.argsOnly(&ast.CallExpr{Args: e.Args[1:]})
		return invalid
	}
	switch {
	case g.cons == gOrdered && !IsOrdered(Under(elem)):
		c.errorf(a.Pos(), diag.Type, "%s needs an ordered element type (integers, floats, strings), not %s; use %sFunc with a comparison", name, elem, name)
	case g.cons == gComparable && !IsBasic(Under(elem)):
		c.errorf(a.Pos(), diag.Type, "%s needs a comparable element type (booleans, numbers, strings), not %s; use %sFunc", name, elem, name)
	}
	pt := NewView(elem)
	if g.mut {
		pt = NewMutView(elem)
		if x.Type.Kind != MutRef && x.Type.Kind != MutView || x.Type.Raw {
			c.errorf(a.Pos(), diag.Mutability, "%s rearranges the elements of its argument: pass mut(%s)", name, baseStr(a))
			c.argsOnly(&ast.CallExpr{Args: e.Args[1:]})
			return invalid
		}
	}
	c.assign(a, x, pt, "argument to "+name)
	params := []*Type{pt}
	if g.extra != "" {
		var t *Type
		r := NewRef(elem)
		switch g.extra {
		case "less":
			t = NewFunc([]*Type{r, r}, TBool, false)
		case "cmp":
			t = NewFunc([]*Type{r, r}, TInt, false)
		case "pred":
			t = NewFunc([]*Type{r}, TBool, false)
		case "val":
			t = GenericParam(elem)
		}
		b := e.Args[1]
		y := c.expr(b, t)
		if y.Type.Kind != Invalid && c.isValue(b, y) {
			if g.extra == "val" && t.Kind == Ref && y.Type.Kind != Ref && y.Type.Kind != MutRef && y.Mode != Variable {
				c.errorf(b.Pos(), diag.Type, "%s takes the %s value as %s (it is not copyable): pass &%s", name, elem, t, exprStr(b))
			} else {
				c.assign(b, y, t, "argument to "+name)
			}
		}
		params = append(params, t)
	}
	c.info.Calls[e] = &CallInfo{Kind: CallBuiltin, Name: name, ElemTyp: elem, Params: params}
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	switch g.result {
	case "bool":
		return TV{Mode: Value, Type: TBool}
	case "int":
		return TV{Mode: Value, Type: TInt}
	case "intbool":
		return TV{Mode: Value, Type: NewTuple(TInt, TBool)}
	case "elem":
		return TV{Mode: Value, Type: GenericParam(elem)}
	}
	return TV{Mode: NoValue, Type: TVoid}
}

// baseStr is the expression a borrow expression &x or mut(x) borrows.
func baseStr(e ast.Expr) string {
	switch x := unparen(e).(type) {
	case *ast.UnaryExpr:
		if x.Op.String() == "&" {
			return exprStr(x.X)
		}
	case *ast.CallExpr:
		if id, ok := unparen(x.Fun).(*ast.Ident); ok && id.Name == "mut" && len(x.Args) == 1 {
			return exprStr(x.Args[0])
		}
	}
	return exprStr(e)
}
