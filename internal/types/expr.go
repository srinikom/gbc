package types

import (
	"go/ast"
	"go/constant"
	"go/token"
	"math"
	"strings"

	"gbc/internal/diag"
	"gbc/internal/stdscope"
)

var invalid = TV{Mode: Value, Type: TInvalid}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// Unparen strips parentheses.
func Unparen(e ast.Expr) ast.Expr { return unparen(e) }

// expr checks e and records its TV. hint is only used to elide composite
// literal types (e.g. elements of []Point{{1, 2}}).
func (c *checker) expr(e ast.Expr, hint *Type) TV {
	if tv, ok := c.pre[e]; ok { // checked by expandArgs
		delete(c.pre, e)
		return tv
	}
	tv := c.expr0(e, hint)
	if tv.Type == nil {
		tv.Type = TInvalid
	}
	c.info.Types[e] = tv
	return tv
}

func (c *checker) expr0(e ast.Expr, hint *Type) TV {
	switch e.(type) {
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.IndexListExpr:
		// a generic function used as a value infers its type arguments
		// from the target type (0029 decision 2)
		old := c.valueHint
		c.valueHint = hint
		defer func() { c.valueHint = old }()
	}
	switch e := e.(type) {
	case *ast.BadExpr:
		return invalid
	case *ast.Ident:
		return c.ident(e)
	case *ast.BasicLit:
		var t *Type
		switch e.Kind {
		case token.INT:
			t = TUInt
		case token.FLOAT:
			t = TUFloat
		case token.CHAR:
			t = TURune
		case token.STRING:
			t = TUString
		case token.IMAG:
			t = TUComplex // docs/design/0053-complex-numbers.md
		default:
			c.errorf(e.Pos(), diag.Syntax, "malformed literal %s", e.Value)
			return invalid
		}
		v := constant.MakeFromLiteral(e.Value, e.Kind, 0)
		if v.Kind() == constant.Unknown {
			c.errorf(e.Pos(), diag.Syntax, "malformed literal %s", e.Value)
			return invalid
		}
		return TV{Mode: Constant, Type: t, Val: v}
	case *ast.ParenExpr:
		return c.expr(e.X, hint)
	case *ast.CompositeLit:
		t := c.compositeLit(e, hint)
		return TV{Mode: Value, Type: t}
	case *ast.SelectorExpr:
		return c.selector(e)
	case *ast.IndexExpr:
		return c.index(e)
	case *ast.SliceExpr:
		x := c.expr(e.X, nil)
		if x.Type.Kind == Invalid {
			return invalid
		}
		if !IsString(x.Type) {
			return c.sliceView(e, x)
		}
		if e.Slice3 {
			c.errorf(e.Pos(), diag.Type, "3-index slice of string")
		}
		for _, ix := range []ast.Expr{e.Low, e.High} {
			if ix != nil {
				c.intIndex(ix)
			}
		}
		if IsUntyped(x.Type) {
			c.convert(e.X, x, TString)
		}
		return TV{Mode: Value, Type: TString}
	case *ast.StarExpr:
		x := c.expr(e.X, nil)
		switch x.Mode {
		case TypeExpr:
			if x.Type.Kind == Fn {
				return TV{Mode: TypeExpr, Type: WithOwned(x.Type, true)}
			}
			return TV{Mode: TypeExpr, Type: NewBox(x.Type)}
		}
		if IsIfaceRef(x.Type) && !x.Type.AnySlot {
			c.errorf(e.Pos(), diag.Type, "cannot dereference interface reference %s: it designates the dynamic value; call its methods or use a type assertion", exprStr(e.X))
			return invalid
		}
		switch x.Type.Kind {
		case Invalid:
			return invalid
		case Box, Ref, MutRef, Rc, Arc, Guard:
			return TV{Mode: Variable, Type: x.Type.Elem}
		}
		c.errorf(e.Pos(), diag.Type, "invalid indirect of %s (type %s)", exprStr(e.X), x.Type)
		return invalid
	case *ast.UnaryExpr:
		return c.unary(e, hint)
	case *ast.BinaryExpr:
		return c.binaryHint(e, hint)
	case *ast.CallExpr:
		return c.call(e, hint)
	case *ast.ArrayType, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType, *ast.StructType:
		return TV{Mode: TypeExpr, Type: c.typ(e)}
	case *ast.FuncLit:
		return c.funcLit(e, false)
	case *ast.TypeAssertExpr:
		return c.typeAssert(e, false)
	case *ast.KeyValueExpr:
		c.errorf(e.Pos(), diag.Type, "unexpected key:value expression")
		return invalid
	case *ast.IndexListExpr:
		if c.isGenericTypeExpr(e.X) {
			return TV{Mode: TypeExpr, Type: c.typ(e)}
		}
		if g, targs := c.genericFuncExpr(e); g != nil {
			return c.genericFuncValue(e, g, targs)
		}
		c.unsupported(e.Pos(), "generic instantiation")
		return invalid
	case *ast.Ellipsis:
		c.unsupported(e.Pos(), "...")
		return invalid
	}
	c.errorf(e.Pos(), diag.Syntax, "unexpected expression")
	return invalid
}

// viewBase returns the element type of a sliceable non-string operand
// (slice or array, possibly behind boxes/references, or a view), or nil.
func viewBase(t *Type) *Type {
	if IsView(t) {
		return t.Elem
	}
	t, _, _ = derefAll(t)
	if IsView(t) || IsMaybe(t) {
		return t.Elem
	}
	u := Under(t)
	if u.Kind == Slice || u.Kind == Array {
		return u.Elem
	}
	return nil
}

// sliceView checks s[a:b] on a slice, array or view: a shared borrow of the
// elements, typed view[T] (see docs/design/0003-slice-views.md).
func (c *checker) sliceView(e *ast.SliceExpr, x TV) TV {
	elem := viewBase(x.Type)
	if elem == nil {
		c.errorf(e.Pos(), diag.Type, "cannot slice %s (type %s)", exprStr(e.X), x.Type)
		return invalid
	}
	if !c.isValue(e.X, x) {
		return invalid
	}
	if e.Slice3 {
		c.errorf(e.Pos(), diag.Unsupported, "3-index slices are not supported: views have no capacity")
	}
	for _, ix := range []ast.Expr{e.Low, e.High} {
		if ix != nil {
			c.intIndex(ix)
		}
	}
	return TV{Mode: Value, Type: NewView(elem)}
}

func (c *checker) ident(e *ast.Ident) TV {
	if e.Name == "_" {
		c.errorf(e.Pos(), diag.Type, "cannot use _ as value")
		return invalid
	}
	if e.Name == "iota" && len(c.iotaStack) > 0 && c.scope.Lookup("iota") == nil {
		return TV{Mode: Constant, Type: TUInt, Val: constant.MakeInt64(c.iotaStack[len(c.iotaStack)-1])}
	}
	if v := c.synth[e]; v != nil { // a result of g() in f(g())
		c.info.Uses[e] = v
		return TV{Mode: Variable, Type: v.Type}
	}
	o := c.scope.Lookup(e.Name)
	if o == nil && c.pendingConsts[e.Name] != nil {
		// a package-level constant declared later (0063 decision 1)
		c.pendingConst(e)
		if o = c.scope.Lookup(e.Name); o == nil {
			return invalid // a cycle or an error in it, reported
		}
	}
	if o == nil {
		c.errorf(e.Pos(), diag.Type, "undefined: %s", e.Name)
		return invalid
	}
	c.info.Uses[e] = o
	return c.objTV(e, e, o)
}

// objTV is the operand denoted by an identifier or qualified identifier e
// (id is the identifier naming o).
func (c *checker) objTV(e ast.Expr, id *ast.Ident, o Object) TV {
	switch o := o.(type) {
	case *Var:
		if o.Global {
			c.noteRef(o)
			c.resolveSpec(o.spec)
			if o.Type.Kind == Invalid {
				return invalid
			}
			return TV{Mode: Variable, Type: o.Type}
		}
		if o.Type.Kind == WaitGroup {
			c.errorf(e.Pos(), diag.Type, "sync.WaitGroup %s cannot be copied, moved or borrowed; use %s.Go(func() {...}) and %s.Wait() (docs/design/0010-concurrency.md)", id.Name, id.Name, id.Name)
			return invalid
		}
		return TV{Mode: Variable, Type: o.Type}
	case *Const:
		if o.Type == TUNil {
			return TV{Mode: Value, Type: TUNil}
		}
		return TV{Mode: Constant, Type: o.Type, Val: o.Val}
	case *TypeName:
		if o.Generic != nil {
			c.errorf(e.Pos(), diag.Type, "cannot use generic type %s without instantiation", o.Name)
			return invalid
		}
		return TV{Mode: TypeExpr, Type: o.Type()}
	case *Func:
		if o.Generic != nil {
			return c.genericFuncValue(e, o, nil)
		}
		sig := o.Sig()
		if o.HasNamedLifetimes() {
			c.errorf(e.Pos(), diag.Unsupported, "function %s names lifetimes in its signature and cannot be used as a function value (function types elide lifetimes)", exprStr(e))
			return invalid
		}
		c.noteRef(o)
		c.info.FuncVals[id] = o
		return TV{Mode: Value, Type: sig}
	case *Builtin:
		// Calls of builtins never get here; any other use is reported now,
		// because an invalid type would otherwise be taken for an error
		// reported earlier.
		c.errorf(e.Pos(), diag.Unsupported, "built-in %s must be called directly", id.Name)
		return invalid
	case *PkgName:
		// pkg.F(...) is resolved before checking operands
		c.errorf(e.Pos(), diag.Type, "use of package %s without selector", id.Name)
		return invalid
	}
	return invalid
}

func (c *checker) compositeLit(e *ast.CompositeLit, hint *Type) *Type {
	var t *Type
	switch {
	case e.Type != nil:
		if at, ok := e.Type.(*ast.ArrayType); ok && at.Len != nil {
			if _, ok := at.Len.(*ast.Ellipsis); ok {
				elem := c.typ(at.Elt)
				c.noRefInside(elem, at.Elt.Pos(), "a slice or array")
				t = NewArray(elem, int64(len(e.Elts)))
				t.Len = -1 // [...]: the highest index + 1, set below
				break
			}
		}
		t = c.typ(e.Type)
	case hint != nil:
		t = hint
	default:
		c.errorf(e.Pos(), diag.Type, "missing type in composite literal")
		return TInvalid
	}
	boxed := false
	if e.Type == nil && t.Kind == Box {
		// []*T{{...}} elides &T{...}
		boxed = true
		t = t.Elem
	}
	u := Under(t)
	switch u.Kind {
	case Invalid:
	case Struct:
		keyed := len(e.Elts) > 0
		for _, el := range e.Elts {
			if _, ok := el.(*ast.KeyValueExpr); !ok {
				keyed = false
			}
		}
		set := make([]bool, len(u.Fields))
		if keyed {
			for _, el := range e.Elts {
				kv := el.(*ast.KeyValueExpr)
				id, ok := kv.Key.(*ast.Ident)
				if !ok {
					c.errorf(kv.Key.Pos(), diag.Type, "invalid field name %s in struct literal", exprStr(kv.Key))
					continue
				}
				i := u.FieldIndex(id.Name)
				if i < 0 {
					c.errorf(id.Pos(), diag.Type, "unknown field %s in struct literal of type %s", id.Name, t)
					continue
				}
				if t.Kind == Named && c.foreign(t.Name.Pkg, id.Name) {
					c.errorf(id.Pos(), diag.Type, "cannot refer to unexported field %s in struct literal of type %s", id.Name, t)
				}
				if set[i] {
					c.errorf(id.Pos(), diag.Type, "duplicate field name %s in struct literal", id.Name)
				}
				set[i] = true
				ft := u.Fields[i].Type
				c.assign(kv.Value, c.expr(kv.Value, ft), ft, "struct literal")
			}
		} else if len(e.Elts) > 0 {
			for i, el := range e.Elts {
				if _, ok := el.(*ast.KeyValueExpr); ok {
					c.errorf(el.Pos(), diag.Type, "mixture of field:value and value elements in struct literal")
					continue
				}
				if i >= len(u.Fields) {
					c.errorf(el.Pos(), diag.Type, "too many values in struct literal of type %s", t)
					break
				}
				if t.Kind == Named && c.foreign(t.Name.Pkg, u.Fields[i].Name) {
					c.errorf(el.Pos(), diag.Type, "implicit assignment to unexported field %s in struct literal of type %s", u.Fields[i].Name, t)
				}
				set[i] = true
				ft := u.Fields[i].Type
				c.assign(el, c.expr(el, ft), ft, "struct literal")
			}
			if len(e.Elts) < len(u.Fields) {
				c.errorf(e.Rbrace, diag.Type, "too few values in struct literal of type %s", t)
			}
		}
		for i, f := range u.Fields {
			if !set[i] && !Zeroable(f.Type) {
				c.errorf(e.Pos(), diag.Type, "missing field %s in struct literal: type %s has no zero value", f.Name, f.Type)
			}
		}
	case Slice, Array:
		c.listLit(e, u)
	case Map:
		seen := map[string]bool{}
		for _, el := range e.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				c.errorf(el.Pos(), diag.Type, "missing key in map literal")
				c.expr(el, u.Elem)
				continue
			}
			if c.assign(kv.Key, c.expr(kv.Key, u.Key), u.Key, "map literal") {
				if tv := c.info.Types[kv.Key]; tv.Mode == Constant && tv.Val != nil {
					k := tv.Val.ExactString()
					if seen[k] {
						c.errorf(kv.Key.Pos(), diag.Type, "duplicate key %s in map literal", exprStr(kv.Key))
					}
					seen[k] = true
				}
			}
			c.assign(kv.Value, c.expr(kv.Value, u.Elem), u.Elem, "map literal")
		}
	case CountWG:
		// sync.CountingWaitGroup{}: its zero value (0060 decision 1)
		if len(e.Elts) > 0 {
			c.errorf(e.Elts[0].Pos(), diag.Type, "too many values in %s{...} (it has no fields; use %s{})", t, t)
			return TInvalid
		}
	default:
		c.errorf(e.Pos(), diag.Type, "invalid composite literal type %s", t)
		return TInvalid
	}
	if boxed {
		return NewBox(t)
	}
	return t
}

// derefAll strips boxes and references for auto-dereferencing selectors and
// method calls. It reports whether a shared reference was crossed.
func derefAll(t *Type) (*Type, int, bool) {
	n, shared := 0, false
	for AutoDeref(t) {
		if DerefShared(t) {
			shared = true
		}
		t = t.Elem
		n++
	}
	return t, n, shared
}

func (c *checker) selector(e *ast.SelectorExpr) TV {
	if id, pk := c.userPkg(e.X); pk != nil {
		o := c.pkgObject(e, id, pk)
		if o == nil {
			return invalid
		}
		tv := c.objTV(e, e.Sel, o)
		c.info.Types[e.Sel] = tv
		return tv
	}
	if id, ok := e.X.(*ast.Ident); ok {
		if pk, ok := c.scope.Lookup(id.Name).(*PkgName); ok {
			c.info.Uses[id] = pk
			if f := c.info.FmtValues[e.Sel.Name]; f != nil && pk.Path == "fmt" {
				// a fmt function as a value (0032 decision 4)
				tv := c.objTV(e, e.Sel, f)
				c.info.Uses[e.Sel] = f
				c.info.Types[e.Sel] = tv
				return tv
			}
			c.errorf(e.Pos(), diag.Unsupported, "%s.%s can only be called directly", id.Name, e.Sel.Name)
			return invalid
		}
	}
	x := c.expr(e.X, nil)
	if x.Mode == TypeExpr {
		c.unsupported(e.Pos(), "method expression")
		return invalid
	}
	if x.Type.Kind == Invalid {
		return invalid
	}
	if px, ok := c.promote(e, x); ok {
		x = px // e.X is now the explicit path through embedded fields
	} else if px.Type.Kind == Invalid {
		return invalid // reported
	}
	t, n, shared := derefAll(x.Type)
	mode := x.Mode
	if n > 0 {
		mode = Variable
	}
	if st := StructOf(t); st != nil {
		if i := st.FieldIndex(e.Sel.Name); i >= 0 {
			if t.Kind == Named && c.foreign(t.Name.Pkg, e.Sel.Name) && !c.promoted[e] {
				c.errorf(e.Sel.Pos(), diag.Type, "%s undefined (field %s of %s is not exported)", exprStr(e), e.Sel.Name, t)
				return invalid
			}
			c.info.Fields[e] = i
			if mode != Variable {
				mode = Value
			}
			return TV{Mode: mode, Type: st.Fields[i].Type}
		}
	}
	if IsIface(t) {
		if i := t.MethodIndex(e.Sel.Name); i >= 0 {
			m := Under(t).Methods[i]
			return c.methodValue(e, x, &MethodVal{Iface: t, Index: i, Mut: m.Mut, Sig: m.Sig}, shared)
		}
	}
	if t.Kind == Named {
		if m, ok := t.Name.Methods[e.Sel.Name]; ok {
			return c.methodValue(e, x, &MethodVal{Func: m, Mut: m.RecvKind == RecvMut, Sig: m.Sig()}, shared)
		}
	}
	if t.Kind == Named && t.Name.Pkg != nil && t.Name.Pkg.Std {
		// a method out of scope by design (0064): os.Process.WithHandle
		if why := stdscope.Member(t.Name.Pkg.Path, t.Name.Pkg.Name, t.Name.Name+"."+e.Sel.Name); why != "" {
			c.errorf(e.Sel.Pos(), diag.Unsupported, "%s", why)
			return invalid
		}
	}
	c.errorf(e.Sel.Pos(), diag.Type, "%s undefined (type %s has no field or method %s)", exprStr(e), x.Type, e.Sel.Name)
	return invalid
}

func (c *checker) intIndex(ix ast.Expr) TV {
	tv := c.expr(ix, nil)
	if tv.Type.Kind == Invalid {
		return tv
	}
	if !IsInteger(tv.Type) && !(tv.Mode == Constant && isIntegral(tv.Val)) {
		c.errorf(ix.Pos(), diag.Type, "invalid index %s (type %s must be integer)", exprStr(ix), tv.Type)
		return invalid
	}
	if IsUntyped(tv.Type) {
		tv = c.convert(ix, tv, TInt)
	}
	if tv.Mode == Constant && constant.Sign(tv.Val) < 0 {
		c.errorf(ix.Pos(), diag.Type, "invalid index %s (index must be non-negative)", exprStr(ix))
	}
	return tv
}

func (c *checker) index(e *ast.IndexExpr) TV {
	if id, ok := e.X.(*ast.Ident); ok {
		if b, ok := c.scope.Lookup(id.Name).(*Builtin); ok && (isRefCtor(b.Name) || isWrapCtor(b.Name)) {
			return TV{Mode: TypeExpr, Type: c.typ(e)}
		}
	}
	if c.isGenericTypeExpr(e.X) {
		return TV{Mode: TypeExpr, Type: c.typ(e)}
	}
	if g, targs := c.genericFuncExpr(e); g != nil {
		return c.genericFuncValue(e, g, targs)
	}
	x := c.expr(e.X, nil)
	if x.Mode == TypeExpr || x.Mode == FuncMode {
		c.unsupported(e.Pos(), "generic instantiation")
		return invalid
	}
	if x.Type.Kind == Invalid {
		c.intIndex(e.Index)
		return invalid
	}
	t, n, _ := derefAll(x.Type)
	mode := x.Mode
	if n > 0 {
		mode = Variable
	}
	if u := Under(t); u.Kind == Map {
		mi := &MapIndex{Map: u}
		c.info.MapIndex[e] = mi
		if !c.mapKey(e.Index, u, mi) {
			return invalid
		}
		return TV{Mode: Variable, Type: u.Elem}
	}
	idx := c.intIndex(e.Index)
	if IsView(t) || IsMaybe(t) {
		return TV{Mode: Variable, Type: t.Elem}
	}
	u := Under(t)
	switch u.Kind {
	case String, UntypedString:
		if IsUntyped(x.Type) {
			c.convert(e.X, x, TString)
		}
		return TV{Mode: Value, Type: TUint8}
	case Slice:
		return TV{Mode: Variable, Type: u.Elem}
	case Array:
		if idx.Mode == Constant {
			if v, ok := constant.Int64Val(idx.Val); ok && v >= u.Len {
				c.errorf(e.Index.Pos(), diag.Type, "invalid index %s (out of bounds for %d-element array)", exprStr(e.Index), u.Len)
			}
		}
		if mode != Variable {
			mode = Value
		}
		return TV{Mode: mode, Type: u.Elem}
	}
	c.errorf(e.Pos(), diag.Type, "invalid operation: cannot index %s (type %s)", exprStr(e.X), x.Type)
	return invalid
}

// mapKey checks the key of a map index or delete: K, or ref[K]/mut[K]
// (recorded in mi.KeyRef when mi is not nil).
func (c *checker) mapKey(k ast.Expr, m *Type, mi *MapIndex) bool {
	kx := c.expr(k, m.Key)
	if kx.Type.Kind == Invalid {
		return false
	}
	if (kx.Type.Kind == Ref || kx.Type.Kind == MutRef) && Identical(kx.Type.Elem, m.Key) {
		if mi != nil {
			mi.KeyRef = true
		}
		return true
	}
	return c.assign(k, kx, m.Key, "map index")
}

// mapIndexOf returns the map index info of e (parentheses stripped), or nil.
func (c *checker) mapIndexOf(e ast.Expr) (*ast.IndexExpr, *MapIndex) {
	ix, ok := unparen(e).(*ast.IndexExpr)
	if !ok {
		return nil, nil
	}
	return ix, c.info.MapIndex[ix]
}

// mapInsert checks a map index used as the target of an inserting write
// (m[k] = v, m[k] op= v, m[k]++): the key is moved into the map.
func (c *checker) mapInsert(e ast.Expr) {
	ix, mi := c.mapIndexOf(e)
	if mi == nil {
		return
	}
	if mi.KeyRef && !IsCopy(mi.Map.Key) {
		c.errorf(ix.Index.Pos(), diag.Move, "cannot insert borrowed key %s into %s: the map owns its keys; insert clone(%s)", exprStr(ix.Index), exprStr(ix.X), exprStr(ix.Index))
	}
}

func (c *checker) unary(e *ast.UnaryExpr, hint *Type) TV {
	switch e.Op {
	case token.AND:
		if fl, ok := unparen(e.X).(*ast.FuncLit); ok {
			tv := c.funcLit(fl, true)
			c.info.Types[e.X] = tv
			return tv
		}
		if sel, ok := unparen(e.X).(*ast.SelectorExpr); ok {
			x := c.expr(sel, nil)
			if mv := c.info.MethodVals[sel]; mv != nil {
				if x.Type.Kind == Invalid {
					return invalid
				}
				mv.Owned = true
				if mv.Func != nil && Borrows(mv.Func.RecvBase.Type()) {
					c.errorf(e.Pos(), diag.Lifetime, "owning method value &%s cannot hold a receiver of borrowing type: the closure may outlive the borrowed data", exprStr(sel))
					return invalid
				}
				return TV{Mode: Value, Type: WithOwned(mv.Sig, true)}
			}
			if x.Type.Kind == Invalid {
				return invalid
			}
		}
		if cl, ok := unparen(e.X).(*ast.CompositeLit); ok && !c.borrowAny[e] {
			var h *Type
			if hint != nil && hint.Kind == Box {
				h = hint.Elem
			}
			t := c.compositeLit(cl, h)
			c.info.Types[e.X] = TV{Mode: Value, Type: t}
			if t.Kind == Invalid {
				return invalid
			}
			if containsRef(t) && !boxOfBorrowing(t) {
				// &S{...} of a borrowing struct is a box holding its loans
				// (*S[a], 0052 decision 5); other references are not boxed
				c.noRefInside(t, e.Pos(), "a box")
				return invalid
			}
			return TV{Mode: Value, Type: NewBox(t)}
		}
		var elemHint *Type
		if hint != nil && hint.Kind == Ref {
			elemHint = hint.Elem
		}
		x := c.expr(e.X, elemHint)
		if x.Type.Kind == Invalid {
			return invalid
		}
		if x.Mode == Constant {
			// &"literal": a borrow of static storage (docs/design/0014-stdlib.md)
			t := elemHint
			if t == nil || !IsBasic(Under(t)) || IsUntyped(t) {
				x = c.defaultType(e.X, x)
				t = x.Type
			} else if !c.assign(e.X, x, t, "borrowed constant") {
				return invalid
			}
			c.info.Types[e.X] = TV{Mode: Constant, Type: t, Val: x.Val}
			if c.borrowAny[e] {
				// an implicit borrow for a ...ref[I] argument: a
				// temporary for the statement, like other temporaries
				c.info.BorrowTemps[e] = t
			}
			return TV{Mode: Value, Type: NewRef(t)}
		}
		if x.Mode != Variable && c.borrowAny[e] {
			// a temporary argument of a ...ref[I] parameter (0032
			// decision 5): materialized for the statement and borrowed
			t := x.Type
			if t == TUNil && elemHint != nil {
				t = elemHint
				if !c.assign(e.X, x, t, "argument") {
					return invalid
				}
			} else if IsUntyped(t) {
				t = c.defaultType(e.X, x).Type
			}
			if containsRef(t) {
				c.errorf(e.Pos(), diag.Type, "cannot borrow %s: it is a temporary reference value", exprStr(e.X))
				return invalid
			}
			c.info.BorrowTemps[e] = t
			return TV{Mode: Value, Type: NewRef(t)}
		}
		if x.Mode != Variable {
			c.errorf(e.Pos(), diag.Type, "cannot borrow %s: it is not an addressable place (assign it to a variable first)", exprStr(e.X))
			return invalid
		}
		if IsRef(x.Type) {
			c.errorf(e.Pos(), diag.Unsupported, "cannot borrow reference variable %s: references to references are not supported (use %s directly, or &*%s to reborrow)", exprStr(e.X), exprStr(e.X), exprStr(e.X))
			return invalid
		}
		if IsMaybe(x.Type) {
			c.errorf(e.Pos(), diag.Type, "cannot borrow %s field %s itself; borrow its elements: %s[:]", x.Type, exprStr(e.X), exprStr(e.X))
			return invalid
		}
		return TV{Mode: Value, Type: NewRef(x.Type)}
	case token.ARROW:
		return c.recvExpr(e)
	}
	x := c.expr(e.X, nil)
	if x.Type.Kind == Invalid {
		return invalid
	}
	ok := false
	switch e.Op {
	case token.SUB, token.ADD:
		ok = IsNumeric(x.Type)
	case token.NOT:
		ok = IsBoolean(x.Type)
	case token.XOR:
		ok = IsInteger(x.Type)
	}
	if !ok {
		c.errorf(e.Pos(), diag.Type, "invalid operation: operator %s not defined on %s (type %s)", e.Op, exprStr(e.X), x.Type)
		return invalid
	}
	if x.Mode == Constant {
		var prec uint
		if IsUnsigned(x.Type) {
			prec = uint(sizeOf(Under(x.Type)) * 8)
		}
		v := constant.UnaryOp(e.Op, x.Val, prec)
		if !IsUntyped(x.Type) {
			if !c.representable(e, v, x.Type) {
				return invalid
			}
			v = roundConst(v, x.Type)
		}
		return TV{Mode: Constant, Type: x.Type, Val: v}
	}
	return TV{Mode: Value, Type: x.Type}
}

func isComparison(op token.Token) bool {
	switch op {
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		return true
	}
	return false
}

func untypedRank(t *Type) int {
	switch t.Kind {
	case UntypedInt:
		return 1
	case UntypedRune:
		return 2
	case UntypedFloat:
		return 3
	case UntypedComplex:
		return 4
	}
	return 0
}

func (c *checker) binary(e *ast.BinaryExpr) TV { return c.binaryHint(e, nil) }

// binaryHint checks e; hint is the type of e's context, which a
// non-constant shift of an untyped constant takes (0063 decision 2).
func (c *checker) binaryHint(e *ast.BinaryExpr, hint *Type) TV {
	if tv, ok := c.ifaceRefNil(e); ok {
		return tv
	}
	var x, y TV
	sx, sy := c.untypedShift(e.X), c.untypedShift(e.Y)
	switch {
	case e.Op == token.SHL || e.Op == token.SHR:
		x, y = c.expr(e.X, nil), c.expr(e.Y, nil)
	case sx && !sy:
		y = c.expr(e.Y, nil)
		x = c.expr(e.X, shiftHint(e.Op, y, hint))
	case sy && !sx:
		x = c.expr(e.X, nil)
		y = c.expr(e.Y, shiftHint(e.Op, x, hint))
	case sx && sy && !isComparison(e.Op):
		x, y = c.expr(e.X, hint), c.expr(e.Y, hint)
	default:
		x, y = c.expr(e.X, nil), c.expr(e.Y, nil)
	}
	if x.Type.Kind == Invalid || y.Type.Kind == Invalid {
		return invalid
	}
	if x.Mode == TypeExpr || y.Mode == TypeExpr || x.Mode == NoValue || y.Mode == NoValue ||
		x.Mode == FuncMode || y.Mode == FuncMode || x.Mode == BuiltinMode || y.Mode == BuiltinMode {
		c.errorf(e.Pos(), diag.Type, "invalid operand in %s", exprStr(e))
		return invalid
	}
	if e.Op == token.SHL || e.Op == token.SHR {
		return c.shift(e, x, y, hint)
	}
	// nil comparisons for boxes and slices.
	if (e.Op == token.EQL || e.Op == token.NEQ) && (x.Type == TUNil || y.Type == TUNil) {
		other, otherE := x, e.X
		if x.Type == TUNil {
			other, otherE = y, e.Y
		}
		u := Under(other.Type)
		if other.Type == TUNil {
			c.errorf(e.Pos(), diag.Type, "invalid operation: %s (operator %s not defined on nil)", exprStr(e), e.Op)
			return invalid
		}
		if u.Kind != Box && u.Kind != Slice && u.Kind != OwnFn && u.Kind != StaticFn && u.Kind != Iface && u.Kind != Map && u.Kind != Chan && u.Kind != Rc && u.Kind != Arc && !IsNilable(other.Type) {
			if IsIfaceRef(other.Type) {
				c.errorf(e.Pos(), diag.Type, "invalid operation: %s (borrowed interface %s is never nil)", exprStr(e), other.Type)
				return invalid
			}
			c.errorf(e.Pos(), diag.Type, "invalid operation: mismatched types %s and untyped nil", other.Type)
			return invalid
		}
		_ = otherE
		if x.Type == TUNil {
			c.info.Types[e.X] = TV{Mode: Value, Type: other.Type}
		} else {
			c.info.Types[e.Y] = TV{Mode: Value, Type: other.Type}
		}
		return TV{Mode: Value, Type: TBool}
	}
	// error values compare by identity (docs/design/0014-stdlib.md).
	if (e.Op == token.EQL || e.Op == token.NEQ) && IsErrorish(x.Type) && IsErrorish(y.Type) {
		return TV{Mode: Value, Type: TBool}
	}
	// Unify operand types.
	switch {
	case IsUntyped(x.Type) && IsUntyped(y.Type):
		if x.Mode == Constant && y.Mode == Constant {
			xr, yr := untypedRank(x.Type), untypedRank(y.Type)
			if xr > 0 && yr > 0 {
				if yr > xr {
					x.Type = y.Type
				}
				y.Type = x.Type
			}
		} else if IsBoolean(x.Type) && IsBoolean(y.Type) {
			x.Type, y.Type = TBool, TBool
		}
	case IsUntyped(x.Type):
		x = c.convert(e.X, x, y.Type)
	case IsUntyped(y.Type):
		y = c.convert(e.Y, y, x.Type)
	}
	if x.Type.Kind == Invalid || y.Type.Kind == Invalid {
		return invalid
	}
	if (e.Op == token.EQL || e.Op == token.NEQ) && IsNilable(x.Type) && IsNilable(y.Type) && Identical(x.Type.Elem, y.Type.Elem) {
		return TV{Mode: Value, Type: TBool} // pointer identity (0058 decision 1)
	}
	if (e.Op == token.EQL || e.Op == token.NEQ) && IsShared(x.Type) && Identical(x.Type, y.Type) {
		// handle identity: two rc/arc handles of one type point at the
		// same object (0073 decision 5); reads no memory, changes no count
		return TV{Mode: Value, Type: TBool}
	}
	if !Identical(x.Type, y.Type) {
		c.errorf(e.Pos(), diag.Type, "invalid operation: %s (mismatched types %s and %s)", exprStr(e), x.Type, y.Type)
		return invalid
	}
	t := x.Type
	var ok bool
	switch e.Op {
	case token.LAND, token.LOR:
		ok = IsBoolean(t)
	case token.EQL, token.NEQ:
		ok = ComparableValue(t)
		if !ok && IsAggregate(t) {
			c.errorf(e.Pos(), diag.Type, "invalid operation: %s (type %s is not comparable: %s)", exprStr(e), t, NotComparableWhy(t))
			return invalid
		}
	case token.LSS, token.LEQ, token.GTR, token.GEQ:
		ok = IsOrdered(t)
	case token.ADD:
		ok = IsNumeric(t) || IsString(t)
	case token.SUB, token.MUL, token.QUO:
		ok = IsNumeric(t)
	case token.REM, token.AND, token.OR, token.XOR, token.AND_NOT:
		ok = IsInteger(t)
	}
	if !ok && (e.Op == token.EQL || e.Op == token.NEQ) && (IsIface(t) || IsIfaceRef(t)) {
		c.errorf(e.Pos(), diag.Unsupported, "invalid operation: %s (interface values can only be compared with nil; only error values compare with each other)", exprStr(e))
		return invalid
	}
	if !ok {
		c.errorf(e.Pos(), diag.Type, "invalid operation: operator %s not defined on %s (type %s)", e.Op, exprStr(e.X), t)
		return invalid
	}
	if x.Mode == Constant && y.Mode == Constant {
		if isComparison(e.Op) {
			return TV{Mode: Constant, Type: TUBool, Val: constant.MakeBool(constant.Compare(x.Val, e.Op, y.Val))}
		}
		if (e.Op == token.QUO || e.Op == token.REM) && constant.Sign(y.Val) == 0 {
			c.errorf(e.Y.Pos(), diag.Type, "invalid operation: division by zero")
			return invalid
		}
		op := e.Op
		if op == token.QUO && IsInteger(t) {
			op = token.QUO_ASSIGN // integer division in go/constant
		}
		v := constant.BinaryOp(x.Val, op, y.Val)
		if IsInteger(t) && !IsUntyped(t) {
			v = wrapConst(v, Under(t))
		}
		if !IsUntyped(t) {
			if !c.representable(e, v, t) {
				return invalid
			}
			v = roundConst(v, t)
		}
		return TV{Mode: Constant, Type: t, Val: v}
	}
	if (e.Op == token.QUO || e.Op == token.REM) && y.Mode == Constant && IsInteger(t) && constant.Sign(y.Val) == 0 {
		c.errorf(e.Y.Pos(), diag.Type, "invalid operation: division by zero")
	}
	if isComparison(e.Op) {
		if IsUntyped(x.Type) {
			c.convert(e.X, x, Default(x.Type))
			c.convert(e.Y, y, Default(y.Type))
		}
		return TV{Mode: Value, Type: TBool}
	}
	return TV{Mode: Value, Type: t}
}

// wrapConst is a no-op hook: typed constant overflow is reported by
// representable, matching Go.
func wrapConst(v constant.Value, _ *Type) constant.Value { return v }

// shiftHint is the context type of the operand of a binary operation
// whose other operand is other (Go: an untyped constant in a
// non-constant shift takes the type it would have without the shift).
func shiftHint(op token.Token, other TV, hint *Type) *Type {
	if other.Type != nil && !IsUntyped(other.Type) {
		return other.Type
	}
	if isComparison(op) {
		return nil
	}
	return hint
}

// untypedShift reports whether e may be a non-constant shift of an
// untyped constant (1 << k), alone or in arithmetic with untyped
// constants (1<<k - 1), whose type comes from its context.
func (c *checker) untypedShift(e ast.Expr) bool {
	switch e := unparen(e).(type) {
	case *ast.BinaryExpr:
		switch e.Op {
		case token.SHL, token.SHR:
			return c.untypedConstSyntax(e.X) && !c.untypedConstSyntax(e.Y)
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM, token.AND, token.OR, token.XOR, token.AND_NOT:
			return c.untypedShift(e.X) && (c.untypedShift(e.Y) || c.untypedConstSyntax(e.Y)) ||
				c.untypedShift(e.Y) && c.untypedConstSyntax(e.X)
		}
	case *ast.UnaryExpr:
		return (e.Op == token.SUB || e.Op == token.ADD || e.Op == token.XOR) && c.untypedShift(e.X)
	}
	return false
}

// untypedConstSyntax reports whether e is an untyped constant
// expression by its syntax: literals, untyped constants and operations
// on them.
func (c *checker) untypedConstSyntax(e ast.Expr) bool {
	switch e := unparen(e).(type) {
	case *ast.BasicLit:
		return e.Kind == token.INT || e.Kind == token.CHAR || e.Kind == token.FLOAT
	case *ast.Ident:
		if e.Name == "iota" && len(c.iotaStack) > 0 {
			return true
		}
		k, ok := c.scope.Lookup(e.Name).(*Const)
		return ok && IsUntyped(k.Type)
	case *ast.BinaryExpr:
		return !isComparison(e.Op) && c.untypedConstSyntax(e.X) && c.untypedConstSyntax(e.Y)
	case *ast.UnaryExpr:
		return c.untypedConstSyntax(e.X)
	}
	return false
}

func (c *checker) shift(e *ast.BinaryExpr, x, y TV, hint *Type) TV {
	if !IsInteger(y.Type) && !(y.Mode == Constant && isIntegral(y.Val)) {
		c.errorf(e.Y.Pos(), diag.Type, "invalid shift count %s", exprStr(e.Y))
		return invalid
	}
	if y.Mode == Constant && constant.Sign(y.Val) < 0 {
		c.errorf(e.Y.Pos(), diag.Type, "invalid negative shift count %s", exprStr(e.Y))
		return invalid
	}
	if IsUntyped(y.Type) {
		y = c.convert(e.Y, y, TUint)
	}
	if x.Mode == Constant && y.Mode == Constant {
		if !isIntegral(x.Val) {
			c.errorf(e.X.Pos(), diag.Type, "invalid operation: shifted operand %s must be integer", exprStr(e.X))
			return invalid
		}
		s, ok := constant.Uint64Val(y.Val)
		if !ok || s > 1023 {
			c.errorf(e.Y.Pos(), diag.Type, "invalid shift count %s", exprStr(e.Y))
			return invalid
		}
		t := x.Type
		if t.Kind == UntypedFloat || t.Kind == UntypedComplex || t.Kind == UntypedRune {
			t = TUInt
		}
		v := constant.Shift(constant.ToInt(x.Val), e.Op, uint(s))
		if !IsUntyped(t) && !c.representable(e, v, t) {
			return invalid
		}
		return TV{Mode: Constant, Type: t, Val: v}
	}
	if IsUntyped(x.Type) {
		// the type of the context (0063 decision 2), int without one
		if x.Mode == Constant && !isIntegral(x.Val) {
			c.errorf(e.X.Pos(), diag.Type, "invalid operation: shifted operand %s must be integer", exprStr(e.X))
			return invalid
		}
		t := TInt
		if hint != nil && !IsUntyped(hint) && IsInteger(hint) {
			t = hint
		}
		x = c.convert(e.X, x, t)
	}
	if !IsInteger(x.Type) {
		c.errorf(e.X.Pos(), diag.Type, "invalid operation: shifted operand %s (type %s) must be integer", exprStr(e.X), x.Type)
		return invalid
	}
	return TV{Mode: Value, Type: x.Type}
}

func isIntegral(v constant.Value) bool {
	if v == nil {
		return false
	}
	switch v.Kind() {
	case constant.Int:
		return true
	case constant.Float, constant.Complex:
		return constant.ToInt(v).Kind() == constant.Int
	}
	return false
}

func sizeOf(t *Type) int {
	switch t.Kind {
	case Int8, Uint8:
		return 1
	case Int16, Uint16:
		return 2
	case Int32, Uint32:
		return 4
	}
	return 8
}

// representable checks that constant v fits in t and reports otherwise.
func (c *checker) representable(e ast.Expr, v constant.Value, t *Type) bool {
	u := Under(t)
	bad := func(why string) bool {
		c.errorf(e.Pos(), diag.Type, "cannot use %s (untyped constant %s) as %s value: %s", exprStr(e), v, t, why)
		return false
	}
	switch {
	case IsInteger(u):
		if !isIntegral(v) {
			return bad("truncated")
		}
		iv := constant.ToInt(v)
		bits := sizeOf(u) * 8
		var lo, hi constant.Value
		if IsUnsigned(u) {
			lo = constant.MakeInt64(0)
			hi = constant.Shift(constant.MakeInt64(1), token.SHL, uint(bits))
			hi = constant.BinaryOp(hi, token.SUB, constant.MakeInt64(1))
		} else {
			lo = constant.UnaryOp(token.SUB, constant.Shift(constant.MakeInt64(1), token.SHL, uint(bits-1)), 0)
			hi = constant.BinaryOp(constant.Shift(constant.MakeInt64(1), token.SHL, uint(bits-1)), token.SUB, constant.MakeInt64(1))
		}
		if constant.Compare(iv, token.LSS, lo) || constant.Compare(iv, token.GTR, hi) {
			return bad("overflows")
		}
	case IsFloat(u):
		if v.Kind() != constant.Int && v.Kind() != constant.Float && v.Kind() != constant.Complex {
			return bad("not numeric")
		}
		fv := constant.ToFloat(v)
		if fv.Kind() == constant.Unknown {
			return bad("truncated") // a nonzero imaginary part
		}
		f, _ := constant.Float64Val(fv)
		if u.Kind == Float32 {
			f32, _ := constant.Float32Val(fv) // rounded once, from the exact value
			f = float64(f32)
		}
		if math.IsInf(f, 0) {
			return bad("overflows")
		}
	case IsComplex(u):
		cv := constant.ToComplex(v)
		if cv.Kind() != constant.Complex {
			return bad("not numeric")
		}
		re, _ := constant.Float64Val(constant.Real(cv))
		im, _ := constant.Float64Val(constant.Imag(cv))
		if u.Kind == Complex64 {
			re32, _ := constant.Float32Val(constant.ToFloat(constant.Real(cv)))
			im32, _ := constant.Float32Val(constant.ToFloat(constant.Imag(cv)))
			re, im = float64(re32), float64(im32)
		}
		if math.IsInf(re, 0) || math.IsInf(im, 0) {
			return bad("overflows")
		}
	case IsString(u):
		if v.Kind() != constant.String {
			return bad("not a string")
		}
	case IsBoolean(u):
		if v.Kind() != constant.Bool {
			return bad("not a boolean")
		}
	default:
		return bad("type has no constants")
	}
	return true
}

// roundConst rounds the value of a constant of type t to t's precision
// when t is a float or complex type, as go/types does: a typed float32
// constant holds a float32 value, rounded once from the exact value
// (docs/design/0056-float32.md decision 3). v is representable in t.
func roundConst(v constant.Value, t *Type) constant.Value {
	part := func(x constant.Value, k Kind) constant.Value {
		if k == Float32 {
			f, _ := constant.Float32Val(constant.ToFloat(x))
			return constant.MakeFloat64(float64(f))
		}
		f, _ := constant.Float64Val(constant.ToFloat(x))
		return constant.MakeFloat64(f)
	}
	switch u := Under(t); u.Kind {
	case Float32, Float64:
		return part(v, u.Kind)
	case Complex64, Complex128:
		k := Float64
		if u.Kind == Complex64 {
			k = Float32
		}
		cv := constant.ToComplex(v)
		re, im := part(constant.Real(cv), k), part(constant.Imag(cv), k)
		return constant.BinaryOp(re, token.ADD, constant.MakeImag(im))
	}
	return v
}

// convert converts an untyped operand to type t (recording the new type), or
// checks that a typed operand already has type t.
func (c *checker) convert(e ast.Expr, tv TV, t *Type) TV {
	if tv.Type.Kind == Invalid || t.Kind == Invalid {
		return TV{Mode: tv.Mode, Type: t, Val: tv.Val}
	}
	if !IsUntyped(tv.Type) {
		return tv
	}
	u := Under(t)
	if u.Kind == Iface && tv.Type.Kind != UntypedNil {
		// an untyped constant becomes a boxed value of its default type
		d := c.defaultType(e, tv)
		if d.Type.Kind == Invalid {
			return invalid
		}
		if ok, why := Implements(d.Type, t); !ok {
			c.errorf(e.Pos(), diag.Type, "cannot use %s (%s) as %s value: %s does not implement %s (%s)", exprStr(e), tv.Type, t, d.Type, t, why)
			return invalid
		}
		return d
	}
	ok := false
	switch tv.Type.Kind {
	case UntypedNil:
		ok = u.Kind == Box || u.Kind == Slice || IsView(u) || u.Kind == OwnFn || u.Kind == StaticFn || u.Kind == Iface || u.Kind == Map || u.Kind == Chan || u.Kind == Rc || u.Kind == Arc || IsNilable(t)
	case UntypedBool:
		ok = IsBoolean(u)
	case UntypedString:
		ok = IsString(u)
	case UntypedInt, UntypedRune, UntypedFloat, UntypedComplex:
		ok = IsNumeric(u)
	}
	if !ok {
		c.errorf(e.Pos(), diag.Type, "cannot use %s (%s) as %s value", exprStr(e), tv.Type, t)
		return invalid
	}
	if tv.Mode == Constant && !IsUntyped(t) {
		if !c.representable(e, tv.Val, t) {
			return invalid
		}
		if IsInteger(u) {
			tv.Val = constant.ToInt(tv.Val)
		} else if IsFloat(u) {
			tv.Val = constant.ToFloat(tv.Val)
		} else if IsComplex(u) {
			tv.Val = constant.ToComplex(tv.Val)
		}
		tv.Val = roundConst(tv.Val, t)
	}
	tv.Type = t
	c.setType(e, tv)
	return tv
}

func (c *checker) setType(e ast.Expr, tv TV) {
	for {
		old, ok := c.info.Types[e]
		if ok {
			old.Type = tv.Type
			if tv.Mode == Constant {
				old.Val = tv.Val
			}
			c.info.Types[e] = old
		} else {
			c.info.Types[e] = tv
		}
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.BinaryExpr:
			// non-constant untyped expression: push type to operands
			if old.Mode != Constant && !isComparison(x.Op) && x.Op != token.LAND && x.Op != token.LOR {
				c.setType(x.X, tv)
				if x.Op != token.SHL && x.Op != token.SHR {
					c.setType(x.Y, tv)
				}
			}
		case *ast.UnaryExpr:
			if old.Mode != Constant {
				c.setType(x.X, tv)
			}
		}
		return
	}
}

// defaultType converts an untyped operand to its default type.
func (c *checker) defaultType(e ast.Expr, tv TV) TV {
	if tv.Type == TUNil {
		c.errorf(e.Pos(), diag.Type, "use of untyped nil")
		return invalid
	}
	if IsUntyped(tv.Type) {
		return c.convert(e, tv, Default(tv.Type))
	}
	return tv
}

// ifaceRefNil checks *r == nil and *r != nil for an interface reference
// r: whether the interface r designates is nil (errors.Unwrap's "nothing
// wrapped", docs/design/0028-error-wrapping.md). Nothing is moved or
// copied out of *r, so only this comparison may dereference it.
func (c *checker) ifaceRefNil(e *ast.BinaryExpr) (TV, bool) {
	if e.Op != token.EQL && e.Op != token.NEQ {
		return TV{}, false
	}
	star, nilE := e.X, e.Y
	if isNilIdent(c, star) {
		star, nilE = nilE, star
	}
	s, ok := Unparen(star).(*ast.StarExpr)
	if !ok || !isNilIdent(c, nilE) {
		return TV{}, false
	}
	x := c.expr(s.X, nil)
	if !IsIfaceRef(x.Type) || x.Mode == TypeExpr {
		if x.Type.Kind == Invalid {
			return invalid, true
		}
		return TV{}, false // re-checked as an ordinary comparison
	}
	c.expr(nilE, nil) // records the use of nil
	c.info.Types[s] = TV{Mode: Value, Type: x.Type.Elem}
	c.info.Types[nilE] = TV{Mode: Value, Type: x.Type.Elem}
	return TV{Mode: Value, Type: TBool}, true
}

// isNilIdent reports whether e is the predeclared nil.
func isNilIdent(c *checker, e ast.Expr) bool {
	id, ok := Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil" && c.scope.Lookup(id.Name) == universe.Lookup("nil")
}

// assign checks that tv (from expression e) can be stored in a location of
// type t. ctx names the context for the error message.
func (c *checker) assign(e ast.Expr, tv TV, t *Type, ctx string) bool {
	if tv.Type.Kind == Invalid || t.Kind == Invalid {
		return false
	}
	if !c.isValue(e, tv) {
		return false
	}
	if t.AnySlot && !tv.Type.AnySlot {
		// only a case *any binding is known to borrow an any variable
		// itself (0076 decision 1 (A))
		c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as a borrow of an any variable in %s: only a case *any binding of a type switch over a mut[any] borrows the variable itself", exprStr(e), tv.Type, ctx)
		return false
	}
	if IsUntyped(tv.Type) {
		return c.convert(e, tv, t).Type.Kind != Invalid
	}
	if Identical(tv.Type, t) {
		return true
	}
	if Coercible(tv.Type, t) {
		return true
	}
	if NilableConv(tv.Type, t) {
		return true // 0058 decision 1
	}
	if tv.Type.Kind == Chan && t.Kind == Chan && tv.Type.Dir == ChanBoth && Identical(tv.Type.Elem, t.Elem) {
		return true // chan T -> chan<- T / <-chan T (moves the handle)
	}
	if ok, handled := c.ownSyncConv(e, tv.Type, t, ctx, false); handled {
		return ok // *func(sync, ...) made or forgotten (0078 decision 3)
	}
	if ok, handled := c.staticConv(e, tv.Type, t, ctx, false); handled {
		return ok // a static function value made or lent (0081)
	}
	if t.Kind == OwnFn && tv.Type.Kind == Fn && SameSignature(tv.Type, t) && c.IsFuncName(e) {
		return true // named functions have no environment to own
	}
	if ownFnAssignable(tv.Type, t) {
		return true // a defined owning closure type (0063 decision 7)
	}
	if t.Kind == Named && Under(t).Kind == OwnFn && tv.Type.Kind == Fn && SameSignature(tv.Type, Under(t)) && c.IsFuncName(e) {
		return true // a named function as a defined owning closure type
	}
	if t.Kind == Fn && t.SyncMark && (tv.Type.Kind == Fn || tv.Type.Kind == OwnFn) && SameSignature(tv.Type, t) {
		return c.syncConv(e, tv, t, ctx)
	}
	if handled, ok := c.ifaceAssignable(e, tv.Type, t, ctx); handled {
		return ok
	}
	if tv.Type.Kind == View && t.Kind == MutView {
		c.errorf(e.Pos(), diag.Mutability, "cannot use shared view %s as mutview[%s]; create a mutable view with mut(s[a:b])", exprStr(e), t.Elem)
		return false
	}
	if sel, ok := unparen(e).(*ast.SelectorExpr); ok && t.Kind == OwnFn && c.info.MethodVals[sel] != nil {
		c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as type %s in %s; write &%s for an owning method value", exprStr(e), tv.Type, t, ctx, exprStr(e))
		return false
	}
	if _, ok := unparen(e).(*ast.FuncLit); ok && t.Kind == OwnFn {
		c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as type %s in %s; write &func(...) {...} for an owning closure", exprStr(e), tv.Type, t, ctx)
		return false
	}
	if t.Kind == MutView && !tv.Type.Raw {
		// a slice, or a shared borrow of one, where elements may change
		src := tv.Type
		if src.Kind == Ref {
			src = src.Elem
		}
		if u := Under(src); (tv.Type.Kind == Ref || tv.Type.Kind == Slice) && u.Kind == Slice && Identical(u.Elem, t.Elem) {
			c.errorf(e.Pos(), diag.Mutability, "cannot use %s (type %s) as type %s in %s: the elements may be changed, pass mut(%s)", exprStr(e), tv.Type, t, ctx, baseStr(e))
			return false
		}
	}
	if (t.Kind == View || t.Kind == MutView) && (tv.Type.Kind == Ref || tv.Type.Kind == MutRef) && !tv.Type.Raw {
		if a := Under(tv.Type.Elem); a.Kind == Array && Identical(a.Elem, t.Elem) {
			hint := "&" + baseStr(e) + "[:]"
			if t.Kind == MutView {
				hint = "mut(" + baseStr(e) + "[:])"
			}
			c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as type %s in %s: pass %s for an array", exprStr(e), tv.Type, t, ctx, hint)
			return false
		}
	}
	c.errorf(e.Pos(), diag.Type, "cannot use %s (type %s) as type %s in %s", exprStr(e), tv.Type, t, ctx)
	return false
}

// staticConv handles a static function type func(static, P) R on
// either side of an assignment of e (docs/design/0081-image.md, "Amends
// 0013 and 0048"): a static value converts to the borrowing func(P) R
// (thread-safe or not) and to the owning *func(P) R (thread-safe or
// not), a code pointer having no environment to borrow or own; a static
// value is made only from a named function or from a function literal
// that captures nothing (checked here, where the value is made), or is
// another static value (a conversion may change between defined types).
// handled is false when the rule does not apply.
func (c *checker) staticConv(e ast.Expr, from, to *Type, ctx string, conv bool) (ok, handled bool) {
	fu, tu := Under(from), Under(to)
	if fu == nil || tu == nil {
		return false, false
	}
	if fu.Kind == StaticFn {
		switch {
		case tu.Kind == StaticFn && SameSignature(fu, tu):
			// a defined static type and its underlying type (Go's
			// assignability), or any two in a conversion
			return conv || from.Kind != Named || to.Kind != Named, true
		case (tu.Kind == Fn || tu.Kind == OwnFn) && SameSignature(fu, tu):
			return true, true // lent or owned: no environment
		}
		return false, false
	}
	if tu.Kind != StaticFn || fu.Kind != Fn && fu.Kind != OwnFn {
		return false, false
	}
	if !SameSignature(fu, tu) {
		if _, isLit := unparen(e).(*ast.FuncLit); isLit || c.IsFuncName(e) || len(fu.Params) != len(tu.Params) {
			return false, false // the parameter modes differ: the usual error
		}
		// a closure value whose modes differ too: its environment is
		// the reason it can never be static (below)
	}
	param, callee := c.staticParam, strings.TrimPrefix(ctx, "argument to ")
	if fu.Kind == Fn && c.IsFuncName(e) {
		return true, true // a named function: no environment
	}
	if x, isLit := unparen(e).(*ast.FuncLit); isLit && fu.Kind == Fn {
		lit := c.info.Lits[x]
		switch {
		case lit == nil:
			return false, true // reported with the literal
		case lit.Self != nil:
			c.errorf(e.Pos(), diag.Unsupported, "cannot use a recursive function literal as type %s in %s: a static function value must be a named function or a function literal that captures nothing", to, ctx)
			return false, true
		case len(lit.Captures) > 0:
			if param != "" {
				c.errorf(e.Pos(), diag.Send, "cannot pass a closure that captures %s as static parameter %s: only named functions and function literals that capture nothing may be stored by %s", lit.Captures[0].Name, param, callee)
			} else {
				c.errorf(e.Pos(), diag.Send, "cannot use a closure that captures %s as type %s in %s: only named functions and function literals that capture nothing are static function values", lit.Captures[0].Name, to, ctx)
			}
			return false, true
		}
		return true, true
	}
	if param != "" {
		c.errorf(e.Pos(), diag.Send, "cannot pass %s (type %s) as static parameter %s: only named functions and function literals that capture nothing may be stored by %s (its environment is not known here)", exprStr(e), from, param, callee)
	} else {
		c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as type %s in %s: only named functions and function literals that capture nothing are static function values (its environment is not known here)", exprStr(e), from, to, ctx)
	}
	return false, true
}

// syncConv checks the conversion of a function value e of type func(P) R
// (or *func(P) R) to the thread-safe func(sync, P) R (0048 decision 3d).
// Only values whose environment can be inspected convert: a function
// literal or a local variable (the borrow checker checks the closure it
// is bound to, which must be known), a named function (no environment),
// or a method value borrowing a thread-safe receiver shared.
func (c *checker) syncConv(e ast.Expr, tv TV, t *Type, ctx string) bool {
	if u := Under(tv.Type); u != nil && u.Kind == OwnFn && u.SyncMark {
		return true // a thread-safe owning closure lent (0078 decision 3)
	}
	if tv.Type.Kind == OwnFn {
		c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as type %s in %s: an owning closure may update its environment on every call, so it cannot be called from several goroutines (pass a function literal, a named function or a thread-safe func)", exprStr(e), tv.Type, t, ctx)
		return false
	}
	switch x := unparen(e).(type) {
	case *ast.FuncLit:
		c.info.SyncConvs[x] = true
		return true
	case *ast.Ident:
		if c.IsFuncName(x) {
			return true
		}
		if v, ok := c.info.Uses[x].(*Var); ok && tv.Mode == Variable && !v.Global {
			c.info.SyncConvs[x] = true
			return true
		}
	case *ast.SelectorExpr:
		if c.IsFuncName(x) {
			return true
		}
		if mv := c.info.MethodVals[x]; mv != nil && !mv.Owned {
			rt := c.info.TypeOf(x.X)
			switch {
			case mv.Mut || mv.Func != nil && mv.Func.RecvKind != RecvRef:
				c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as type %s in %s: the method value uses its receiver exclusively, so it cannot be called from several goroutines at once", exprStr(e), tv.Type, t, ctx)
				return false
			case rt != nil && !ThreadSafe(rt):
				c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as type %s in %s: its receiver %s (type %s) is not safe to share between goroutines: %s", exprStr(e), tv.Type, t, ctx, exprStr(x.X), rt, NotSyncWhy(rt))
				return false
			}
			return true
		}
	}
	c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as type %s in %s: its captures are not known here, so it may not be safe to call from several goroutines (pass a function literal, a named function or a thread-safe func)", exprStr(e), tv.Type, t, ctx)
	return false
}

// isValue reports whether tv denotes a value; reports an error otherwise.
func (c *checker) isValue(e ast.Expr, tv TV) bool {
	switch tv.Mode {
	case Value, Variable, Constant:
		if tv.Type.Kind == Tuple {
			if len(tv.Type.Elems) == 0 {
				c.errorf(e.Pos(), diag.Type, "%s (no value) used as value", exprStr(e))
			} else {
				c.errorf(e.Pos(), diag.Type, "multiple-value %s in single-value context", exprStr(e))
			}
			return false
		}
		return true
	case NoValue:
		c.errorf(e.Pos(), diag.Type, "%s (no value) used as value", exprStr(e))
	case TypeExpr:
		c.errorf(e.Pos(), diag.Type, "%s (type) is not an expression", exprStr(e))
	case BuiltinMode, FuncMode:
		c.errorf(e.Pos(), diag.Unsupported, "function values are not supported; call %s directly", exprStr(e))
	case PackageMode:
		c.errorf(e.Pos(), diag.Type, "use of package %s without selector", exprStr(e))
	}
	return false
}

// ownSyncConv handles an owning closure type t whose thread safety
// differs from that of the value e (type from), either type possibly
// defined (docs/design/0078-os-net-http-slog-coverage.md decision 3 (C),
// the owning form of 0048 decision 3): a *func(sync, ...) value forgets
// its thread safety as a *func(...); a *func(sync, ...) is made only
// from an owning function literal &func(...) {...}, whose captures the
// borrow checker checks as 0048 decision 3d's (MakeClosure.Sync), or a
// named function (no environment). Any other value is rejected: its
// captures are not known. conv: a conversion, which may change between
// defined types. handled is false when the rule does not apply.
func (c *checker) ownSyncConv(e ast.Expr, from, to *Type, ctx string, conv bool) (ok, handled bool) {
	fu, tu := Under(from), Under(to)
	if fu == nil || tu == nil || tu.Kind != OwnFn || fu.Kind != OwnFn && fu.Kind != Fn {
		return false, false
	}
	if !SameSignature(fu, tu) || fu.Kind == OwnFn && fu.SyncMark == tu.SyncMark {
		return false, false
	}
	if !conv && from.Kind == Named && to.Kind == Named {
		return false, false
	}
	if !tu.SyncMark {
		if fu.Kind == Fn {
			return false, false // a named function as *func: the other rules
		}
		return true, true // forgets the thread safety (0048 decision 3c)
	}
	if fu.Kind == Fn && c.IsFuncName(e) {
		return true, true // no environment
	}
	if u, isU := unparen(e).(*ast.UnaryExpr); isU && u.Op == token.AND && fu.Kind == OwnFn {
		if lit, isLit := unparen(u.X).(*ast.FuncLit); isLit {
			c.info.SyncConvs[lit] = true
			return true, true
		}
	}
	if fu.Kind == Fn && !fu.SyncMark {
		return false, false // a borrowing func: the other rules report it
	}
	c.errorf(e.Pos(), diag.Send, "cannot use %s (type %s) as type %s in %s: its captures are not known here, so it may not be safe to call from several goroutines at once (pass an owning function literal &func(...) {...}, a named function or a thread-safe *func)", exprStr(e), from, to, ctx)
	return false, true
}

// ownFnAssignable is Go's assignability between an unnamed owning
// closure type *func(...) and a defined type with that underlying type
// (type F *func(...), 0063 decision 7): identical underlying types, one
// of the two not named.
func ownFnAssignable(from, to *Type) bool {
	if from.Kind == Named && to.Kind == Named {
		return false
	}
	if from.Kind != Named && to.Kind != Named {
		return false
	}
	fu, tu := Under(from), Under(to)
	if fu != nil && tu != nil && fu.Kind == Array && tu.Kind == Array {
		// an unnamed array value to a defined array type ([32]byte as
		// tlog.Hash, 0072 decision 7g): Go's rule, the value is copied
		return Identical(fu, tu)
	}
	if fu != nil && tu != nil && fu.Kind == Slice && tu.Kind == Slice {
		// an owned unnamed slice to a defined slice type ([]color.Color
		// as color.Palette, M82 T1, the rule of 0072 7g): Go's rule, the
		// slice moves
		return Identical(fu, tu)
	}
	return fu != nil && tu != nil && fu.Kind == OwnFn && tu.Kind == OwnFn && Identical(fu, tu)
}

// Coercible reports whether a value of type from is implicitly converted to
// type to by a reborrow: mut[T] -> ref[T], mutview[T] -> view[T], and
// ref/mut of []T -> view[T], mut[[]T] -> mutview[T].
func Coercible(from, to *Type) bool {
	switch {
	case from.Kind == OwnFn && to.Kind == Fn:
		// a thread-safe owning closure lends a thread-safe func
		// (0078 decision 3)
		return (!to.SyncMark || from.SyncMark) && SameSignature(from, to)
	case from.Kind == Named && Under(from) != nil && Under(from).Kind == OwnFn && to.Kind == Fn:
		// a value of a defined owning closure type lent to a func
		// parameter (0072 decision 7o)
		return (!to.SyncMark || Under(from).SyncMark) && SameSignature(Under(from), to)
	case from.Kind == Fn && to.Kind == Fn && from.SyncMark && !to.SyncMark:
		return SameSignature(from, to) // forgets the thread-safety (0048 decision 3c)
	case from.Kind == MutRef && to.Kind == Ref:
		return !to.SyncMark && Identical(from.Elem, to.Elem) // never to ref[I, sync] (0048 decision 5)
	case from.Kind == MutView && to.Kind == View:
		return Identical(from.Elem, to.Elem)
	case IsMaybe(from) && IsView(to):
		// reading a maybe field reborrows its elements (0052 decision 4b)
		return (to.Kind == View || from.Kind == MutMaybe) && Identical(from.Elem, to.Elem)
	case IsMaybe(to) && (from.Kind == Slice || IsView(from)):
		// an owned []T (moved in) or a borrowed view (0052 decision 4b)
		return (from.Kind != View || to.Kind == Maybe) && Identical(from.Elem, to.Elem)
	case (from.Kind == Ref || from.Kind == MutRef) && IsView(to):
		if to.Kind == MutView && from.Kind != MutRef {
			return false
		}
		u := Under(from.Elem)
		return u.Kind == Slice && Identical(u.Elem, to.Elem)
	}
	return false
}

// NilableConv reports whether a value of type from converts implicitly to
// type to by 0058 decision 1's rules: into a nil-able reference from a
// reference, a borrow of a box (its pointee, nil when the box is nil) or
// another nil-able reference (mut only from mut); out of a nil-able
// reference into ref[T]/mut[T] (lowered as a reborrow of *r, which the
// nil-test analysis checks).
func NilableConv(from, to *Type) bool {
	if from == nil || to == nil || from.Kind != Ref && from.Kind != MutRef || to.Kind != Ref && to.Kind != MutRef || to.SyncMark || from.SyncMark {
		return false
	}
	if to.Kind == MutRef && from.Kind != MutRef {
		return false
	}
	switch {
	case to.Nilable && from.Nilable, to.Nilable && !from.Nilable && Identical(from.Elem, to.Elem), !to.Nilable && from.Nilable:
		return Identical(from.Elem, to.Elem)
	case to.Nilable:
		// ref[*T] / mut[*T]: the pointee of the borrowed box
		return from.Elem.Kind == Box && Identical(from.Elem.Elem, to.Elem)
	}
	return false
}

// IsFuncName reports whether e names a top-level function (or an
// instance of a generic one) used as a value.
func (c *checker) IsFuncName(e ast.Expr) bool {
	return c.info.FuncValue(e) != nil
}

// FuncValue returns the function a named function used as a value
// denotes: F, pkg.F, and the instances F[A...] and pkg.F[A...] (0029),
// all recorded under the identifier F; nil for any other expression.
func (in *Info) FuncValue(e ast.Expr) *Func {
	e = unparen(e)
	switch x := e.(type) {
	case *ast.IndexExpr:
		e = unparen(x.X)
	case *ast.IndexListExpr:
		e = unparen(x.X)
	}
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if x, ok := sel.X.(*ast.Ident); ok {
			if _, ok := in.Uses[x].(*PkgName); ok {
				e = sel.Sel // pkg.F
			}
		}
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil
	}
	return in.FuncVals[id]
}

// listLit checks the elements of a slice or array literal, with Go's
// index rules for keyed elements (docs/design/0033-go-language-gaps.md
// decision 2): an index is a non-negative integer constant, an unkeyed
// element follows the previous index, no index appears twice, and an
// array's indexes are in bounds. A [...] array's length (Len -1 until
// now) and a slice's are the highest index + 1. Positions not given are
// zero values, so the element type must have one.
func (c *checker) listLit(e *ast.CompositeLit, u *Type) {
	ellipsis := u.Kind == Array && u.Len < 0
	keyed := false
	seen := map[int64]bool{}
	var idxs []int64
	idx, length := int64(0), int64(0)
	for _, el := range e.Elts {
		val := el
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			keyed = true
			val = kv.Value
			k := c.expr(kv.Key, nil)
			if k.Type.Kind == Invalid {
				c.expr(val, u.Elem)
				continue
			}
			n, ok := int64(-1), false
			if k.Mode == Constant && k.Val != nil {
				if iv := constant.ToInt(k.Val); iv.Kind() == constant.Int {
					n, ok = constant.Int64Val(iv)
				}
			}
			if !ok || n < 0 || !IsUntyped(k.Type) && !IsInteger(Under(k.Type)) {
				c.errorf(kv.Key.Pos(), diag.Type, "index %s must be a non-negative integer constant", exprStr(kv.Key))
				c.expr(val, u.Elem)
				continue
			}
			c.info.Types[kv.Key] = TV{Mode: Constant, Type: TInt, Val: constant.MakeInt64(n)}
			idx = n
		}
		if u.Kind == Array && !ellipsis && idx >= u.Len {
			c.errorf(val.Pos(), diag.Type, "array index %d out of bounds [0:%d]", idx, u.Len)
		} else if seen[idx] {
			c.errorf(el.Pos(), diag.Type, "duplicate index %d in array or slice literal", idx)
		}
		seen[idx] = true
		idxs = append(idxs, idx)
		c.assign(val, c.expr(val, u.Elem), u.Elem, "slice literal")
		idx++
		length = max(length, idx)
	}
	if ellipsis {
		u.Len = length
	}
	if u.Kind == Array {
		length = u.Len
	}
	if keyed {
		c.info.LitIndex[e] = idxs
	}
	if int64(len(seen)) < length && !Zeroable(u.Elem) {
		if keyed {
			c.errorf(e.Pos(), diag.Type, "element type %s has no zero value; give every index", u.Elem)
		} else {
			c.errorf(e.Pos(), diag.Type, "missing array elements: element type %s has no zero value", u.Elem)
		}
	}
}
