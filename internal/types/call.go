package types

import (
	"go/ast"
	"go/constant"
	"go/token"
	"strconv"
	"strings"

	"gbc/internal/diag"
)

func (c *checker) call(e *ast.CallExpr, hint *Type) TV {
	n := len(c.diags.Items)
	tv := c.call1(e, hint)
	if e.Ellipsis.IsValid() && len(c.diags.Items) == n { // not when the call already reported its ... use
		ci := c.info.Calls[e]
		switch {
		case ci == nil:
		case ci.Spread, ci.IsVariadic():
		case ci.Kind == CallBuiltin && ci.Name == "append":
		case ci.Kind == CallFunc || ci.Kind == CallMethod || ci.Kind == CallValue || ci.Kind == CallIface || ci.Kind == CallSelf:
			c.errorf(e.Ellipsis, diag.Type, "have (...) arguments: cannot use ... in call to non-variadic %s", exprStr(e.Fun))
			return invalid
		default:
			c.errorf(e.Ellipsis, diag.Unsupported, "spreading arguments with ... is not supported in a call of %s", exprStr(e.Fun))
			return invalid
		}
	}
	return tv
}

func (c *checker) call1(e *ast.CallExpr, hint *Type) TV {
	fun := unparen(e.Fun)
	if _, _, ok := c.errorsAsCall(e); ok {
		c.errorf(e.Pos(), diag.Type, "errors.As[T] returns (ref[T], bool): use it in a two-value assignment (v, ok := errors.As[T](&err))")
		c.argsOnly(e)
		return invalid
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if id, pk := c.userPkg(sel.X); pk != nil && pk.Pkg != nil && pk.Pkg.Std && (pk.Path == "slices" || pk.Path == "maps") && sel.Sel.Name == "Clone" {
			// slices.Clone(s) is clone(s): an owned copy of a slice or
			// view whose elements are cloneable (0066 decision 8);
			// maps.Clone(m) is clone(m), a deep copy of the map (0071
			// decision 1)
			c.info.Uses[id] = pk
			if pk.Path == "maps" && !c.mapsCloneArg(e) {
				return invalid
			}
			return c.builtin(e, "clone", hint)
		}
		if id, pk := c.userPkg(sel.X); pk != nil && pk.Pkg != nil && pk.Pkg.Std && pk.Path == "slices" && inPlaceSliceFn(sel.Sel.Name) {
			// slices.Delete and slices.Insert outside s = slices.F(s,
			// ...) (sliceInPlace): GBC has no second slice header
			// (0072 decision 12)
			c.info.Uses[id] = pk
			c.errorf(e.Pos(), diag.Type, "slices.%s changes a slice in place in GBC: use it as s = slices.%s(s, ...), with the same slice on both sides", sel.Sel.Name, sel.Sel.Name)
			c.argsOnly(e)
			return invalid
		}
		if id, pk := c.userPkg(sel.X); pk != nil && pk.Pkg != nil && pk.Pkg.Std && isGenericBuiltin(pk.Path+"."+sel.Sel.Name) {
			c.info.Uses[id] = pk
			return c.genericCall(e, pk.Path, sel.Sel)
		}
	}
	if g, targs := c.genericFuncExpr(fun); g != nil {
		return c.genericFuncCall(e, g, targs)
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if id, pk := c.userPkg(sel.X); pk != nil {
			switch o := c.pkgObject(sel, id, pk).(type) {
			case nil:
				c.argsOnly(e)
				return invalid
			case *Func:
				return c.funcCall(e, o)
			case *TypeName:
				c.info.Types[e.Fun] = TV{Mode: TypeExpr, Type: o.Type()}
				c.info.Types[sel.Sel] = TV{Mode: TypeExpr, Type: o.Type()}
				return c.conversion(e, o.Type())
			}
		} else if id, ok := sel.X.(*ast.Ident); ok {
			if pk, ok := c.scope.Lookup(id.Name).(*PkgName); ok {
				c.info.Uses[id] = pk
				if pk.Path == "errors" {
					return c.errorsCall(e, sel.Sel)
				}
				if pk.Path == "sync" {
					c.errorf(sel.Pos(), diag.Unsupported, "%s.%s is not supported (package sync provides the types WaitGroup, CountingWaitGroup and Once; sync.OnceFunc, OnceValue and OnceValues initialize package-level variables only, docs/design/0055-set-once-globals.md)", id.Name, sel.Sel.Name)
					c.argsOnly(e)
					return invalid
				}
				if pk.Path == "sync/atomic" {
					c.errorf(sel.Pos(), diag.Unsupported, "%s.%s is not supported: use the typed atomics (atomic.Int64 and friends), which cannot also be accessed non-atomically", id.Name, sel.Sel.Name)
					c.argsOnly(e)
					return invalid
				}
				if pk.Path == "iter" {
					c.errorf(sel.Pos(), diag.Unsupported, "iter.%s is not supported (package iter provides the types Seq and Seq2; iter.Pull needs coroutines, docs/design/0034-iterators.md)", sel.Sel.Name)
					c.argsOnly(e)
					return invalid
				}
				return c.fmtCall(e, sel.Sel)
			}
		}
		if v := c.wgVar(sel.X); v != nil {
			return c.wgCall(e, sel, v)
		}
		x := c.expr(sel.X, nil)
		if x.Mode == TypeExpr {
			c.unsupported(sel.Pos(), "method expression")
			return invalid
		}
		if x.Type.Kind == Invalid {
			c.argsOnly(e)
			return invalid
		}
		if x.Type.Kind == Guard {
			if tv, ok := c.guardCall(e, sel, x); ok {
				return tv
			}
		}
		if px, ok := c.promote(sel, x); ok {
			x = px // promoted method: sel.X is now the embedded field
		} else if px.Type.Kind == Invalid {
			c.argsOnly(e)
			return invalid
		}
		base, _, shared := derefAll(x.Type)
		if IsIface(base) {
			if i := base.MethodIndex(sel.Sel.Name); i >= 0 {
				return c.ifaceCall(e, sel, base, i, shared)
			}
		}
		if base.Kind == Named {
			if m, ok := base.Name.Methods[sel.Sel.Name]; ok {
				return c.methodCall(e, sel, x, m, shared)
			}
		}
		if isSyncKind(Under(base).Kind) {
			return c.syncCall(e, sel, Under(base))
		}
		// Field selection followed by a call: only function-valued fields
		// (owning closures) can be called.
		if tv := c.expr(sel, nil); tv.Type.Kind != Invalid {
			if IsFunc(tv.Type) {
				return c.callValue(e, tv.Type)
			}
			c.errorf(e.Pos(), diag.Type, "invalid operation: cannot call non-function %s (type %s)", exprStr(sel), tv.Type)
		}
		c.argsOnly(e)
		return invalid
	}
	if id, ok := fun.(*ast.Ident); ok {
		switch o := c.scope.Lookup(id.Name).(type) {
		case *Builtin:
			c.info.Uses[id] = o
			c.info.Types[e.Fun] = TV{Mode: BuiltinMode, Type: TInvalid}
			return c.builtin(e, o.Name, hint)
		case *Func:
			c.info.Uses[id] = o
			return c.funcCall(e, o)
		}
	}
	ft := c.expr(e.Fun, nil)
	switch ft.Mode {
	case TypeExpr:
		return c.conversion(e, ft.Type)
	case NoValue:
		c.errorf(e.Fun.Pos(), diag.Type, "%s (no value) used as function", exprStr(e.Fun))
	case Value, Variable, Constant:
		if IsFunc(ft.Type) {
			return c.callValue(e, ft.Type)
		}
		if ft.Type.Kind != Invalid {
			c.errorf(e.Pos(), diag.Type, "invalid operation: cannot call non-function %s (type %s)", exprStr(e.Fun), ft.Type)
		}
	}
	c.argsOnly(e)
	return invalid
}

// funcCall checks a call of a declared function.
func (c *checker) funcCall(e *ast.CallExpr, o *Func) TV {
	c.noteRef(o)
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	c.info.Calls[e] = &CallInfo{Kind: CallFunc, Func: o}
	c.noteHelper(o)
	c.args(e, o.Params, exprStr(e.Fun), o.Variadic)
	return c.result(o)
}

// callValue checks a call of a function value (closure or func variable).
func (c *checker) callValue(e *ast.CallExpr, ft *Type) TV {
	sig := Under(ft)
	c.info.Calls[e] = &CallInfo{Kind: CallValue, Sig: sig}
	if id, ok := unparen(e.Fun).(*ast.Ident); ok && c.fn != nil && c.fn.Self != nil && c.info.Uses[id] == c.fn.Self {
		c.info.Calls[e] = &CallInfo{Kind: CallSelf, Func: c.fn, Sig: sig}
		if Borrows(sig.Elem) {
			c.errorf(e.Pos(), diag.Unsupported, "a recursive closure returning a reference cannot call itself (not supported yet)")
		}
	}
	var params []*Var
	for _, p := range sig.Params {
		params = append(params, &Var{Name: "_", Type: p})
	}
	c.args(e, params, exprStr(e.Fun), sig.Variadic)
	if sig.Elem.Kind == Tuple && len(sig.Elem.Elems) == 0 {
		return TV{Mode: NoValue, Type: TVoid}
	}
	return TV{Mode: Value, Type: sig.Elem}
}

func (c *checker) result(f *Func) TV {
	switch len(f.Results) {
	case 0:
		return TV{Mode: NoValue, Type: TVoid}
	case 1:
		return TV{Mode: Value, Type: f.Results[0]}
	}
	return TV{Mode: Value, Type: f.Result()}
}

func (c *checker) argsOnly(e *ast.CallExpr) {
	for _, a := range c.info.CallArgs(e) {
		if g, ta := c.genericFuncExpr(unparen(a)); g != nil && len(ta) < len(g.Generic.Params) {
			continue // no target type: the call's error covers it (0029)
		}
		c.expr(a, nil)
	}
}

func (c *checker) exprs(list []ast.Expr) {
	for _, a := range list {
		c.expr(a, nil)
	}
}

// expandArgs returns the operands of call e. When the only argument is a
// call g(...) with several results, they are the identifiers standing for
// its results (f(g()), docs/design/0024-go-compat-gaps.md); otherwise the
// arguments as written. A call argument is checked here, with hint, and
// the result is kept for the caller's own check of it.
func (c *checker) expandArgs(e *ast.CallExpr, hint *Type) []ast.Expr {
	delete(c.info.MultiArgs, e)
	if len(e.Args) != 1 || e.Ellipsis.IsValid() {
		return e.Args
	}
	a := e.Args[0]
	g, ok := unparen(a).(*ast.CallExpr)
	if !ok {
		return e.Args
	}
	tv := c.expr(a, hint)
	if tv.Mode != Value || tv.Type.Kind != Tuple || len(tv.Type.Elems) < 2 {
		if c.pre == nil {
			c.pre = map[ast.Expr]TV{}
		}
		c.pre[a] = tv
		return e.Args
	}
	if c.synth == nil {
		c.synth = map[*ast.Ident]*Var{}
	}
	m := &MultiArg{Call: a, Type: tv.Type}
	name := exprStr(g)
	for _, t := range tv.Type.Elems {
		id := &ast.Ident{NamePos: g.Pos(), Name: name}
		v := &Var{Name: name, Type: t, Pos: g.Pos(), ID: c.id(), Owner: c.fn}
		c.synth[id] = v
		c.info.Uses[id] = v
		c.info.Types[id] = TV{Mode: Variable, Type: t}
		m.Args = append(m.Args, id)
		m.Vars = append(m.Vars, v)
	}
	c.info.MultiArgs[e] = m
	return c.info.CallArgs(e)
}

// endArgs forgets an argument expandArgs checked that no one used.
func (c *checker) endArgs(e *ast.CallExpr) {
	if len(e.Args) == 1 {
		delete(c.pre, e.Args[0])
	}
}

func (c *checker) args(e *ast.CallExpr, params []*Var, name string, variadic bool) {
	var hint *Type
	if len(params) > 0 {
		hint = params[0].Type
		if variadic && len(params) == 1 {
			hint = hint.Elem
		}
	}
	list := c.expandArgs(e, hint)
	defer c.endArgs(e)
	if variadic && len(params) > 0 {
		c.variadicArgs(e, list, params, name)
		return
	}
	if len(list) != len(params) {
		which := "not enough"
		if len(list) > len(params) {
			which = "too many"
		}
		c.errorf(e.Rparen, diag.Type, "%s arguments in call to %s (have %d, want %d)", which, name, len(list), len(params))
		c.exprs(list)
		return
	}
	for i, a := range list {
		pt := params[i].Type
		if IsIfaceRef(pt) && pt.Kind == Ref {
			// a value passed for a ref[I] parameter is borrowed for the
			// call and keeps Go's value record (0043 decision 2)
			a = c.borrowAnyArg(e, a, true)
		}
		tv := c.expr(a, pt)
		if IsStaticFn(pt) {
			c.staticParam = params[i].Name // named in staticConv's errors (0081)
		}
		c.assign(a, tv, pt, "argument to "+name)
		c.staticParam = ""
	}
}

func (c *checker) methodCall(e *ast.CallExpr, sel *ast.SelectorExpr, x TV, m *Func, shared bool) TV {
	c.info.Uses[sel.Sel] = m
	c.noteRef(m)
	if c.foreign(m.Pkg, m.Name) {
		c.errorf(sel.Sel.Pos(), diag.Type, "%s undefined (cannot refer to unexported method %s of %s)", exprStr(sel), m.Name, m.RecvBase.QualName())
	}
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	if m.Name == "Drop" {
		c.errorf(sel.Sel.Pos(), diag.Type, "Drop cannot be called explicitly: it runs automatically when the value is destroyed")
	}
	switch m.RecvKind {
	case RecvMut:
		if shared {
			c.errorf(sel.Pos(), diag.Mutability, "cannot call method %s with mut receiver through a shared reference %s", m.FullName(), exprStr(sel.X))
		}
	case RecvValue:
		if AutoDeref(x.Type) {
			if !IsCopy(m.Recv.Type) && x.Type.Kind != Box {
				c.errorf(sel.Pos(), diag.Move, "cannot move out of %s to call %s (receiver of non-copyable type %s is taken by value)", exprStr(sel.X), m.FullName(), m.Recv.Type)
			}
		}
	}
	c.info.Calls[e] = &CallInfo{Kind: CallMethod, Func: m, Recv: sel.X}
	c.noteHelper(m)
	c.args(e, m.Params, m.FullName(), m.Variadic)
	return c.result(m)
}

func (c *checker) conversion(e *ast.CallExpr, t *Type) TV {
	if len(e.Args) != 1 {
		c.errorf(e.Pos(), diag.Type, "conversion to %s needs exactly one argument", t)
		c.argsOnly(e)
		return invalid
	}
	a := e.Args[0]
	x := c.expr(a, t)
	if x.Type.Kind == Invalid || t.Kind == Invalid || !c.isValue(a, x) {
		return invalid
	}
	c.info.Calls[e] = &CallInfo{Kind: CallConversion, Conv: t}
	if IsIface(t) || IsIfaceRef(t) {
		if !c.assign(a, x, t, "conversion") {
			return invalid
		}
		return TV{Mode: Value, Type: t}
	}
	if (t.Kind == Ref || t.Kind == MutRef) && !t.Raw {
		return c.borrowConversion(e, a, x, t)
	}
	c.resolveEarly(t) // a conversion in a constant (0063 decision 1)
	if ok, handled := c.ownSyncConv(a, x.Type, t, "conversion", true); handled {
		if !ok {
			return invalid
		}
		return TV{Mode: Value, Type: t} // F(&func(...) {...}) to a thread-safe owning closure type (0078 decision 3)
	}
	if ok, handled := c.staticConv(a, x.Type, t, "conversion", true); handled {
		if !ok {
			return invalid
		}
		return TV{Mode: Value, Type: t} // F(f) to or from a static function type (0081)
	}
	if u, xu := Under(t), Under(x.Type); u != nil && xu != nil && u.Kind == OwnFn &&
		(xu.Kind == OwnFn && Identical(xu, u) || x.Type.Kind == Fn && SameSignature(x.Type, u) && c.IsFuncName(a)) {
		return TV{Mode: Value, Type: t} // F(f): a defined owning closure type (0063 decision 7)
	}
	tu := Under(t)
	if tu == nil {
		// a defined type whose underlying type is not resolved yet
		// (a constant converting to a type not defined by a
		// predeclared type)
		c.errorf(e.Pos(), diag.Unsupported, "a constant cannot convert to %s here: its underlying type is not known yet (declare it from a predeclared type)", t)
		return invalid
	}
	if x.Mode == Constant && IsBasic(tu) && (IsNumeric(x.Type) && IsNumeric(tu) || IsString(x.Type) && IsString(tu) || IsBoolean(x.Type) && IsBoolean(tu)) {
		v := x.Val
		if IsInteger(tu) {
			if !isIntegral(v) {
				c.errorf(a.Pos(), diag.Type, "cannot convert %s (constant %s) to %s: truncated", exprStr(a), v, t)
				return invalid
			}
			v = constant.ToInt(v)
		} else if IsFloat(tu) {
			if v.Kind() == constant.Complex && constant.ToFloat(v).Kind() == constant.Unknown {
				c.errorf(a.Pos(), diag.Type, "cannot convert %s (constant %s) to %s: truncated", exprStr(a), v, t)
				return invalid
			}
			v = constant.ToFloat(v)
		} else if IsComplex(tu) {
			v = constant.ToComplex(v)
		}
		if !c.representable(a, v, t) {
			return invalid
		}
		v = roundConst(v, t)
		c.info.Types[a] = TV{Mode: Constant, Type: t, Val: v}
		return TV{Mode: Constant, Type: t, Val: v}
	}
	if IsUntyped(x.Type) {
		if IsString(tu) && IsInteger(x.Type) {
			x = c.convert(a, x, TInt32)
		} else if IsNumeric(tu) && IsNumeric(x.Type) || IsString(tu) && IsString(x.Type) || x.Type == TUNil {
			// T(nil) is nil of T where nil may be assigned to T (Go's
			// conversion of nil to a slice, map, box or func type)
			x = c.convert(a, x, t)
		} else {
			x = c.defaultType(a, x)
		}
		if x.Type.Kind == Invalid {
			return invalid
		}
	}
	xu := Under(x.Type)
	if (xu.Kind == Ref || xu.Kind == MutRef) && (IsString(tu) || tu.Kind == Slice) {
		// a borrowed string or slice converts through the borrow (0043
		// decision 6): the conversion copies
		if eu := Under(xu.Elem); IsString(eu) || eu.Kind == Slice {
			xu = eu
		}
	}
	switch {
	case IdenticalIgnoreTags(xu, tu):
	case IsNumeric(xu) && IsNumeric(tu) && IsComplex(xu) == IsComplex(tu):
		// complex converts only to complex (0053 decision 6)
	case IsString(tu) && IsInteger(xu):
		// string(rune)
	case IsString(tu) && (xu.Kind == Slice || IsView(xu)) && (Identical(xu.Elem, TUint8) || Identical(xu.Elem, TInt32)):
		// string([]byte), string(view[byte]), string([]rune),
		// string(view[rune]): copies
	case tu.Kind == Slice && (Identical(tu.Elem, TUint8) || Identical(tu.Elem, TInt32)) && IsString(xu):
		// []byte(string), []rune(string): copies
	case xu.Kind == Box && tu.Kind == Box && xu.Elem != nil && tu.Elem != nil && IdenticalIgnoreTags(Under(xu.Elem), Under(tu.Elem)):
		// (*Lexer)(p) with identical underlying types: Go's conversion
		// moves the box and retypes it (0072 decision 7h)
	default:
		c.errorf(e.Pos(), diag.Type, "cannot convert %s (type %s) to type %s", exprStr(a), x.Type, t)
		return invalid
	}
	return TV{Mode: Value, Type: t}
}

// borrowConversion checks ref[T](r) and mut[T](r)
// (docs/design/0044-consuming-receivers.md decision 6): r is a reference
// to a type with T's underlying type (mut[T] needs a mut r); the result
// borrows what r borrows (a mut variable is reborrowed, as an argument).
func (c *checker) borrowConversion(e *ast.CallExpr, a ast.Expr, x TV, t *Type) TV {
	fail := func(why string) TV {
		c.errorf(e.Pos(), diag.Type, "cannot convert %s (type %s) to type %s: %s", exprStr(a), x.Type, t, why)
		return invalid
	}
	if x.Type.Kind != Ref && x.Type.Kind != MutRef || x.Type.Raw {
		return fail("only a reference converts to a reference type")
	}
	if t.Kind == MutRef && x.Type.Kind != MutRef {
		return fail("a shared reference does not convert to a mutable one")
	}
	from, to := x.Type.Elem, t.Elem
	plain := func(t *Type) bool {
		if t.Kind == Named && t.Name.Archetype || IsIface(t) || Borrows(t) || Borrows(Under(t)) {
			return false
		}
		return true
	}
	if !plain(from) || !plain(to) {
		return fail("borrow conversions apply to types that are not interfaces, type parameters or borrowing types")
	}
	if !Identical(Under(from), Under(to)) {
		return fail(from.String() + " and " + to.String() + " have different underlying types")
	}
	return TV{Mode: Value, Type: t}
}

func (c *checker) nargs(e *ast.CallExpr, name string, min, max int) bool {
	n := len(e.Args)
	if n < min || (max >= 0 && n > max) {
		c.errorf(e.Pos(), diag.Type, "wrong number of arguments to %s (have %d)", name, n)
		c.argsOnly(e)
		return false
	}
	return true
}

func (c *checker) builtin(e *ast.CallExpr, name string, hint *Type) TV {
	info := &CallInfo{Kind: CallBuiltin, Name: name}
	c.info.Calls[e] = info
	switch name {
	case "len", "cap":
		if !c.nargs(e, name, 1, 1) {
			return invalid
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid || !c.isValue(e.Args[0], x) {
			return invalid
		}
		t, _, _ := derefAll(x.Type)
		if IsView(t) || IsMaybe(t) {
			if name == "cap" {
				c.errorf(e.Args[0].Pos(), diag.Type, "invalid argument: views have no capacity (cap of %s)", exprStr(e.Args[0]))
				return invalid
			}
			return TV{Mode: Value, Type: TInt}
		}
		u := Under(t)
		if x.Mode == Constant && IsString(u) && name == "len" {
			return TV{Mode: Constant, Type: TInt, Val: constant.MakeInt64(int64(len(constant.StringVal(x.Val))))}
		}
		if u.Kind == Array {
			return TV{Mode: Constant, Type: TInt, Val: constant.MakeInt64(u.Len)}
		}
		if u.Kind == Slice || u.Kind == Chan || (name == "len" && (IsString(u) || u.Kind == Map)) {
			if IsUntyped(x.Type) {
				c.convert(e.Args[0], x, TString)
			}
			return TV{Mode: Value, Type: TInt}
		}
		c.errorf(e.Args[0].Pos(), diag.Type, "invalid argument: %s (type %s) for %s", exprStr(e.Args[0]), x.Type, name)
		return invalid
	case "append":
		if !c.nargs(e, name, 1, -1) {
			return invalid
		}
		s := c.expr(e.Args[0], hint)
		if s.Type.Kind == Invalid || !c.isValue(e.Args[0], s) {
			c.argsOnly(&ast.CallExpr{Args: e.Args[1:]})
			return invalid
		}
		u := Under(s.Type)
		if IsView(s.Type) {
			c.errorf(e.Args[0].Pos(), diag.Type, "cannot append to a view: %s borrows a fixed window of a slice; append to the owning slice, or clone(...) it first", exprStr(e.Args[0]))
			c.argsOnly(&ast.CallExpr{Args: e.Args[1:]})
			return invalid
		}
		if u.Kind != Slice {
			c.errorf(e.Args[0].Pos(), diag.Type, "invalid argument: %s (type %s) is not a slice", exprStr(e.Args[0]), s.Type)
			return invalid
		}
		if e.Ellipsis.IsValid() {
			c.appendSpread(e, u.Elem)
			return TV{Mode: Value, Type: s.Type}
		}
		for _, a := range e.Args[1:] {
			c.assign(a, c.expr(a, u.Elem), u.Elem, "argument to append")
		}
		return TV{Mode: Value, Type: s.Type}
	case "make":
		if !c.nargs(e, name, 1, 3) {
			return invalid
		}
		t := c.typ(e.Args[0])
		c.info.Types[e.Args[0]] = TV{Mode: TypeExpr, Type: t}
		for _, a := range e.Args[1:] {
			c.intIndex(a)
		}
		if t.Kind == Invalid {
			return invalid
		}
		if Under(t).Kind == Chan {
			if len(e.Args) > 2 {
				c.errorf(e.Args[2].Pos(), diag.Type, "invalid operation: make(%s, ...) expects 1 or 2 arguments; found %d", t, len(e.Args))
				return invalid
			}
			if Under(t).Dir != ChanBoth {
				c.errorf(e.Args[0].Pos(), diag.Type, "invalid operation: make(%s): make a bidirectional channel and convert it", t)
				return invalid
			}
			info.ElemTyp = t
			return TV{Mode: Value, Type: t}
		}
		if Under(t).Kind == Map {
			if len(e.Args) > 2 {
				c.errorf(e.Args[2].Pos(), diag.Type, "invalid operation: make(%s, ...) expects 1 or 2 arguments; found %d", t, len(e.Args))
				return invalid
			}
			info.ElemTyp = t
			return TV{Mode: Value, Type: t}
		}
		if len(e.Args) < 2 {
			c.errorf(e.Pos(), diag.Type, "invalid operation: make(%s) expects 2 or 3 arguments; found 1", t)
			return invalid
		}
		if Under(t).Kind != Slice {
			c.errorf(e.Args[0].Pos(), diag.Unsupported, "make(%s) is not supported; only slices and maps can be made", t)
			return invalid
		}
		elem := Under(t).Elem
		if !Zeroable(elem) {
			if tv := c.info.Types[e.Args[1]]; !(tv.Mode == Constant && constant.Sign(tv.Val) == 0) {
				c.errorf(e.Pos(), diag.Type, "make(%s, n) needs zero values but element type %s has none; start empty and append", t, elem)
			}
		}
		info.ElemTyp = t
		return TV{Mode: Value, Type: t}
	case "new":
		if !c.nargs(e, name, 1, 1) {
			return invalid
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid {
			return invalid
		}
		if x.Mode != TypeExpr {
			// new(v): a box initialized with v, moved in (0033 decision
			// 3); an untyped constant takes its default type
			if !c.isValue(e.Args[0], x) {
				return invalid
			}
			t := x.Type
			if IsUntyped(t) {
				t = c.defaultType(e.Args[0], x).Type
			}
			if t.Kind == Invalid {
				return invalid
			}
			if containsRef(t) {
				c.noRefInside(t, e.Args[0].Pos(), "a box")
				return invalid
			}
			c.assign(e.Args[0], x, t, "argument to new")
			info.ElemTyp = t
			return TV{Mode: Value, Type: NewBox(t)}
		}
		t := x.Type
		c.info.Types[e.Args[0]] = TV{Mode: TypeExpr, Type: t}
		if !Zeroable(t) {
			c.errorf(e.Args[0].Pos(), diag.Type, "new(%s): type has no zero value; use &%s{...}", t, t)
			return invalid
		}
		info.ElemTyp = t
		return TV{Mode: Value, Type: NewBox(t)}
	case "panic":
		if !c.nargs(e, name, 1, 1) {
			return invalid
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid || !c.isValue(e.Args[0], x) {
			return TV{Mode: NoValue, Type: TVoid}
		}
		x = c.defaultType(e.Args[0], x)
		if x.Type.Kind != Invalid && !IsBasic(x.Type) && !IsIface(x.Type) && !IsIfaceRef(x.Type) {
			c.errorf(e.Args[0].Pos(), diag.Unsupported, "panic argument must be a string, number, bool or interface value (got %s)", x.Type)
		}
		return TV{Mode: NoValue, Type: TVoid}
	case "recover":
		if !c.nargs(e, name, 0, 0) {
			return invalid
		}
		if c.fn == nil || !c.fn.Deferred {
			c.errorf(e.Pos(), diag.Unsupported, "recover must be called directly in a function literal deferred with defer func() { ... }() (docs/design/0009-panics.md)")
			return TV{Mode: Value, Type: TAny}
		}
		for _, r := range c.fn.Parent.Results {
			if !Zeroable(r) {
				c.errorf(e.Pos(), diag.Type, "cannot recover in %s: its result type %s has no zero value to return after recovery", c.fn.Parent.FullName(), r)
				break
			}
		}
		return TV{Mode: Value, Type: TAny}
	case "print", "println":
		for _, a := range e.Args {
			x := c.expr(a, nil)
			if x.Type.Kind == Invalid || !c.isValue(a, x) {
				continue
			}
			x = c.defaultType(a, x)
			if x.Type.Kind != Invalid && !IsBasic(x.Type) {
				c.errorf(a.Pos(), diag.Type, "illegal argument %s (type %s) for built-in %s", exprStr(a), x.Type, name)
			}
		}
		return TV{Mode: NoValue, Type: TVoid}
	case "mut":
		if !c.nargs(e, name, 1, 1) {
			return invalid
		}
		if se, ok := unparen(e.Args[0]).(*ast.SliceExpr); ok {
			x := c.expr(se, nil)
			if x.Type.Kind == Invalid {
				return invalid
			}
			if !IsView(x.Type) {
				c.errorf(e.Pos(), diag.Type, "cannot borrow %s mutably: it is not an addressable place", exprStr(se))
				return invalid
			}
			if bt, _, _ := derefAll(c.info.Types[se.X].Type); bt != nil && bt.Kind == Maybe {
				c.errorf(e.Pos(), diag.Mutability, "cannot borrow elements of %s as mutable: it is a read-only %s (declare the field mutmaybe)", exprStr(se.X), bt)
				return invalid
			}
			return TV{Mode: Value, Type: NewMutView(x.Type.Elem)}
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid {
			return invalid
		}
		if x.Mode != Variable {
			c.errorf(e.Args[0].Pos(), diag.Type, "cannot borrow %s mutably: it is not an addressable place (assign it to a variable first)", exprStr(e.Args[0]))
			return invalid
		}
		if IsRef(x.Type) {
			c.errorf(e.Pos(), diag.Unsupported, "cannot borrow reference variable %s: references to references are not supported (pass %s directly; mut references are reborrowed automatically)", exprStr(e.Args[0]), exprStr(e.Args[0]))
			return invalid
		}
		if IsMaybe(x.Type) {
			c.errorf(e.Pos(), diag.Type, "cannot borrow %s field %s itself; borrow its elements: mut(%s[:])", x.Type, exprStr(e.Args[0]), exprStr(e.Args[0]))
			return invalid
		}
		return TV{Mode: Value, Type: NewMutRef(x.Type)}
	case "ref":
		c.errorf(e.Pos(), diag.Type, "ref[T] is a type; borrow a value with &x")
		c.argsOnly(e)
		return invalid
	case "maybe", "mutmaybe":
		c.errorf(e.Pos(), diag.Type, "%s[T, a] is a field type; assign an owned []T or a view to the field", name)
		c.argsOnly(e)
		return invalid
	case "view", "mutview":
		c.errorf(e.Pos(), diag.Type, "%s[T] is a type; create a view by slicing: s[a:b] or mut(s[a:b])", name)
		c.argsOnly(e)
		return invalid
	case "copy":
		if !c.nargs(e, name, 2, 2) {
			return invalid
		}
		dst, src := c.expr(e.Args[0], nil), c.expr(e.Args[1], nil)
		if dst.Type.Kind == Invalid || src.Type.Kind == Invalid || !c.isValue(e.Args[0], dst) || !c.isValue(e.Args[1], src) {
			return invalid
		}
		de, se := viewBase(dst.Type), viewBase(src.Type)
		if de == nil || IsString(dst.Type) {
			c.errorf(e.Args[0].Pos(), diag.Type, "invalid argument: copy destination %s (type %s) is not a slice or view", exprStr(e.Args[0]), dst.Type)
			return invalid
		}
		if se == nil || IsString(src.Type) {
			c.errorf(e.Args[1].Pos(), diag.Type, "invalid argument: copy source %s (type %s) is not a slice, array or view", exprStr(e.Args[1]), src.Type)
			return invalid
		}
		if !Identical(de, se) {
			c.errorf(e.Pos(), diag.Type, "arguments to copy have different element types %s and %s", de, se)
			return invalid
		}
		if !Cloneable(de) {
			c.errorf(e.Pos(), diag.Type, "cannot copy elements of type %s (not cloneable)", de)
			return invalid
		}
		switch d, _, _ := derefAll(dst.Type); {
		case dst.Type.Kind == View:
			c.errorf(e.Args[0].Pos(), diag.Mutability, "cannot copy into shared view %s; use a mutable view mut(s[a:b])", exprStr(e.Args[0]))
			return invalid
		case Under(d).Kind == Array:
			c.errorf(e.Args[0].Pos(), diag.Type, "copy destination %s is an array; copy into a mutable view mut(%s[:])", exprStr(e.Args[0]), exprStr(e.Args[0]))
			return invalid
		case !IsView(dst.Type) && dst.Mode != Variable:
			if _, ok := unparen(e.Args[0]).(*ast.SliceExpr); !ok {
				c.errorf(e.Args[0].Pos(), diag.Type, "copy destination %s is not an addressable place", exprStr(e.Args[0]))
				return invalid
			}
		}
		return TV{Mode: Value, Type: TInt}
	case "split":
		// split(v, i): v[:i] and v[i:] as two disjoint views
		// (docs/design/0008-lifetimes.md)
		if !c.nargs(e, name, 2, 2) {
			return invalid
		}
		v := c.expr(e.Args[0], nil)
		if v.Type.Kind == Invalid || !c.isValue(e.Args[0], v) {
			return invalid
		}
		if !IsView(v.Type) {
			c.errorf(e.Args[0].Pos(), diag.Type, "invalid argument: split needs a view or mutview, not %s (type %s); borrow one with %s[:] or mut(%s[:])", exprStr(e.Args[0]), v.Type, exprStr(e.Args[0]), exprStr(e.Args[0]))
			return invalid
		}
		i := c.expr(e.Args[1], TInt)
		if i.Type.Kind == Invalid {
			return invalid
		}
		if !IsInteger(i.Type) {
			c.errorf(e.Args[1].Pos(), diag.Type, "invalid argument: split index %s (type %s) must be an integer", exprStr(e.Args[1]), i.Type)
			return invalid
		}
		c.convert(e.Args[1], i, TInt)
		half := &Type{Kind: v.Type.Kind, Elem: v.Type.Elem}
		return TV{Mode: Value, Type: NewTuple(half, half)}
	case "take":
		if !c.nargs(e, name, 1, 1) {
			return invalid
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid {
			return invalid
		}
		if x.Mode != Variable {
			c.errorf(e.Args[0].Pos(), diag.Type, "take requires an addressable place, got %s", exprStr(e.Args[0]))
			return invalid
		}
		if !Zeroable(x.Type) {
			c.errorf(e.Args[0].Pos(), diag.Type, "cannot take %s: type %s has no zero value to leave behind", exprStr(e.Args[0]), x.Type)
			return invalid
		}
		return TV{Mode: Value, Type: x.Type}
	case "clone":
		if !c.nargs(e, name, 1, 1) {
			return invalid
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid || !c.isValue(e.Args[0], x) {
			return invalid
		}
		x = c.defaultType(e.Args[0], x)
		t := x.Type
		if t.Kind == Ref || t.Kind == MutRef {
			t = t.Elem
		} else if IsView(t) {
			t = NewSlice(t.Elem) // clone(view) produces an owned slice
		}
		if IsIface(t) && !Cloneable(t) {
			c.errorf(e.Args[0].Pos(), diag.Type, "cannot clone value of interface type %s: its dynamic types may not be cloneable (an interface that embeds cloneable can be cloned)", t)
			return invalid
		}
		if !Cloneable(t) {
			c.errorf(e.Args[0].Pos(), diag.Type, "cannot clone value of type %s (types with Drop or exclusive references are not cloneable)", t)
			return invalid
		}
		return TV{Mode: Value, Type: t}
	case "mutex", "rwmutex", "once", "cell", "rc", "arc", "weak":
		return c.wrapCtorCall(e, name, hint)
	case "close":
		if !c.nargs(e, name, 1, 1) {
			return TV{Mode: NoValue, Type: TVoid}
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid || !c.isValue(e.Args[0], x) {
			return TV{Mode: NoValue, Type: TVoid}
		}
		t, _, _ := derefAll(x.Type)
		switch u := Under(t); {
		case u.Kind != Chan:
			c.errorf(e.Args[0].Pos(), diag.Type, "invalid operation: close of non-channel %s (type %s)", exprStr(e.Args[0]), x.Type)
		case u.Dir == ChanRecv:
			c.errorf(e.Args[0].Pos(), diag.Type, "invalid operation: close of receive-only channel %s (type %s)", exprStr(e.Args[0]), x.Type)
		}
		return TV{Mode: NoValue, Type: TVoid}
	case "clear":
		// clear(mut(m)) / clear(mut(s[:])) (0033 decision 5): an
		// exclusive borrow of the map or of the slice's elements
		if !c.nargs(e, name, 1, 1) {
			return TV{Mode: NoValue, Type: TVoid}
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid || !c.isValue(e.Args[0], x) {
			return TV{Mode: NoValue, Type: TVoid}
		}
		t := x.Type
		var elem *Type
		switch {
		case t.Kind == MutRef && IsMap(Under(t.Elem)):
			info.ElemTyp = Under(t.Elem)
			return TV{Mode: NoValue, Type: TVoid}
		case t.Kind == MutView:
			elem = t.Elem
		case t.Kind == MutRef && Under(t.Elem).Kind == Slice:
			elem = Under(t.Elem).Elem
		default:
			d, _, _ := derefAll(t)
			if u := Under(d); IsMap(u) || u.Kind == Slice || u.Kind == View || u.Kind == Array {
				arg := e.Args[0]
				if u, ok := unparen(arg).(*ast.UnaryExpr); ok && u.Op == token.AND {
					arg = u.X
				}
				c.errorf(e.Args[0].Pos(), diag.Mutability, "clear needs a mutable borrow of the map or slice: clear(mut(%s))", exprStr(arg))
			} else {
				c.errorf(e.Args[0].Pos(), diag.Type, "invalid argument: %s (type %s) must be a map or slice", exprStr(e.Args[0]), t)
			}
			return TV{Mode: NoValue, Type: TVoid}
		}
		if !Zeroable(elem) {
			c.errorf(e.Args[0].Pos(), diag.Type, "cannot clear the elements: element type %s has no zero value", elem)
		}
		info.ElemTyp = NewMutView(elem)
		return TV{Mode: NoValue, Type: TVoid}
	case "delete":
		if !c.nargs(e, name, 2, 2) {
			return TV{Mode: NoValue, Type: TVoid}
		}
		x := c.expr(e.Args[0], nil)
		if x.Type.Kind == Invalid || !c.isValue(e.Args[0], x) {
			c.expr(e.Args[1], nil)
			return TV{Mode: NoValue, Type: TVoid}
		}
		t, _, _ := derefAll(x.Type)
		if !IsMap(t) {
			c.errorf(e.Args[0].Pos(), diag.Type, "invalid argument: %s (type %s) is not a map", exprStr(e.Args[0]), x.Type)
			c.expr(e.Args[1], nil)
			return TV{Mode: NoValue, Type: TVoid}
		}
		if x.Mode != Variable {
			c.errorf(e.Args[0].Pos(), diag.Type, "cannot delete from %s: it is not an addressable place", exprStr(e.Args[0]))
		}
		c.mapKey(e.Args[1], Under(t), nil)
		return TV{Mode: NoValue, Type: TVoid}
	case "complex":
		return c.complexBuiltin(e)
	case "real", "imag":
		return c.realImag(e, name)
	case "min", "max":
		if !c.nargs(e, name, 1, -1) {
			return invalid
		}
		var t *Type
		var tvs []TV
		for _, a := range e.Args {
			x := c.expr(a, nil)
			tvs = append(tvs, x)
			if x.Type.Kind == Invalid {
				return invalid
			}
			if !IsUntyped(x.Type) {
				t = x.Type
			}
		}
		if t == nil {
			for i, a := range e.Args {
				tvs[i] = c.defaultType(a, tvs[i])
			}
			t = tvs[0].Type
		}
		for i, a := range e.Args {
			if !c.assign(a, tvs[i], t, "argument to "+name) {
				return invalid
			}
		}
		if IsComplex(t) {
			c.errorf(e.Pos(), diag.Type, "invalid argument: %s values cannot be ordered (argument to %s)", t, name)
			return invalid
		}
		if !IsOrdered(t) || IsString(t) {
			c.errorf(e.Pos(), diag.Type, "%s requires numeric arguments", name)
			return invalid
		}
		return TV{Mode: Value, Type: t}
	}
	c.errorf(e.Pos(), diag.Unsupported, "builtin %s", name)
	return invalid
}

// Printable reports whether fmt can format values of type t.
func Printable(t *Type) bool { return printable(t, map[*TypeName]bool{}) }

// PointerLike reports whether %p formats t: the address of a box, a
// reference or handle, the elements of a slice or view, a map or a
// channel (Go's %p operands, functions excepted).
func PointerLike(t *Type) bool {
	switch Under(t).Kind {
	case Box, Ref, MutRef, Rc, Arc, Chan, Slice, View, MutView, Map:
		return true
	}
	return false
}

// printable is Printable with a guard for recursive types (a revisited
// type is assumed printable: it depends only on its other components).
func printable(t *Type, seen map[*TypeName]bool) bool {
	switch t.Kind {
	case Named:
		if seen[t.Name] {
			return true
		}
		seen[t.Name] = true
		if m, _ := FmtMethod(t); m != nil {
			return true // %v prints through its String or Error method
		}
		return printable(t.Name.Underlying, seen)
	case Ref, MutRef, View, MutView, Box, Array, Slice:
		return printable(t.Elem, seen)
	case Map:
		return printable(t.Key, seen) && printable(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if !printable(f.Type, seen) {
				return false
			}
		}
		return true
	case Rc, Arc:
		// through its value's String or Error method (FmtMethod)
		m, _ := FmtMethod(t)
		return m != nil
	case Tuple, Invalid, Fn, OwnFn, Chan, WaitGroup, CountWG, Mutex, RWMutex, Once, Cell, Guard, Atomic, Weak:
		return false
	}
	return true
}

var fmtFuncs = map[string]bool{"Println": true, "Print": true, "Printf": true, "Sprintf": true, "Sprint": true, "Sprintln": true, "Errorf": true,
	"Fprint": true, "Fprintf": true, "Fprintln": true}

func (c *checker) fmtCall(e *ast.CallExpr, sel *ast.Ident) TV {
	name := sel.Name
	if !fmtFuncs[name] {
		c.errorf(sel.Pos(), diag.Unsupported, "fmt.%s is not supported (available: Print, Println, Printf, Sprint, Sprintln, Sprintf, Fprint, Fprintln, Fprintf, Errorf)", name)
		c.argsOnly(e)
		return invalid
	}
	ci := &CallInfo{Kind: CallFmt, Name: name, Wrap: -1}
	c.info.Calls[e] = ci
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	args := c.expandArgs(e, nil) // fmt.Println(g()) prints g's results (0024)
	defer c.endArgs(e)
	var roles []byte // a constant format's operands: roleStarW, roleStarP, roleWrap or the verb
	if strings.HasPrefix(name, "F") {
		if len(args) == 0 {
			c.errorf(e.Rparen, diag.Type, "not enough arguments in call to fmt.%s", name)
			return invalid
		}
		ci.Func = c.fprintWriter(args[0], name)
		args = args[1:]
	}
	if name == "Printf" || name == "Sprintf" || name == "Errorf" || name == "Fprintf" {
		if len(args) == 0 {
			c.errorf(e.Rparen, diag.Type, "not enough arguments in call to fmt.%s", name)
			return invalid
		}
		f := c.expr(args[0], nil)
		ft, _, _ := derefAll(f.Type)
		switch {
		case f.Type.Kind == Invalid:
		case f.Mode == Constant && IsString(f.Type) && !e.Ellipsis.IsValid():
			c.convert(args[0], f, TString)
			vs, err := ParseFormat(constant.StringVal(f.Val))
			nverbs := 0
			for _, v := range vs {
				nverbs += v.Operands()
			}
			nwrap := 0
			for _, v := range vs {
				if v.Verb == 'w' {
					nwrap++
				}
			}
			if err != "" {
				c.errorf(args[0].Pos(), diag.Type, "fmt.%s format %s", name, err)
			} else if nwrap > 0 && name != "Errorf" {
				c.errorf(args[0].Pos(), diag.Type, "fmt.%s format has verb %%w: only fmt.Errorf wraps errors (docs/design/0028-error-wrapping.md)", name)
			} else if nwrap > 1 {
				c.errorf(args[0].Pos(), diag.Unsupported, "fmt.Errorf with more than one %%w (multi-error wrapping is not supported)")
			} else if nverbs != len(args)-1 {
				if stars := nverbs - (len(vs) - 1); stars > 0 {
					c.errorf(e.Pos(), diag.Type, "fmt.%s format has %d verbs and %d * operands but %d arguments", name, len(vs)-1, stars, len(args)-1)
				} else {
					c.errorf(e.Pos(), diag.Type, "fmt.%s format has %d verbs but %d arguments", name, nverbs, len(args)-1)
				}
			} else {
				roles = operandRoles(vs)
			}
		case c.isValue(args[0], f) && IsString(ft):
			// formatted at run time (docs/design/0019-variadics.md)
			c.defaultType(args[0], f)
			ci.DynFormat = true
		default:
			c.errorf(args[0].Pos(), diag.Type, "cannot use %s (type %s) as the format of fmt.%s: want a string", exprStr(args[0]), f.Type, name)
		}
		args = args[1:]
	}
	if e.Ellipsis.IsValid() {
		if len(args) != 1 {
			c.errorf(e.Ellipsis, diag.Type, "can only use ... with the only operand of fmt.%s (after the format)", name)
			c.argsOnly(e)
			return invalid
		}
		x := c.expr(args[0], nil)
		if x.Type.Kind == Invalid || !c.isValue(args[0], x) {
			return invalid
		}
		st, _, _ := derefAll(x.Type)
		su := Under(st)
		// elements: interface values, or shared borrows of them (a
		// ...ref[any] parameter, 0032; the same C representation)
		if (su.Kind != Slice && su.Kind != View && su.Kind != MutView) || !IsIface(su.Elem) && !(su.Elem.Kind == Ref && IsIface(su.Elem.Elem)) {
			c.errorf(args[0].Pos(), diag.Type, "cannot use %s (type %s) as []any value in argument to fmt.%s", exprStr(args[0]), x.Type, name)
			return invalid
		}
		ci.Spread = true
		args = nil
	}
	for i, a := range args {
		x := c.expr(a, nil)
		if x.Type.Kind == Invalid || !c.isValue(a, x) {
			continue
		}
		var role byte
		if i < len(roles) {
			role = roles[i]
		}
		if role != roleWrap {
			x = c.defaultType(a, x)
		}
		switch role {
		case roleWrap:
			// %w: an owned error, moved into the new error (0028)
			ci.Wrap = i
			if IsRef(x.Type) {
				c.errorf(a.Pos(), diag.Type, "%%w needs an owned error (move it, or wrap clone(...)), have %s", x.Type)
			} else {
				c.assign(a, x, universe.Lookup("error").(*TypeName).Type(), "%w operand of fmt.Errorf")
			}
			continue
		case roleStarW, roleStarP:
			if !IsInteger(x.Type) {
				what := map[byte]string{roleStarW: "width", roleStarP: "precision"}[role]
				c.errorf(a.Pos(), diag.Type, "fmt.%s %s * needs an int operand, have %s", name, what, x.Type)
			}
			continue
		case 'T':
			continue // %T formats only the type
		case 'p':
			if !PointerLike(x.Type) {
				c.errorf(a.Pos(), diag.Type, "fmt.%s format %%p has arg %s of wrong type %s: %%p needs a pointer, slice, map or channel", name, exprStr(a), x.Type)
			}
			continue
		}
		if x.Type.Kind != Invalid && !Printable(x.Type) {
			c.errorf(a.Pos(), diag.Type, "cannot format %s (type %s)", exprStr(a), x.Type)
		}
	}
	if strings.HasPrefix(name, "S") {
		return TV{Mode: Value, Type: TString}
	}
	if strings.HasPrefix(name, "F") {
		if ci.Func == nil {
			return invalid
		}
		return c.result(ci.Func)
	}
	if name == "Errorf" {
		if c.info.ErrorsNew == nil {
			c.errorf(sel.Pos(), diag.Internal, "fmt.Errorf: error prelude missing")
			return invalid
		}
		return TV{Mode: Value, Type: universe.Lookup("error").(*TypeName).Type()}
	}
	return TV{Mode: NoValue, Type: TVoid}
}

// fprintWriter checks the writer argument of fmt.Fprint*: a borrow of a
// value with a Write(view[byte]) (int, error) method — shared for a ref,
// shared or mutating for a mut. It returns the prelude function that
// writes the formatted text (nil after an error).
func (c *checker) fprintWriter(a ast.Expr, name string) *Func {
	w := c.expr(a, nil)
	if w.Type.Kind == Invalid || !c.isValue(a, w) {
		return nil
	}
	f := c.info.Fprint
	if w.Type.Kind == MutRef {
		f = c.info.FprintMut
	}
	if f == nil {
		c.errorf(a.Pos(), diag.Internal, "fmt.%s: prelude missing", name)
		return nil
	}
	pt := f.Params[0].Type
	if w.Type.Kind != Ref && w.Type.Kind != MutRef {
		c.errorf(a.Pos(), diag.Type, "cannot use %s (type %s) as the writer of fmt.%s: pass a borrow of a value with a Write(view[byte]) (int, error) method (&w, or mut(w) when Write is mutating)", exprStr(a), w.Type, name)
		return nil
	}
	dyn := stripBoxes(w.Type.Elem)
	if ok, why := Implements(dyn, pt.Elem); !ok {
		if w.Type.Kind == Ref {
			if ok, _ := Implements(dyn, c.info.FprintMut.Params[0].Type.Elem); ok {
				c.errorf(a.Pos(), diag.Mutability, "cannot write to %s with fmt.%s: the Write method of %s is mutating; pass a mutable borrow, mut(...)", exprStr(a), name, dyn)
				return nil
			}
		}
		c.errorf(a.Pos(), diag.Type, "cannot use %s (type %s) as the writer of fmt.%s: %s has no Write(view[byte]) (int, error) method (%s)", exprStr(a), w.Type, name, dyn, why)
		return nil
	}
	c.assign(a, w, pt, "fmt."+name)
	return f
}

// Operand roles other than a verb (not letters: %E and %p are verbs).
const (
	roleStarW = 1 // a * width
	roleStarP = 2 // a * precision
	roleWrap  = 3 // the error %w wraps
)

// operandRoles lists what a constant format does with each operand:
// roleStarW or roleStarP for a * width or precision, roleWrap for %w,
// otherwise the verb.
func operandRoles(vs []Verb) []byte {
	var rs []byte
	for _, v := range vs {
		if v.StarW {
			rs = append(rs, roleStarW)
		}
		if v.StarP {
			rs = append(rs, roleStarP)
		}
		switch v.Verb {
		case 0:
		case 'w':
			rs = append(rs, roleWrap)
		default:
			rs = append(rs, v.Verb)
		}
	}
	return rs
}

// errorsCall checks errors.New(s) and errors.Is(err, target): calls of
// prelude functions.
func (c *checker) errorsCall(e *ast.CallExpr, sel *ast.Ident) TV {
	var f *Func
	switch sel.Name {
	case "New":
		f = c.info.ErrorsNew
	case "Is":
		f = c.info.ErrorsIs
	case "Unwrap":
		f = c.info.ErrorsUnwrap
	case "__gbc_asWalk": // errors.As[T], rewritten (errors_as.go)
		f = c.info.ErrorsAsWalk
	}
	if f == nil {
		if sel.Name == "As" {
			c.errorf(sel.Pos(), diag.Type, "errors.As takes the target type as a type argument: v, ok := errors.As[T](&err) (docs/design/0028-error-wrapping.md)")
			c.argsOnly(e)
			return invalid
		}
		if sel.Name == "Join" {
			c.errorf(sel.Pos(), diag.Unsupported, "errors.Join is not supported (one error wraps at most one error, docs/design/0028-error-wrapping.md)")
			c.argsOnly(e)
			return invalid
		}
		c.errorf(sel.Pos(), diag.Unsupported, "errors.%s is not supported (available: New, Is, Unwrap, As)", sel.Name)
		c.argsOnly(e)
		return invalid
	}
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	c.info.Calls[e] = &CallInfo{Kind: CallFunc, Func: f}
	c.args(e, f.Params, "errors."+sel.Name, false)
	return c.result(f)
}

// Verb is one parsed formatting directive.
type Verb struct {
	Lit   string // literal text preceding the verb
	Verb  byte   // 0 for trailing literal
	Minus bool
	Plus  bool
	Zero  bool
	Space bool // ' ' flag
	Sharp bool // '#' flag
	Width int
	Prec  int  // -1 if absent
	StarW bool // width is the next operand (%*d)
	StarP bool // precision is the next operand (%.*f)
}

// Operands is the number of operands the verb consumes: one for each *
// and one for the verb.
func (v Verb) Operands() int {
	if v.Verb == 0 {
		return 0
	}
	n := 1
	if v.StarW {
		n++
	}
	if v.StarP {
		n++
	}
	return n
}

// ParseFormat splits a constant format string into verbs. Supported verbs:
// %v %d %s %t %f %F %g %e %x %X %c %q %b %o %U %T %w %%; flags - + 0 space #
// (%#v: Go syntax);
// width and .precision, either may be * (docs/design/0024-go-compat-gaps.md).
func ParseFormat(f string) ([]Verb, string) {
	var out []Verb
	var lit strings.Builder
	for i := 0; i < len(f); i++ {
		if f[i] != '%' {
			lit.WriteByte(f[i])
			continue
		}
		i++
		if i >= len(f) {
			return nil, "ends with a lone %"
		}
		if f[i] == '%' {
			lit.WriteByte('%')
			continue
		}
		v := Verb{Prec: -1}
		for ; i < len(f) && strings.IndexByte("-+0 #", f[i]) >= 0; i++ {
			switch f[i] {
			case '-':
				v.Minus = true
			case '+':
				v.Plus = true
			case '0':
				v.Zero = true
			case ' ':
				v.Space = true
			case '#':
				v.Sharp = true
			}
		}
		if i < len(f) && f[i] == '*' {
			v.StarW = true
			i++
		} else {
			for ; i < len(f) && f[i] >= '0' && f[i] <= '9'; i++ {
				v.Width = v.Width*10 + int(f[i]-'0')
			}
		}
		if i < len(f) && f[i] == '.' {
			i++
			v.Prec = 0
			if i < len(f) && f[i] == '*' {
				v.StarP = true
				i++
			} else {
				for ; i < len(f) && f[i] >= '0' && f[i] <= '9'; i++ {
					v.Prec = v.Prec*10 + int(f[i]-'0')
				}
			}
		}
		if i >= len(f) {
			return nil, "ends in the middle of a verb"
		}
		if strings.IndexByte("vdstfFgeEGxXcqboUTwp", f[i]) < 0 {
			if f[i] < ' ' || f[i] >= 0x7f {
				return nil, "has unsupported verb %" + strconv.QuoteRune(rune(f[i]))
			}
			return nil, "has unsupported verb %" + string(f[i])
		}
		v.Verb = f[i]
		v.Lit = lit.String()
		lit.Reset()
		out = append(out, v)
	}
	out = append(out, Verb{Lit: lit.String(), Prec: -1})
	return out, ""
}

// CountVerbs returns the number of operands a constant format consumes.
func CountVerbs(f string) (int, string) {
	vs, err := ParseFormat(f)
	if err != "" {
		return 0, err
	}
	n := 0
	for _, v := range vs {
		n += v.Operands()
	}
	return n, ""
}

var _ = token.NoPos

// appendSpread checks append(dst, src...): src is read (not consumed) and
// its elements are copied, so they must be Copy; src may be a slice, a
// view or a borrow of one, or a string when dst is a []byte.
func (c *checker) appendSpread(e *ast.CallExpr, elem *Type) {
	if len(e.Args) != 2 {
		c.errorf(e.Pos(), diag.Type, "can only use ... with final argument in list")
		c.argsOnly(&ast.CallExpr{Args: e.Args[1:]})
		return
	}
	a := e.Args[1]
	x := c.expr(a, nil)
	if x.Type.Kind == Invalid || !c.isValue(a, x) {
		return
	}
	if IsUntyped(x.Type) && IsString(x.Type) {
		x = c.convert(a, x, TString)
	}
	t := x.Type
	for !t.Raw && (t.Kind == Ref || t.Kind == MutRef) {
		t = t.Elem
	}
	u := Under(t)
	switch {
	case IsString(u) && Identical(Under(elem), TUint8):
	case (u.Kind == Slice || IsView(u)) && Identical(u.Elem, elem):
		if cl, ok := unparen(a).(*ast.CallExpr); !IsCopy(elem) && ok && len(cl.Args) == 1 && c.isBuiltin(cl.Fun, "clone") {
			// append(dst, clone(src)...): the elements are cloned one by
			// one into dst, src only read (0066 decision 2)
			c.info.SpreadClones[e] = true
		} else if !IsCopy(elem) {
			c.errorf(a.Pos(), diag.Move, "append(dst, %s...) copies the elements, but %s is not copyable; append them one at a time (moving or cloning each)", exprStr(a), elem)
		}
	case u.Kind == Array && Identical(u.Elem, elem):
		c.errorf(a.Pos(), diag.Type, "cannot use array %s with ...: use %s[:]", exprStr(a), exprStr(a))
	default:
		c.errorf(a.Pos(), diag.Type, "cannot use %s (type %s) as []%s value with ... in argument to append", exprStr(a), x.Type, elem)
	}
}

// noteHelper: a declared function that calls a Helper function
// (t.Helper()) receives its caller's call site (Func.CallSite).
// A function literal is not marked: it is called through a value.
func (c *checker) noteHelper(callee *Func) {
	if callee != nil && callee.Helper && c.fn != nil && c.fn.Lit == nil {
		c.fn.CallSite = true
	}
}

// complexBuiltin checks complex(r, i) (docs/design/0053-complex-numbers.md
// decision 4): two float64 operands make a complex128, two float32 a
// complex64 (0056 decision 6); two untyped
// constants make an untyped complex constant; an untyped operand takes
// the other operand's type.
func (c *checker) complexBuiltin(e *ast.CallExpr) TV {
	if !c.nargs(e, "complex", 2, 2) {
		return invalid
	}
	x := c.expr(e.Args[0], nil)
	y := c.expr(e.Args[1], nil)
	if x.Type.Kind == Invalid || y.Type.Kind == Invalid || !c.isValue(e.Args[0], x) || !c.isValue(e.Args[1], y) {
		return invalid
	}
	realConst := func(a ast.Expr, v TV) bool {
		if !IsNumeric(v.Type) || constant.ToFloat(v.Val).Kind() == constant.Unknown {
			c.errorf(a.Pos(), diag.Type, "invalid argument: %s (untyped constant %s) must be a real number", exprStr(a), v.Val)
			return false
		}
		return true
	}
	if IsUntyped(x.Type) && IsUntyped(y.Type) {
		if x.Mode == Constant && y.Mode == Constant {
			if !realConst(e.Args[0], x) || !realConst(e.Args[1], y) {
				return invalid
			}
			v := constant.BinaryOp(constant.ToFloat(x.Val), token.ADD, constant.MakeImag(constant.ToFloat(y.Val)))
			return TV{Mode: Constant, Type: TUComplex, Val: v}
		}
		x = c.convert(e.Args[0], x, TFloat64)
		y = c.convert(e.Args[1], y, TFloat64)
	} else if IsUntyped(x.Type) {
		x = c.convert(e.Args[0], x, y.Type)
	} else if IsUntyped(y.Type) {
		y = c.convert(e.Args[1], y, x.Type)
	}
	if x.Type.Kind == Invalid || y.Type.Kind == Invalid {
		return invalid
	}
	if !Identical(x.Type, y.Type) {
		c.errorf(e.Pos(), diag.Type, "invalid operation: %s (mismatched types %s and %s)", exprStr(e), x.Type, y.Type)
		return invalid
	}
	if !IsFloat(x.Type) {
		c.errorf(e.Pos(), diag.Type, "invalid argument: arguments have type %s, expected floating-point", x.Type)
		return invalid
	}
	ct := TComplex128
	if Under(x.Type).Kind == Float32 {
		ct = TComplex64 // docs/design/0056-float32.md decision 6
	}
	if x.Mode == Constant && y.Mode == Constant {
		v := constant.BinaryOp(constant.ToFloat(x.Val), token.ADD, constant.MakeImag(constant.ToFloat(y.Val)))
		return TV{Mode: Constant, Type: ct, Val: v}
	}
	return TV{Mode: Value, Type: ct}
}

// realImag checks real(c) and imag(c): the parts of a complex128 are
// float64 values, of a complex64 float32 values; of an untyped numeric constant, untyped float
// constants (0053 decision 4).
func (c *checker) realImag(e *ast.CallExpr, name string) TV {
	if !c.nargs(e, name, 1, 1) {
		return invalid
	}
	a := e.Args[0]
	x := c.expr(a, nil)
	if x.Type.Kind == Invalid || !c.isValue(a, x) {
		return invalid
	}
	part := func(v constant.Value) constant.Value {
		cv := constant.ToComplex(v)
		if name == "real" {
			return constant.ToFloat(constant.Real(cv))
		}
		return constant.ToFloat(constant.Imag(cv))
	}
	if IsUntyped(x.Type) && x.Mode == Constant && IsNumeric(x.Type) {
		return TV{Mode: Constant, Type: TUFloat, Val: part(x.Val)}
	}
	if IsUntyped(x.Type) {
		x = c.defaultType(a, x)
		if x.Type.Kind == Invalid {
			return invalid
		}
	}
	if !IsComplex(x.Type) {
		c.errorf(a.Pos(), diag.Type, "invalid argument: %s (type %s) is not a complex number", exprStr(a), x.Type)
		return invalid
	}
	ft := TFloat64
	if Under(x.Type).Kind == Complex64 {
		ft = TFloat32 // docs/design/0056-float32.md decision 6
	}
	if x.Mode == Constant {
		return TV{Mode: Constant, Type: ft, Val: part(x.Val)}
	}
	return TV{Mode: Value, Type: ft}
}

// mapsCloneArg checks that maps.Clone's argument is a map (or a borrow
// of one), as Go's signature requires; clone accepts any cloneable value.
func (c *checker) mapsCloneArg(e *ast.CallExpr) bool {
	if len(e.Args) != 1 {
		return true // clone reports the count
	}
	save := c.diags
	c.diags = diag.NewList(save.Fset)
	t := c.exprProbe(e.Args[0])
	c.diags = save
	if t == nil {
		return true // clone reports the argument's errors
	}
	if t.Kind == Ref || t.Kind == MutRef {
		t = t.Elem
	}
	if u := Under(t); u == nil || u.Kind != Map {
		c.errorf(e.Args[0].Pos(), diag.Type, "cannot use %s (type %s) as a map in argument to maps.Clone", exprStr(e.Args[0]), t)
		c.argsOnly(e)
		return false
	}
	return true
}
