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

// inPlaceSliceFn reports slices.Delete and slices.Insert, provided by
// the compiler as in-place statements (0072 decision 12).
func inPlaceSliceFn(name string) bool { return name == "Delete" || name == "Insert" }

// sliceInPlace checks s = slices.Delete(s, i, j) and s = slices.Insert(s,
// i, v...), the same place on both sides, s an owned slice (0072 decision
// 12): an in-place update of s for any element type. Delete destroys the
// elements [i, j) and moves the tail down; Insert moves the values v in
// at i (a spread v... copies, so its elements must be Copy). Nothing past
// the new length stays readable.
func (c *checker) sliceInPlace(s *ast.AssignStmt, lts []*Type) bool {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 || lts[0] == nil {
		return false
	}
	call, ok := unparen(s.Rhs[0]).(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !inPlaceSliceFn(sel.Sel.Name) {
		return false
	}
	id, pk := c.userPkg(sel.X)
	if pk == nil || pk.Pkg == nil || !pk.Pkg.Std || pk.Path != "slices" {
		return false
	}
	c.info.Uses[id] = pk
	name := "slices." + sel.Sel.Name
	t := lts[0]
	u := Under(t)
	if t.Kind == Invalid {
		c.argsOnly(call)
		return true
	}
	if u.Kind != Slice {
		c.errorf(s.Lhs[0].Pos(), diag.Type, "%s changes an owned slice in place: %s has type %s", name, exprStr(s.Lhs[0]), t)
		c.argsOnly(call)
		return true
	}
	want := 3
	if sel.Sel.Name == "Insert" {
		want = 2
	}
	if len(call.Args) < want || sel.Sel.Name == "Delete" && len(call.Args) != want {
		c.errorf(call.Pos(), diag.Type, "wrong number of arguments to %s (have %d, want %d)", name, len(call.Args), want)
		c.argsOnly(call)
		return true
	}
	if !c.samePath(s.Lhs[0], call.Args[0]) {
		c.errorf(call.Args[0].Pos(), diag.Type, "%s changes a slice in place in GBC: use it as s = %s(s, ...), with the same slice on both sides", name, name)
		c.argsOnly(call)
		return true
	}
	c.expr(call.Args[0], nil)
	for _, a := range call.Args[1:want] {
		c.intIndex(a)
	}
	elem := u.Elem
	vals := call.Args[want:]
	if call.Ellipsis.IsValid() {
		if sel.Sel.Name != "Insert" || len(vals) != 1 {
			c.errorf(call.Ellipsis, diag.Type, "can only use ... with final argument in list")
			c.argsOnly(&ast.CallExpr{Args: vals})
			return true
		}
		x := c.expr(vals[0], nil)
		if x.Type.Kind != Invalid && c.isValue(vals[0], x) {
			vt := x.Type
			for !vt.Raw && (vt.Kind == Ref || vt.Kind == MutRef) {
				vt = vt.Elem
			}
			vu := Under(vt)
			switch {
			case (vu.Kind == Slice || IsView(vu)) && Identical(vu.Elem, elem):
				if !IsCopy(elem) {
					c.errorf(vals[0].Pos(), diag.Move, "%s(s, i, %s...) copies the elements, but %s is not copyable; insert them as separate arguments (moving each)", name, exprStr(vals[0]), elem)
				}
			default:
				c.errorf(vals[0].Pos(), diag.Type, "cannot use %s (type %s) as []%s value with ... in argument to %s", exprStr(vals[0]), x.Type, elem, name)
			}
		}
	} else {
		for _, v := range vals {
			x := c.expr(v, elem)
			if x.Type.Kind != Invalid && c.isValue(v, x) {
				c.assign(v, x, elem, "argument to "+name)
			}
		}
	}
	c.info.Calls[call] = &CallInfo{Kind: CallBuiltin, Name: name, ElemTyp: elem}
	c.info.Types[call.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	c.info.Types[call] = TV{Mode: Value, Type: t}
	return true
}
