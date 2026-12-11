package types

import (
	"go/ast"

	"gbc/internal/diag"
)

// Synchronization and shared ownership (docs/design/0011-sync.md,
// docs/design/0012-shared-ownership.md): mutex/rwmutex/cell/rc/arc/weak
// type constructors and constructor builtins, methods of these types and
// of atomics, and guard methods.

var wrapKinds = map[string]Kind{"mutex": Mutex, "rwmutex": RWMutex, "once": Once, "cell": Cell, "rc": Rc, "arc": Arc, "weak": Weak}

var atomicTypes = map[string]*Type{"Int32": TInt32, "Int64": TInt64, "Uint32": TUint32, "Uint64": TUint64, "Bool": TBool}

// isWrapCtor reports whether name is a builtin wrapper type constructor.
func isWrapCtor(name string) bool { _, ok := wrapKinds[name]; return ok }

// isSyncKind reports whether values of kind k have builtin methods.
func isSyncKind(k Kind) bool {
	return k == Mutex || k == RWMutex || k == Once || k == Cell || k == Atomic || k == Weak || k == CountWG
}

func (c *checker) wrapType(name string, elemX ast.Expr) *Type {
	elem := c.typ(elemX)
	if elem.Kind == Invalid {
		return TInvalid
	}
	if containsRef(elem) {
		c.noRefInside(elem, elemX.Pos(), "a "+name)
		return TInvalid
	}
	if elem.Kind == Tuple {
		c.errorf(elemX.Pos(), diag.Type, "invalid %s element type %s", name, elem)
		return TInvalid
	}
	return NewWrap(wrapKinds[name], elem)
}

// wrapCtorCall checks mutex(v), rwmutex(v), cell(v), rc(v), arc(v) and
// weak(r).
func (c *checker) wrapCtorCall(e *ast.CallExpr, name string, hint *Type) TV {
	if !c.nargs(e, name, 1, 1) {
		return invalid
	}
	a := e.Args[0]
	if name == "weak" {
		x := c.expr(a, nil)
		if x.Type.Kind == Invalid || !c.isValue(a, x) {
			return invalid
		}
		t := x.Type
		if t.Kind == Ref || t.Kind == MutRef {
			t = t.Elem
		}
		if Under(t).Kind != Rc {
			c.errorf(a.Pos(), diag.Type, "invalid argument: weak needs an rc[T] handle, not %s (type %s)", exprStr(a), x.Type)
			return invalid
		}
		return TV{Mode: Value, Type: NewWrap(Weak, Under(t).Elem)}
	}
	var elemHint *Type
	if hint != nil && Under(hint).Kind == wrapKinds[name] {
		elemHint = Under(hint).Elem
	}
	x := c.expr(a, elemHint)
	if x.Type.Kind == Invalid || !c.isValue(a, x) {
		return invalid
	}
	t := elemHint
	if t == nil || IsUntyped(x.Type) && elemHint == nil {
		x = c.defaultType(a, x)
		t = x.Type
	}
	if t.Kind == Invalid || t == TUNil {
		if t == TUNil {
			c.errorf(a.Pos(), diag.Type, "use of untyped nil in %s", name)
		}
		return invalid
	}
	if !c.assign(a, x, t, "argument to "+name) {
		return invalid
	}
	if containsRef(t) {
		c.noRefInside(t, a.Pos(), "a "+name)
		return invalid
	}
	if t.Kind == Tuple {
		c.errorf(a.Pos(), diag.Type, "%s needs a single value", name)
		return invalid
	}
	return TV{Mode: Value, Type: NewWrap(wrapKinds[name], t)}
}

// syncCall checks a method call on a mutex, rwmutex, cell, atomic or weak
// value (u is its underlying type). The receiver is borrowed shared.
func (c *checker) syncCall(e *ast.CallExpr, sel *ast.SelectorExpr, u *Type) TV {
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	name := sel.Sel.Name
	ci := &CallInfo{Kind: CallSync, Name: name, Recv: sel.X, ElemTyp: u}
	var params []*Type
	var result *Type
	none := TV{Mode: NoValue, Type: TVoid}
	switch {
	case u.Kind == Mutex && name == "Lock", u.Kind == RWMutex && name == "Lock":
		result = NewGuard(u.Elem, u.Kind, true)
	case u.Kind == Mutex && name == "LockChecked":
		// Lock that panics when this goroutine already holds the mutex
		// through LockChecked (0012; M48 T9, //gbc:shared sync)
		result = NewGuard(u.Elem, u.Kind, true)
	case u.Kind == RWMutex && name == "RLock":
		result = NewGuard(u.Elem, u.Kind, false)
	case u.Kind == Cell && name == "Borrow":
		result = NewGuard(u.Elem, Cell, false)
	case u.Kind == Cell && name == "BorrowMut":
		result = NewGuard(u.Elem, Cell, true)
	case u.Kind == Weak && name == "Upgrade":
		result = NewTuple(NewWrap(Rc, u.Elem), TBool)
	case u.Kind == Atomic && name == "Load":
		result = u.Elem
	case u.Kind == Atomic && name == "Store":
		params = []*Type{u.Elem}
	case u.Kind == Atomic && name == "Swap":
		params, result = []*Type{u.Elem}, u.Elem
	case u.Kind == Atomic && name == "CompareAndSwap":
		params, result = []*Type{u.Elem, u.Elem}, TBool
	case u.Kind == Atomic && name == "Add" && u.Elem.Kind != Bool:
		params, result = []*Type{u.Elem}, u.Elem
	case u.Kind == CountWG && name == "Add":
		// a counting WaitGroup (0060): shared access, no loans held
		params = []*Type{TInt}
	case u.Kind == CountWG && (name == "Done" || name == "Wait"):
	case u.Kind == Once && name == "Do":
		// Do(f): f is func(), or func(mut[T]) writing the value
		// (0072 decision 1); a borrowed callable, run at most once
		params = []*Type{NewFunc(nil, TVoid, false)}
		if len(e.Args) == 1 && !onceEmpty(u) {
			if lit, ok := e.Args[0].(*ast.FuncLit); !ok || lit.Type.Params.NumFields() > 0 {
				params = []*Type{NewFunc([]*Type{NewMutRef(u.Elem)}, TVoid, false)}
			}
		}
	case u.Kind == Once && name == "Get" && !onceEmpty(u):
		// the value, after Do returned (it panics before)
		result = NewRef(u.Elem)
	case u.Kind == Once && name == "GetMut" && !onceEmpty(u):
		// the value through an exclusive borrow of the cell, whether
		// or not Do ran (0072 decision 1d, Rust's OnceLock::get_mut):
		// the mut borrow excludes a running Do and every reader
		result = NewMutRef(u.Elem)
	case u.Kind == Once && name == "Peek" && !onceEmpty(u):
		// the value after Do returned, T's zero value before (0072
		// decision 1c): a reference to a static zero T until the done
		// word is set, so T needs a zero value and nothing a shared
		// reference could change
		if !Zeroable(u.Elem) {
			c.errorf(sel.Sel.Pos(), diag.Type, "%s.Peek: %s has no zero value", exprStr(sel.X), u.Elem)
			c.argsOnly(e)
			return invalid
		}
		if w := onceInterior(u.Elem, map[*TypeName]bool{}); w != "" {
			c.errorf(sel.Sel.Pos(), diag.Type, "%s.Peek: %s holds a %s, which a shared reference to the zero value could change (use Get after Do)", exprStr(sel.X), u.Elem, w)
			c.argsOnly(e)
			return invalid
		}
		result = NewRef(u.Elem)
	default:
		hint := map[Kind]string{
			Mutex:   "Lock and LockChecked (unlock by destroying the guard, or with g.Unlock())",
			RWMutex: "Lock and RLock (unlock by destroying the guard, or with g.Unlock() / g.RUnlock())",
			Cell:    "Borrow and BorrowMut",
			Weak:    "Upgrade",
			Atomic:  "Load, Store, Swap, CompareAndSwap and (integers) Add",
			CountWG: "Add, Done and Wait",
			Once:    "Do, Get, GetMut and Peek",
		}[u.Kind]
		if onceEmpty(u) {
			hint = "Do"
		}
		c.errorf(sel.Sel.Pos(), diag.Type, "%s.%s undefined (type %s has methods %s)", exprStr(sel.X), name, u, hint)
		c.argsOnly(e)
		return invalid
	}
	c.info.Calls[e] = ci
	if len(e.Args) != len(params) {
		c.errorf(e.Rparen, diag.Type, "wrong number of arguments in call to %s.%s (have %d, want %d)", exprStr(sel.X), name, len(e.Args), len(params))
		c.argsOnly(e)
		return invalid
	}
	for i, a := range e.Args {
		c.assign(a, c.expr(a, params[i]), params[i], "argument to "+name)
	}
	if u.Kind == Once && name == "Do" {
		ci.Sig = params[0]
	}
	if result == nil {
		return none
	}
	return TV{Mode: Value, Type: result}
}

// onceInterior names a type held by value in t whose value a shared
// reference can change (a lock, once cell, cell, atomic or WaitGroup,
// or a type parameter, which may be one), or returns "": Peek's static
// zero value must stay zero.
func onceInterior(t *Type, seen map[*TypeName]bool) string {
	switch t.Kind {
	case Named:
		if t.Name.Archetype {
			return "type parameter " + t.String() // could be any of them
		}
		if seen[t.Name] {
			return ""
		}
		seen[t.Name] = true
		return onceInterior(t.Name.Underlying, seen)
	case Mutex, RWMutex, Once, Cell, Atomic, WaitGroup, CountWG:
		return t.String()
	case Array:
		return onceInterior(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if w := onceInterior(f.Type, seen); w != "" {
				return w
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if w := onceInterior(e, seen); w != "" {
				return w
			}
		}
	}
	return ""
}

// onceEmpty reports whether once type u is sync.Once (once[struct{}]),
// whose Do takes a func().
func onceEmpty(u *Type) bool {
	return u.Kind == Once && u.Elem.Kind == Struct && len(u.Elem.Fields) == 0
}

// guardCall checks g.Unlock() (exclusive lock guards), g.RUnlock() (read
// guards) and g.Release() (cell guards), which destroy the guard. It
// reports ok=false when sel names no guard method, so that methods of the
// guarded value are found.
func (c *checker) guardCall(e *ast.CallExpr, sel *ast.SelectorExpr, x TV) (TV, bool) {
	g := x.Type
	want := "Release"
	if g.Src != Cell {
		want = "Unlock"
		if !g.Excl {
			want = "RUnlock"
		}
	}
	name := sel.Sel.Name
	if name != want && name != "Unlock" && name != "RUnlock" && name != "Release" {
		return TV{}, false
	}
	c.info.Types[e.Fun] = TV{Mode: FuncMode, Type: TInvalid}
	none := TV{Mode: NoValue, Type: TVoid}
	if name != want {
		c.errorf(sel.Sel.Pos(), diag.Type, "%s.%s undefined (type %s: use %s.%s())", exprStr(sel.X), name, g, exprStr(sel.X), want)
		c.argsOnly(e)
		return none, true
	}
	if x.Mode != Variable {
		c.errorf(sel.X.Pos(), diag.Type, "%s.%s needs a guard variable (a temporary guard is released at the end of its statement)", exprStr(sel.X), name)
		c.argsOnly(e)
		return none, true
	}
	if len(e.Args) != 0 {
		c.errorf(e.Args[0].Pos(), diag.Type, "too many arguments in call to %s.%s", exprStr(sel.X), name)
		c.argsOnly(e)
		return none, true
	}
	c.info.Calls[e] = &CallInfo{Kind: CallSync, Name: name, Recv: sel.X, ElemTyp: g}
	return none, true
}

// notSendWhy explains why t is not Send (for diagnostics).
func notSendWhy(t *Type) string {
	return notSyncWhy(t)
}

// notSyncWhy explains why t is not Send or not Sync.
// ThreadSafe reports whether a goroutine may use a variable of type t
// that the spawning function also uses (wg.Go captures, 0011).
func ThreadSafe(t *Type) bool {
	return sendSync(t, true, map[*TypeName]bool{}) && Sync(t)
}

// NotSyncWhy explains why a type is not ThreadSafe.
func NotSyncWhy(t *Type) string { return notSyncWhy(t) }

func notSyncWhy(t *Type) string {
	if k := findKind(t, map[*TypeName]bool{}, Rc, Weak); k != nil {
		name := "rc"
		if k.Kind == Weak {
			name = "weak"
		}
		return name + " handles are not thread-safe (their counts are not atomic); use arc[T]"
	}
	if k := findKind(t, map[*TypeName]bool{}, Cell); k != nil {
		return "it contains a " + k.String() + ", which checks its borrows without synchronization; use mutex[T]"
	}
	if r := findIfaceRef(t, map[*TypeName]bool{}); r != nil {
		return "it holds a borrowed interface (" + r.String() + "), which may refer to a value that is not safe to share between goroutines (use the value itself, an owned interface or an arc)"
	}
	return "it is not safe to share between goroutines"
}

// findIfaceRef returns a borrowed interface type (ref[I], mut[I]) that is
// t or a component of t, or nil.
func findIfaceRef(t *Type, seen map[*TypeName]bool) *Type {
	if t == nil {
		return nil
	}
	if IsIfaceRef(t) {
		return t
	}
	switch t.Kind {
	case Named:
		if seen[t.Name] {
			return nil
		}
		seen[t.Name] = true
		return findIfaceRef(t.Name.Underlying, seen)
	case Map:
		if r := findIfaceRef(t.Key, seen); r != nil {
			return r
		}
		return findIfaceRef(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if r := findIfaceRef(f.Type, seen); r != nil {
				return r
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if r := findIfaceRef(e, seen); r != nil {
				return r
			}
		}
	default:
		return findIfaceRef(t.Elem, seen)
	}
	return nil
}

// findKind returns a component type of t of one of the kinds ks.
func findKind(t *Type, seen map[*TypeName]bool, ks ...Kind) *Type {
	if t == nil {
		return nil
	}
	for _, k := range ks {
		if t.Kind == k {
			return t
		}
	}
	switch t.Kind {
	case Named:
		if seen[t.Name] {
			return nil
		}
		seen[t.Name] = true
		return findKind(t.Name.Underlying, seen, ks...)
	case Map:
		if r := findKind(t.Key, seen, ks...); r != nil {
			return r
		}
		return findKind(t.Elem, seen, ks...)
	case Struct:
		for _, f := range t.Fields {
			if r := findKind(f.Type, seen, ks...); r != nil {
				return r
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if r := findKind(e, seen, ks...); r != nil {
				return r
			}
		}
	default:
		return findKind(t.Elem, seen, ks...)
	}
	return nil
}
