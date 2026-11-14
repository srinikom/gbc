package types

import (
	"go/ast"

	"gbc/internal/diag"
)

// Generic standard-library functions (docs/design/0014-stdlib.md): sort
// and slices are compiler built-ins whose element type T is inferred from
// the slice argument. The checker records CallInfo{Kind: CallBuiltin,
// Name: "slices.Sort", ElemTyp: T, Params: the parameter types}.

// Element constraints.
const (
	gAny = iota
	gComparable
	gOrdered
)

type genericFn struct {
	mut    bool   // the slice is rearranged: mutview[T] (else view[T])
	cons   int    // constraint on T
	exact  *Type  // T must be this type (sort.Ints and friends)
	extra  string // further parameters: "less", "cmp", "pred", "val", "view"
	result string // "", "bool", "int", "intbool", "elem"
}

var genericFns = map[string]genericFn{
	"sort.Ints":              {mut: true, exact: TInt},
	"sort.Strings":           {mut: true, exact: TString},
	"sort.Float64s":          {mut: true, exact: TFloat64},
	"sort.IntsAreSorted":     {exact: TInt, result: "bool"},
	"sort.StringsAreSorted":  {exact: TString, result: "bool"},
	"sort.Float64sAreSorted": {exact: TFloat64, result: "bool"},
	"sort.Slice":             {mut: true, extra: "less"},
	"sort.SliceStable":       {mut: true, extra: "less"},
	"sort.SliceIsSorted":     {extra: "less", result: "bool"},
	"sort.SearchInts":        {exact: TInt, extra: "val", result: "int"},
	"sort.SearchStrings":     {exact: TString, extra: "val", result: "int"},
	"sort.SearchFloat64s":    {exact: TFloat64, extra: "val", result: "int"},
	"slices.Sort":            {mut: true, cons: gOrdered},
	"slices.SortFunc":        {mut: true, extra: "cmp"},
	"slices.SortStableFunc":  {mut: true, extra: "cmp"},
	"slices.IsSorted":        {cons: gOrdered, result: "bool"},
	"slices.IsSortedFunc":    {extra: "cmp", result: "bool"},
	"slices.BinarySearch":    {cons: gOrdered, extra: "val", result: "intbool"},
	"slices.Contains":        {cons: gComparable, extra: "val", result: "bool"},
	"slices.ContainsFunc":    {extra: "pred", result: "bool"},
	"slices.Index":           {cons: gComparable, extra: "val", result: "int"},
	"slices.IndexFunc":       {extra: "pred", result: "int"},
	"slices.Equal":           {cons: gComparable, extra: "view", result: "bool"},
	"slices.Reverse":         {mut: true},
	"slices.Max":             {cons: gOrdered, result: "elem"},
	"slices.Min":             {cons: gOrdered, result: "elem"},
}

// GenericParam returns the type of a value parameter of element type t:
// t itself if it is Copy, else ref[t].
func GenericParam(t *Type) *Type {
	if IsCopy(t) {
		return t
	}
	return NewRef(t)
}

// genericCall checks a call of a sort or slices function.
func (c *checker) genericCall(e *ast.CallExpr, pkg string, sel *ast.Ident) TV {
	name := pkg + "." + sel.Name
	if name == "sort.Search" {
		return c.sortSearch(e)
	}
	g, ok := genericFns[name]
	if !ok {
		c.errorf(sel.Pos(), diag.Unsupported, "%s is not provided by GBC's package %s (docs/design/0014-stdlib.md)", name, pkg)
		c.argsOnly(e)
		return invalid
	}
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
	case g.exact != nil && !Identical(elem, g.exact):
		c.errorf(a.Pos(), diag.Type, "%s needs a slice of %s, not of %s", name, g.exact, elem)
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
		case "view":
			t = NewView(elem)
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

// sortSearch checks sort.Search(n int, f func(int) bool) int.
func (c *checker) sortSearch(e *ast.CallExpr) TV {
	if len(e.Args) != 2 {
		c.errorf(e.Pos(), diag.Type, "wrong number of arguments to sort.Search (have %d, want 2)", len(e.Args))
		c.argsOnly(e)
		return invalid
	}
	ft := NewFunc([]*Type{TInt}, TBool, false)
	params := []*Type{TInt, ft}
	for i, a := range e.Args {
		x := c.expr(a, params[i])
		if x.Type.Kind != Invalid && c.isValue(a, x) {
			c.assign(a, x, params[i], "argument to sort.Search")
		}
	}
	c.info.Calls[e] = &CallInfo{Kind: CallBuiltin, Name: "sort.Search", Params: params}
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	return TV{Mode: Value, Type: TInt}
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
