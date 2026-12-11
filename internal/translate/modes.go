package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Effects of one use of a variable (docs/design/0016-translator.md).
type effect uint

const (
	effRead     effect = 1 << iota
	effMut             // writes data behind the variable (visible to the caller in Go)
	effLocal           // writes the variable's own value (a local copy in Go)
	effReassign        // assigns the variable itself
	effEscape          // moves the value somewhere (stored, returned, sent, ...)
	effNil             // compared with nil
	effCapture         // captured by an owning closure of a defined function type (0063 decision 7)
)

// rangePlan describes a range loop over a slice/array whose element
// variable is not Copy: the loop iterates by index and binds the element
// as a borrow (ref) or as a clone.
type rangePlan struct {
	elem  *types.Var
	clone bool
	iter  *ast.Ident // range over a library iterator lending elements: clone this variable in the body
	mut   bool       // the element is mutated through the variable: mut(xs[i])
	idx   string     // index variable name to use when the key is blank
}

// cmpPlan: a sort.Slice comparator func(i, j int) bool rewritten to
// func(a, b ref[T]) bool.
type cmpPlan struct {
	slice  string // source text of the sorted slice
	i, j   *types.Var
	a, b   string
	elem   types.Type
	bad    token.Pos // a use of i or j other than slice[i] / slice[j]
	params *ast.FieldList
}

// unsupported reports Go features the translator does not handle.
func (t *translator) unsupported() {
	for _, f := range t.files {
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if t.mod.isLocalPath(p) {
				continue // translated with the root (0031)
			}
			if !strings.Contains(strings.SplitN(p, "/", 2)[0], ".") {
				continue
			}
			dp, why := t.mod.dep(p)
			switch {
			case dp != nil:
				// a required module's package, translated with the
				// root (M50 T1)
			case t.mod.deps == nil && t.mod.depErr == nil:
				t.errorf(imp.Pos(), "import %q: not a standard or local package (go.mod requires no module)", p)
			default:
				t.errorf(imp.Pos(), "import %q: cannot resolve the module: %s", p, why)
			}
		}
	}
}

// infer computes parameter/receiver modes (a fixed point over the call
// graph), interface method mutability, range plans and comparator plans.
func (t *translator) infer() {
	t.modes = map[*types.Var]mode{}
	t.ifaceMut = t.ifaceMutMarks() // //gbc:mut (ifacemut.go)
	t.ranges = map[*ast.RangeStmt]*rangePlan{}
	t.addrMut = map[*ast.UnaryExpr]bool{}
	t.cmpRefs = map[*ast.FuncLit]*cmpPlan{}
	t.localBorrows = map[*ast.AssignStmt]bool{}
	t.inMut = map[*types.Var]bool{}
	t.borrowed = map[*types.Var]mode{}
	var params []*types.Var
	t.planNamedTypeFuncs()
	t.planAsForwarders()
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv != nil {
			for _, fl := range fd.Recv.List {
				for _, n := range fl.Names {
					if v, ok := t.info.Defs[n].(*types.Var); ok {
						params = append(params, v)
					}
				}
			}
		}
		for _, fl := range fd.Type.Params.List {
			if _, variadic := fl.Type.(*ast.Ellipsis); t.valueFuncs[fn] && !variadic && (t.namedTypeFuncs[fn] == nil || !t.isBox(t.info.TypeOf(fl.Type))) {
				// used as a function value: the parameter keeps Go's
				// mode, so the signature matches the func type (0029);
				// a variadic one still becomes GBC's ...T; a pointer
				// parameter of a function used only as one defined
				// function type is inferred (refineNamedSpecs, 0072 7f)
				continue
			}
			// a variadic parameter is a []T in Go; GBC's ...T is a view[T],
			// used when the body only reads it (nativeVariadic)
			for _, n := range fl.Names {
				if v, ok := t.info.Defs[n].(*types.Var); ok {
					params = append(params, v)
				}
			}
		}
	}
	for _, v := range params {
		if m, ok := t.initialMode(v); ok {
			t.modes[v] = m
		}
		if m, ok := t.pins[v]; ok {
			t.modes[v] = m // pinned (pins.go)
		}
	}
	t.multiArgCallees()
	for iter := 0; iter < 100; iter++ {
		changed := false
		for _, v := range params {
			cur, ok := t.modes[v]
			if _, pinned := t.pins[v]; !ok || pinned {
				continue
			}
			eff := t.effects(v)
			if t.idxWrites[v] {
				eff |= effMut // written through an index result (0025)
			}
			m := t.modeFor(v, eff)
			if f, forced := t.forcedMode(v); forced {
				// returned as a reference result (0025 decision 3): the
				// escape through the returns does not make it owned
				m = joinMode(t.modeFor(v, t.refParamEffects(v)), f)
			}
			if j := joinMode(cur, m); j != cur {
				t.modes[v] = j
				changed = true
			}
		}
		if t.unifyMethods() {
			changed = true
		}
		if !changed {
			break
		}
	}
	for v, m := range t.lifeParams {
		t.modes[v] = m // stored into a borrowing field (0025)
	}
	t.fuzzLitModes()      // f.Fuzz's literals (fuzz.go)
	t.parallelLitModes()  // parallel subtests (parallel.go)
	t.planNilable()       // nil-able receivers and parameters (nilrecv.go)
	t.refineNamedSpecs()  // shared pointer parameters of defined function types (namedfuncs.go)
	t.planNamedFuncLits() // literals of defined function types (namedfuncs.go)
	t.planLockedFuncs()   // literals stored in lock-guarded closure fields (lockedfuncs.go)
	t.planLockedFuncs()   // literals stored in lock-guarded closure fields (lockedfuncs.go)
	for v, m := range t.litModes {
		t.modes[v] = m // a literal passed as a library callback (callbacks.go)
	}
	for v, m := range t.pins {
		t.modes[v] = m // pinned, whatever unification or the uses ask (pins.go)
	}
	for v, m := range t.modes {
		if m != mOwned {
			t.borrowed[v] = m
		}
	}
	t.planLocals()
}

// initialMode is the optimistic starting mode of a parameter; ok is false
// for parameters the translator leaves unchanged (Copy types, channels,
// functions, rc types).
func (t *translator) initialMode(v *types.Var) (mode, bool) {
	ty := v.Type()
	if isCopy(ty) || t.rmVars[v] {
		return 0, false // a settable reflect.Value: a MutValue, moved or reborrowed (reflectmut.go)
	}
	switch u := ty.Underlying().(type) {
	case *types.Signature:
		if t.isReceiver(v) && t.namedFuncType(ty) {
			return mRef, true // a method of a defined function type (modeFor)
		}
		return 0, false
	case *types.Chan:
		return 0, false
	case *types.Slice:
		if t.isReceiver(v) {
			return mRef, true // see modeFor
		}
		return mView, true
	case *types.Pointer:
		if n, ok := u.Elem().(*types.Named); ok && t.rcTypes[n.Obj()] && (!t.isReceiver(v) || t.handleRecv(v)) {
			// an rc handle parameter is passed as a handle; a method's
			// receiver is a borrow of the cell's value, taken by the
			// caller through Borrow()/BorrowMut() (rc.go)
			return 0, false
		}
		return mRef, true
	}
	return mRef, true
}

// modeFor maps the effects of a parameter's uses to its GBC mode.
func (t *translator) modeFor(v *types.Var, e effect) mode {
	ty := v.Type()
	switch u := ty.Underlying().(type) {
	case *types.Slice:
		if t.isReceiver(v) {
			if t.returnsResize(v) {
				return mOwned // return z[:n]: consumed and resized (0066 decision 1)
			}
			// a value receiver of a named slice type: borrowed like
			// other value receivers (a view has none of the type's
			// methods); mut when it writes elements, which Go's copied
			// header shares with the caller (sort.Interface's Swap)
			if e&effMut != 0 {
				return mMut
			}
			return mRef
		}
		if e&(effEscape|effReassign|effLocal) != 0 {
			return mOwned
		}
		if e&effMut != 0 {
			return mMutView
		}
		return mView
	case *types.Map, *types.Interface:
		if _, isIface := u.(*types.Interface); isIface && e&effNil != 0 {
			return mOwned // a borrowed interface is never nil in GBC
		}
		if e&(effEscape|effReassign|effLocal) != 0 {
			return mOwned
		}
		if e&effMut != 0 {
			return mMut
		}
		return mRef
	case *types.Pointer:
		_ = u
		if t.isReceiver(v) {
			if e&(effMut|effLocal) != 0 {
				return mMut
			}
			return mRef
		}
		if e&(effEscape|effReassign) != 0 {
			return mOwned
		}
		if e&effNil != 0 && !t.neverNilParam(v) {
			if e&(effMut|effLocal) != 0 {
				return mMutBox
			}
			return mRefBox
		}
		if e&(effMut|effLocal) != 0 {
			return mMut
		}
		return mRef
	}
	if _, fn := ty.Underlying().(*types.Signature); fn && t.isReceiver(v) {
		// a method of a defined function type (an owning closure type,
		// 0063 decision 7): mut[F] when it calls the closure, which may
		// update its captures, ref[F] otherwise (0066 decision 6);
		// consumed (moved into it) when an owning closure the method
		// makes captures it (backoff's withEmptyData, 0072 decision 7e)
		if e&effEscape != 0 {
			return mOwned
		}
		if e&effMut != 0 {
			return mMut
		}
		return mRef
	}
	// strings, structs, arrays (value types)
	if t.isReceiver(v) {
		return mRef // a non-Copy value receiver: borrowed
	}
	if e&(effReassign|effLocal) != 0 {
		return mOwned
	}
	if e&effEscape != 0 && (!t.exactClone(ty) || e&effCapture != 0) {
		return mOwned
	}
	if e&effMut != 0 {
		return mMut
	}
	return mRef
}

func (t *translator) isReceiver(v *types.Var) bool {
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv != nil {
			for _, fl := range fd.Recv.List {
				for _, n := range fl.Names {
					if t.info.Defs[n] == v {
						return true
					}
				}
			}
		}
	}
	return false
}

// joinMode is the least mode allowing both a and b.
func joinMode(a, b mode) mode {
	if a == b {
		return a
	}
	if a == mOwned || b == mOwned {
		return mOwned
	}
	rank := func(m mode) int {
		switch m {
		case mRef, mView:
			return 0
		case mMut, mMutView, mRefBox:
			return 1
		case mMutBox:
			return 2
		}
		return 3
	}
	box := func(m mode) bool { return m == mRefBox || m == mMutBox }
	if box(a) || box(b) {
		if a == mMutBox || b == mMutBox || a == mMut || b == mMut {
			return mMutBox
		}
		return mRefBox
	}
	if rank(a) >= rank(b) {
		return a
	}
	return b
}

// effects unions the effects of every use of v.
func (t *translator) effects(v *types.Var) effect {
	var e effect
	for _, id := range t.uses[v] {
		e |= t.useEffect(id)
	}
	return e
}

// useEffect classifies one use of a variable by its context.
func (t *translator) useEffect(id *ast.Ident) effect { return t.placeEffect(id, id) }

// placeEffect classifies the use of a place expression (rooted at id).
func (t *translator) placeEffect(start ast.Expr, id *ast.Ident) effect {
	var n ast.Node = start
	proj, indirect := false, false
	if _, ok := t.typeOf(id).Underlying().(*types.Pointer); ok {
		// the variable itself is a pointer: writes through it are visible
		// to the caller
	}
	for {
		if ex, ok := n.(ast.Expr); ok && (t.fieldClones[ex] != nil || t.storeClones[ex]) {
			return effRead // copied into a //gbc:clone field (clonefields.go)
		}
		if ex, ok := n.(ast.Expr); ok && t.takes[ex] {
			// take(place) at a //gbc:take site writes the place
			// (takesites.go)
			if ex == ast.Expr(id) {
				return effLocal
			}
			return effMut
		}
		p := t.parent[n]
		switch p := p.(type) {
		case *ast.ParenExpr:
			n = p
			continue
		case *ast.SelectorExpr:
			if p.X == n {
				sel := t.info.Selections[p]
				if sel != nil && sel.Kind() == types.FieldVal {
					if fv, _ := sel.Obj().(*types.Var); t.guardedBy[fv] != nil {
						return effRead // guarded data: reached through a shared borrow of the mutex
					}
					if fv, _ := sel.Obj().(*types.Var); t.onceGroup[fv] != nil {
						if t.onceMutAccess(p) {
							return effMut // x.o.GetMut().f: an exclusive borrow of x (0072 decision 1d)
						}
						return effRead // set once by a Once's Do: through its group parameter or Get (oncefields.go)
					}
					if sel.Indirect() || isPointer(t.typeOf(p.X)) {
						indirect = true
					}
					proj = true
					n = p
					continue
				}
				if sel != nil && sel.Kind() == types.MethodVal {
					if call, ok := t.parent[p].(*ast.CallExpr); ok && unparen(call.Fun) == p {
						if fn, _ := sel.Obj().(*types.Func); fn != nil && t.consumesRecv(fn) && !proj && !isPointer(t.typeOf(p.X)) {
							// a consuming receiver moves (recvown.go); out of
							// a projection or through a pointer it moves out
							// of a place: repaired, or rejected by GBC
							return effEscape
						}
						if _, g := t.parent[call].(*ast.GoStmt); g && !proj && !isPointer(t.typeOf(p.X)) && t.goOwnsReceiver(p) {
							return effEscape // go (&v.M)(...) (ownmethodvalues.go)
						}
						if _, g := t.parent[call].(*ast.GoStmt); g && !proj && t.goHandleMethod(p) {
							return effEscape // go h.M(...) on an arc handle (countingwg.go)
						}
						if fn, _ := sel.Obj().(*types.Func); fn != nil && !proj && t.rcElem(t.typeOf(p.X)) != nil && t.handleMethod(fn) != "" {
							return effEscape // the handle passes to a handle method (M80 T4)
						}
						return t.inGo(id, t.methodEffect(p, sel, indirect || isPointer(t.typeOf(p.X))))
					}
					return effEscape
				}
			}
		case *ast.IndexExpr:
			if p.X == n {
				switch t.typeOf(p.X).Underlying().(type) {
				case *types.Slice, *types.Map, *types.Pointer:
					indirect = true
				}
				proj = true
				n = p
				continue
			}
			return effRead
		case *ast.StarExpr:
			if p.X == n {
				indirect = true
				proj = true
				n = p
				continue
			}
		case *ast.SliceExpr:
			if p.X == n {
				if _, ok := t.typeOf(p.X).Underlying().(*types.Basic); ok {
					return effRead // substring: a copy
				}
				if _, ok := t.typeOf(p.X).Underlying().(*types.Slice); ok {
					if !proj && t.resizes(p) {
						return effEscape // return s[:hi]: s moved and resized (0066 decision 1)
					}
					indirect = true
				}
				proj = true
				n = p
				continue
			}
			return effRead
		}
		break
	}
	return t.inGo(id, t.ctxEffect(n.(ast.Expr), proj, indirect))
}

// resizeReturn reports return s[:hi] (or s[0:hi]), the only result of
// a function returning s's type, where s's elements own nothing: GBC
// moves s and resizes it up to its capacity (0066 decision 1).
func (t *translator) resizeReturn(se *ast.SliceExpr) bool {
	ret, ok := t.parent[se].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 || se.Slice3 {
		return false
	}
	if se.Low != nil {
		if lit, ok := unparen(se.Low).(*ast.BasicLit); !ok || lit.Value != "0" {
			return false
		}
	}
	st, ok := t.typeOf(se.X).Underlying().(*types.Slice)
	if !ok || !ownsNothing(st.Elem()) {
		return false
	}
	return types.Identical(t.typeOf(se.X), t.typeOf(se))
}

// returnsResize reports a slice variable v returned as v[:hi] with
// resizeReturn (0066 decision 1): every returned re-slice of v has
// that shape, and v is a receiver (math/big's z.make(n)) or its
// capacity is used (a parameter only re-sliced stays a borrow, 0025).
func (t *translator) returnsResize(v *types.Var) bool {
	found, capUsed := false, false
	for _, id := range t.uses[v] {
		par := t.parent[ast.Node(id)]
		if call, ok := par.(*ast.CallExpr); ok && len(call.Args) == 1 {
			if f, ok := unparen(call.Fun).(*ast.Ident); ok && f.Name == "cap" {
				capUsed = true
			}
		}
		se, ok := par.(*ast.SliceExpr)
		if !ok || se.X != ast.Expr(id) {
			continue
		}
		if _, ret := t.parent[se].(*ast.ReturnStmt); !ret {
			continue
		}
		if !t.resizeReturn(se) {
			return false
		}
		found = true
	}
	return found && (capUsed || t.isReceiver(v))
}

// resizes reports return s[:hi] that moves and resizes s.
func (t *translator) resizes(se *ast.SliceExpr) bool {
	id, ok := unparen(se.X).(*ast.Ident)
	if !ok || !t.resizeReturn(se) {
		return false
	}
	v := t.varOf(id)
	return v != nil && t.returnsResize(v)
}

// ownsNothing reports an element type that owns nothing: numbers,
// bools, and structs and arrays of them (0066 decision 1).
func ownsNothing(ty types.Type) bool {
	switch u := ty.Underlying().(type) {
	case *types.Basic:
		return u.Info()&(types.IsNumeric|types.IsBoolean) != 0
	case *types.Array:
		return ownsNothing(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !ownsNothing(u.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

func isPointer(ty types.Type) bool {
	_, ok := ty.Underlying().(*types.Pointer)
	return ok
}

// inGo adds effEscape for uses inside a goroutine literal (go func(){...}()):
// the goroutine takes what it uses.
func (t *translator) inGo(id *ast.Ident, e effect) effect {
	for n := t.parent[ast.Node(id)]; n != nil; n = t.parent[n] {
		if fl, ok := n.(*ast.FuncLit); ok && t.ownsCaptureOf(fl, id) {
			// a value of a defined function type owns its closure,
			// which takes what it captures (0063 decision 7)
			return e | effEscape | effCapture
		}
		if fl, ok := n.(*ast.FuncLit); ok {
			if call, ok := t.parent[fl].(*ast.CallExpr); ok && call.Fun == fl {
				if _, ok := t.parent[call].(*ast.GoStmt); ok && !t.isWGGo(call) {
					return e | effEscape
				}
			}
		}
		if _, ok := n.(*ast.FuncDecl); ok {
			break
		}
	}
	if t.inParallelLit(id) {
		return e | effEscape // a parallel subtest owns its captures (parallel.go)
	}
	return e
}

func write(indirect bool) effect {
	if indirect {
		return effMut
	}
	return effLocal
}

// methodEffect is the effect of calling method sel on a receiver
// expression.
func (t *translator) methodEffect(se *ast.SelectorExpr, sel *types.Selection, indirect bool) effect {
	fn, _ := sel.Obj().(*types.Func)
	if fn == nil {
		return effRead
	}
	if t.recvMode(fn) == mMut {
		if isIfaceType(t.typeOf(se.X)) {
			return effMut
		}
		return write(indirect)
	}
	return effRead
}

// recvMode is the GBC receiver mode of a method.
func (t *translator) recvMode(fn *types.Func) mode {
	sig := fn.Type().(*types.Signature)
	if sig.Recv() == nil {
		return mOwned
	}
	if _, ok := sig.Recv().Type().Underlying().(*types.Interface); ok {
		if t.ifaceMut[fn] {
			return mMut
		}
		if fn.Pkg() != nil && !t.localPkgs[fn.Pkg()] {
			if s := stdSigFor(qualifiedName(fn)); s != nil {
				return s.recv // a standard-library interface (Close(mut))
			}
		}
		return mRef
	}
	if fd := t.funcs[fn]; fd != nil {
		if fd.Recv != nil && len(fd.Recv.List[0].Names) > 0 {
			if v, ok := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var); ok {
				if m, ok := t.modes[v]; ok {
					return m
				}
			}
		}
		if _, ok := sig.Recv().Type().(*types.Pointer); ok {
			return mRef // unnamed receiver: no uses
		}
		return mOwned
	}
	if s := stdSigFor(qualifiedName(fn)); s != nil {
		return s.recv
	}
	if fn.Pkg() != nil && (fn.Pkg().Path() == "sync" || fn.Pkg().Path() == "sync/atomic") {
		return mRef // shared operations
	}
	return mRef
}

// ctxEffect classifies the use of expression n (a place rooted at the
// variable) by its parent.
func (t *translator) ctxEffect(n ast.Expr, proj, indirect bool) effect {
	escape := func() effect {
		if isCopy(t.typeOf(n)) {
			return effRead
		}
		if proj {
			return effRead // moved out of a projection: repaired by clone or rejected
		}
		return effEscape
	}
	switch p := t.parent[n].(type) {
	case *ast.AssignStmt:
		if dr := t.declRefOf(n); dr != nil {
			// s = x[i:j], s declared without a value (declrefs.go)
			if m, ok := t.declRefMode(dr); ok {
				if (m == mMut || m == mMutView) && !proj {
					return effMut // big = a: writes through big write *a
				}
				if m == mMutView {
					return write(indirect)
				}
				return effRead
			}
			return escape()
		}
		if p.Tok == token.DEFINE && proj && len(p.Rhs) == 1 && p.Rhs[0] == n {
			if id, ok := p.Lhs[0].(*ast.Ident); ok {
				if v, _ := t.info.Defs[id].(*types.Var); v != nil && !isCopy(v.Type()) && t.mutBorrows(v) {
					return effMut // v := mut(x.f): mutations through v mutate x
				}
			}
		}
		if e, ok := t.subSliceEffect(p, n, proj); ok {
			return e // lo, hi := v[:i], v[i:] and rest := out (splits.go)
		}
		for i, l := range p.Lhs {
			if l == n {
				if proj {
					return write(indirect)
				}
				if _, isSlice := t.typeOf(n).Underlying().(*types.Slice); isSlice && len(p.Rhs) == len(p.Lhs) {
					if se, ok := unparen(p.Rhs[i]).(*ast.SliceExpr); ok && p.Tok == token.ASSIGN && t.srcOf(se.X) == t.srcOf(n) {
						return effRead // m = m[a:b]: a view can be narrowed in place
					}
					if p.Tok == token.ASSIGN && t.derivedSub(p.Rhs[i], t.varOf(n.(ast.Expr)), 0) {
						return effRead // v = rest, rest a sub-slice of v: narrowed too
					}
				}
				if _, isSlice := t.typeOf(n).Underlying().(*types.Slice); isSlice && len(p.Rhs) == 1 && len(p.Lhs) > 1 && t.resultOfOwnArg(p, i) {
					return effRead // h, v = f(v): a view of v narrowed (0072 decision 8)
				}
				return effReassign
			}
		}
		return escape()
	case *ast.IncDecStmt:
		if proj {
			return write(indirect)
		}
		return effReassign
	case *ast.ValueSpec, *ast.ReturnStmt:
		return escape()
	case *ast.CompositeLit:
		if t.mutFieldStore(n) {
			return effMut // the field writes through n's elements or pointee
		}
		return escape()
	case *ast.KeyValueExpr:
		if p.Value == n {
			if _, ok := t.parent[p].(*ast.CompositeLit); ok {
				if t.mutFieldStore(n) {
					return effMut
				}
				return escape()
			}
		}
		return effRead
	case *ast.SendStmt:
		if p.Value == n {
			return escape()
		}
		return effRead
	case *ast.CallExpr:
		if unparen(p.Fun) == n {
			if t.fnPtrRooted(n) {
				return effRead // a function pointer of a package-level variable (fnptrglobals.go)
			}
			if proj || t.namedFuncType(t.typeOf(n)) {
				// calling a closure stored in a field, or an owning
				// closure of a defined function type (0063 decision 7),
				// needs exclusive access
				return effMut
			}
			if _, g := t.parent[p].(*ast.GoStmt); g {
				// go f(...): the goroutine takes the closure, which
				// becomes owning (0044 decision 5)
				return effEscape
			}
			return effRead
		}
		return t.argEffect(p, n, escape, indirect)
	case *ast.UnaryExpr:
		if p.Op == token.AND {
			return t.addrEffect(p, indirect)
		}
		return effRead
	case *ast.RangeStmt:
		if p.X == n {
			// mutating the element variable mutates the ranged slice
			if id, ok := p.Value.(*ast.Ident); ok && p.Tok == token.DEFINE {
				if _, isMap := t.typeOf(p.X).Underlying().(*types.Map); !isMap {
					if v, _ := t.info.Defs[id].(*types.Var); v != nil && !isCopy(v.Type()) && t.mutBorrows(v) {
						return effMut
					}
				}
			}
			return effRead
		}
		return effReassign
	case *ast.TypeAssertExpr:
		// a type switch with "case nil" tests the interface for nil
		var sw ast.Node = t.parent[p]
		if _, ok := sw.(*ast.AssignStmt); ok {
			sw = t.parent[sw]
		} else if _, ok := sw.(*ast.ExprStmt); ok {
			sw = t.parent[sw]
		}
		if ts, ok := sw.(*ast.TypeSwitchStmt); ok {
			e := effRead
			for _, c := range ts.Body.List {
				cc := c.(*ast.CaseClause)
				for _, x := range cc.List {
					if isNilExpr(t, x) {
						e |= effNil
					}
				}
				// a case binding of a pointer or interface type written
				// through (v.f = ..., a mutating method) writes through
				// the subject: GBC binds it from a mut[any] only
				if v, _ := t.info.Implicits[cc].(*types.Var); v != nil && t.writesThroughBinding(v) {
					e |= effMut
				}
			}
			return e
		}
		return effRead
	case *ast.BinaryExpr:
		if p.Op == token.EQL || p.Op == token.NEQ {
			if isNilExpr(t, p.X) || isNilExpr(t, p.Y) {
				if proj && t.rcElem(t.typeOf(n)) != nil {
					return effRead // a handle field tested for nil, not the variable (M80 T4)
				}
				return effRead | effNil
			}
		}
		return effRead
	}
	return effRead
}

// writesThroughBinding reports whether a type switch's case variable v
// of a pointer or interface type is written through (a value-typed
// binding is Go's copy, which planTypeSwitch handles).
func (t *translator) writesThroughBinding(v *types.Var) bool {
	switch v.Type().Underlying().(type) {
	case *types.Pointer, *types.Interface:
	default:
		return false
	}
	if t.inMut == nil {
		t.inMut = map[*types.Var]bool{}
	}
	if t.inMut[v] {
		return false // recursion guard
	}
	t.inMut[v] = true
	defer delete(t.inMut, v)
	return t.effects(v)&effMut != 0
}

func isNilExpr(t *translator, e ast.Expr) bool {
	id, ok := unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	_, isNil := t.info.Uses[id].(*types.Nil)
	return isNil
}

// addrEffect: &place — what the pointer is used for.
func (t *translator) addrEffect(u *ast.UnaryExpr, indirect bool) effect {
	switch p := t.parent[u].(type) {
	case *ast.CallExpr:
		if unparen(p.Fun) == ast.Expr(u) {
			return effRead
		}
		ms := t.argModes(p)
		i := argIndex(p, u)
		if ms != nil && i >= 0 && i < len(ms) {
			switch ms[i] {
			case mRef, mRefBox, mView:
				return effRead
			case mOwned:
				return effEscape
			}
		}
	case *ast.AssignStmt, *ast.ValueSpec:
		if dr := t.declRefOf(u); dr != nil {
			// q = &x, q declared without a value (declrefs.go)
			if m, ok := t.declRefMode(dr); ok {
				if m == mMut {
					return write(indirect)
				}
				return effRead
			}
			return effEscape
		}
		// p := &x: depends on how the pointer is used
		if v := t.definedBy(u); v != nil {
			e := t.effects(v)
			if e&(effEscape|effReassign) != 0 {
				return effEscape
			}
			if e&(effMut|effLocal) != 0 {
				return write(indirect)
			}
			return effRead
		}
	}
	return write(indirect)
}

// definedBy returns the variable initialized by expression e in
// "v := e" / "var v = e".
func (t *translator) definedBy(e ast.Expr) *types.Var {
	switch p := t.parent[e].(type) {
	case *ast.AssignStmt:
		if p.Tok == token.DEFINE && len(p.Lhs) == len(p.Rhs) {
			for i, r := range p.Rhs {
				if r == e {
					if id, ok := p.Lhs[i].(*ast.Ident); ok {
						v, _ := t.info.Defs[id].(*types.Var)
						return v
					}
				}
			}
		}
	case *ast.ValueSpec:
		for i, r := range p.Values {
			if r == e && i < len(p.Names) {
				v, _ := t.info.Defs[p.Names[i]].(*types.Var)
				return v
			}
		}
	}
	return nil
}

func argIndex(call *ast.CallExpr, e ast.Expr) int {
	for i, a := range call.Args {
		if a == e {
			return i
		}
	}
	return -1
}

// argEffect: the variable (or a projection of it) is argument n of call.
func (t *translator) argEffect(call *ast.CallExpr, n ast.Expr, escape func() effect, indirect bool) effect {
	if _, ok := t.parent[call].(*ast.GoStmt); ok && !t.isWGGo(call) {
		return escape()
	}
	i := argIndex(call, n)
	if b, ok := t.builtinName(call); ok {
		switch b {
		case "len", "cap", "print", "println", "min", "max", "close", "new", "make", "complex", "real", "imag":
			return effRead
		case "append":
			if i == 0 {
				if _, ok := t.parent[call].(*ast.AssignStmt); ok {
					return escape()
				}
				return escape()
			}
			if call.Ellipsis.IsValid() && i == len(call.Args)-1 {
				return effRead
			}
			return escape()
		case "copy":
			if i == 0 {
				return effMut
			}
			return effRead
		case "delete", "clear":
			return effMut
		case "panic":
			return escape()
		}
		return effRead
	}
	if tv, ok := t.info.Types[call.Fun]; ok && tv.IsType() {
		// conversion: same-representation conversions of non-Copy
		// values move
		if ptrConv(tv.Type, t.typeOf(n)) {
			// (*T)(p) of a borrowed pointer lends p (lendconv.go): the
			// conversion's uses are p's, through the pointer
			if id, ok := unparen(n).(*ast.Ident); ok && t.lendShape(call) {
				if e := t.placeEffect(call, id); e&(effEscape|effReassign) == 0 {
					return e
				}
			}
			return escape()
		}
		if types.Identical(t.typeOf(n).Underlying(), tv.Type.Underlying()) {
			if t.lendShape(call) {
				// a conversion that only lends (lendconv.go): the use
				// of the conversion is the use of n
				if e := t.ctxEffect(call, false, indirect); e&(effEscape|effReassign) == 0 {
					return e
				}
			}
			return escape()
		}
		return effRead
	}
	if t.lentFuncArg(call, n) {
		return effRead // a closure lent to a func(...) parameter (lentfuncs.go)
	}
	if fn := t.calleeFunc(call); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" {
		if strings.HasPrefix(fn.Name(), "Fprint") && i == 0 {
			if t.writerIsMut(t.typeOf(n)) {
				return effMut
			}
		}
		return effRead
	}
	ms := t.argModes(call)
	if ms == nil || i < 0 {
		return escape()
	}
	if i >= len(ms) {
		return escape()
	}
	switch ms[i] {
	case mRef, mView, mRefBox:
		return effRead
	case mMut, mMutView, mMutBox:
		if indirect || isPointer(t.typeOf(n)) {
			return effMut
		}
		switch t.typeOf(n).Underlying().(type) {
		case *types.Slice, *types.Map, *types.Interface:
			return effMut
		}
		return effLocal
	}
	return escape()
}

func (t *translator) builtinName(call *ast.CallExpr) (string, bool) {
	if id, ok := unparen(call.Fun).(*ast.Ident); ok {
		if b, ok := t.info.Uses[id].(*types.Builtin); ok {
			return b.Name(), true
		}
	}
	return "", false
}

// writerIsMut reports whether the Write method of the writer type has a
// mutating receiver in GBC (bufio.Writer, strings.Builder).
func (t *translator) writerIsMut(ty types.Type) bool {
	ms := types.NewMethodSet(ty)
	for i := 0; i < ms.Len(); i++ {
		if fn, ok := ms.At(i).Obj().(*types.Func); ok && fn.Name() == "Write" {
			return t.recvMode(fn) == mMut
		}
	}
	return false
}

// argModes returns the GBC modes of the arguments of a call, or nil when
// unknown (calls of function values).
func (t *translator) argModes(call *ast.CallExpr) []mode {
	if id, ok := unparen(call.Fun).(*ast.Ident); ok {
		if b, ok := t.info.Uses[id].(*types.Builtin); ok && b.Name() == "clear" {
			if len(call.Args) == 1 {
				if _, sub := unparen(call.Args[0]).(*ast.SliceExpr); sub {
					return []mode{mMutView} // clear(mut(s[a:b]))
				}
			}
			return []mode{mMut} // clear(mut(m)) (0033 decision 5)
		}
		if b, ok := t.info.Uses[id].(*types.Builtin); ok && b.Name() == "copy" && len(call.Args) == 2 {
			if _, sub := unparen(call.Args[0]).(*ast.SliceExpr); sub {
				// copy(mut(s[a:b]), src): a sub-slice destination is a
				// shared view unless borrowed mutably
				return []mode{mMutView, mView}
			}
		}
	}
	if len(call.Args) == 2 {
		if lit, ok := unparen(call.Args[1]).(*ast.FuncLit); ok && t.parallelRuns[lit] == call {
			// T.RunOwned(name string, f *func(mut[T])) (parallel.go):
			// owned, as the closure may capture what the name uses
			return []mode{mOwned, mOwned}
		}
	}
	fn := t.calleeFunc(call)
	if fn == nil {
		if ms := t.lockedCallModes(call); ms != nil {
			return ms // a lock-guarded closure field (lockedfuncs.go)
		}
		if ms := t.specArgModes(call); ms != nil {
			return ms // a parameter with a func spec (0048)
		}
		return t.litArgModes(call)
	}
	if fd := t.funcs[fn]; fd != nil {
		var ms []mode
		for _, fl := range fd.Type.Params.List {
			names := fl.Names
			if len(names) == 0 {
				ms = append(ms, mOwned)
				continue
			}
			for _, nm := range names {
				v, _ := t.info.Defs[nm].(*types.Var)
				if m, ok := t.modes[v]; ok {
					ms = append(ms, m)
				} else {
					ms = append(ms, mOwned)
				}
			}
		}
		return ms
	}
	if fn.Pkg() == nil {
		return nil
	}
	name := qualifiedName(fn)
	switch recv, m := t.reflMethod(call); {
	case t.rmValueOf[call]:
		name = "reflect.MutValueOf" // a Value that is set (reflectmut.go)
	case t.rmOwnArg[call]:
		return []mode{mOwned} // Set(reflect.ValueOf(x)): GBC's Set(x) takes x
	case recv != nil && t.reflMutExpr(recv):
		name = "reflect.MutValue." + m
	}
	if s := stdSigFor(name); s != nil {
		return s.params
	}
	elemCopy := true
	if len(call.Args) > 0 {
		if sl, ok := t.typeOf(call.Args[0]).Underlying().(*types.Slice); ok {
			elemCopy = isCopy(sl.Elem())
		}
	}
	if ms := builtinSig(name, len(call.Args), elemCopy); ms != nil {
		return ms
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		if _, ok := sig.Recv().Type().Underlying().(*types.Interface); ok {
			return t.ifaceParamModes(fn)
		}
	}
	return nil
}

// ifaceParamModes: the parameter modes of an interface method are those
// of its implementations in the package (unified by unifyMethods).
func (t *translator) ifaceParamModes(m *types.Func) []mode {
	ms := t.implParamModes(m)
	if pins := t.ifacePins[m]; len(pins) > 0 {
		n := m.Type().(*types.Signature).Params().Len()
		for len(ms) < n {
			ms = append(ms, mOwned)
		}
		for k, pm := range pins {
			ms[k] = pm
		}
	}
	return ms
}

// implParamModes: the parameter modes of the first implementation of m.
func (t *translator) implParamModes(m *types.Func) []mode {
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fn.Name() != m.Name() || fd.Recv == nil {
			continue
		}
		recv := fn.Type().(*types.Signature).Recv().Type()
		it, _ := m.Type().(*types.Signature).Recv().Type().Underlying().(*types.Interface)
		if it == nil || !(types.Implements(recv, it) || types.Implements(types.NewPointer(recv), it)) {
			continue
		}
		var call ast.CallExpr
		_ = call
		var ms []mode
		for _, fl := range fd.Type.Params.List {
			for _, nm := range fl.Names {
				v, _ := t.info.Defs[nm].(*types.Var)
				if mm, ok := t.modes[v]; ok {
					ms = append(ms, mm)
				} else {
					ms = append(ms, mOwned)
				}
			}
		}
		return ms
	}
	return nil
}

// unifyMethods makes the implementations of each interface method agree
// on parameter modes, marks interface methods mutating when an
// implementation in the interface's package mutates (another package's
// is reported instead unless the method is marked //gbc:mut,
// ifacemut.go), and forces io.Reader/io.Writer shapes.
func (t *translator) unifyMethods() bool {
	changed := false
	type impl struct {
		fn     *types.Func
		params []*types.Var
	}
	byIface := map[*types.Func][]impl{}
	var ifaces []*types.Func
	declIface := map[*types.Func]string{} // the interface declaring each method
	type named struct {
		scope *types.Scope
		name  string
	}
	var tnames []named
	for _, p := range t.pkgs {
		for _, name := range p.Scope().Names() {
			tnames = append(tnames, named{p.Scope(), name})
		}
	}
	for _, nm := range tnames {
		tn, ok := nm.scope.Lookup(nm.name).(*types.TypeName)
		if !ok {
			continue
		}
		it, ok := tn.Type().Underlying().(*types.Interface)
		if !ok {
			continue
		}
		for i := 0; i < it.NumExplicitMethods(); i++ {
			declIface[it.ExplicitMethod(i)] = tn.Name()
		}
		for i := 0; i < it.NumMethods(); i++ {
			m := it.Method(i)
			ifaces = append(ifaces, m)
			for _, fn := range t.funcList {
				fd := t.funcs[fn]
				if fn.Name() != m.Name() || fd.Recv == nil {
					continue
				}
				recv := fn.Type().(*types.Signature).Recv().Type()
				base := recv
				if p, ok := recv.(*types.Pointer); ok {
					base = p.Elem()
				}
				if !types.Implements(base, it) && !types.Implements(types.NewPointer(base), it) {
					continue
				}
				byIface[m] = append(byIface[m], impl{fn: fn, params: t.paramVars(fd)})
			}
		}
	}
	t.foreignMuts = nil
	t.foreignParams = nil
	seen := map[*types.Func]bool{}
	for _, m := range ifaces {
		impls := byIface[m]
		if seen[m] {
			continue // reached again through an embedding interface
		}
		seen[m] = true
		mut := false
		for _, im := range impls {
			if t.recvMode(im.fn) != mMut {
				continue
			}
			if im.fn.Pkg() == m.Pkg() || t.ifaceMut[m] || !t.localPkgs[m.Pkg()] {
				// inferred in the interface's package, or marked; a
				// library interface embedded here keeps the inference
				mut = true
			} else {
				t.foreignMuts = append(t.foreignMuts, foreignMut{fn: im.fn, m: m, iface: declIface[m]})
			}
		}
		if mut && !t.ifaceMut[m] {
			t.ifaceMut[m] = true
			changed = true
		}
		// M49 rule 1 (human, 2026-12-04): the parameter modes of a
		// method of a module interface are joined from the
		// implementations in its own package only (Go's owned modes
		// when it has none); another package's implementation is pinned
		// to them, and GBC's check reports a body that needs more
		home := func(fn *types.Func) bool { return !t.localPkgs[m.Pkg()] || fn.Pkg() == m.Pkg() }
		n := m.Type().(*types.Signature).Params().Len()
		for k := 0; k < n; k++ {
			var j mode = -1
			pm, ifacePinned := t.ifacePins[m][k]
			for _, im := range impls {
				if k < len(im.params) && home(im.fn) {
					if mm, ok := t.modes[im.params[k]]; ok {
						if j < 0 {
							j = mm
						} else {
							j = joinMode(j, mm)
						}
					}
				}
			}
			for _, im := range impls {
				if k >= len(im.params) {
					continue
				}
				v := im.params[k]
				mm, ok := t.modes[v]
				if !ok {
					continue
				}
				want := j
				if ifacePinned {
					want = pm
				}
				if !home(im.fn) && !t.importsPkg(im.fn.Pkg(), m.Pkg()) {
					// the implementation's package does not import the
					// interface's: its analysis cannot see the interface,
					// so its modes stay its own; a mismatch is an error
					// where a value is converted (ifacemut.go)
					if want < 0 {
						want = mOwned
					}
					t.foreignParams = append(t.foreignParams, foreignParam{fn: im.fn, m: m, iface: declIface[m], v: v, want: want, unseen: true})
					continue
				}
				if !home(im.fn) || ifacePinned {
					if want < 0 {
						want = mOwned
					}
					if !home(im.fn) {
						t.foreignParams = append(t.foreignParams, foreignParam{fn: im.fn, m: m, iface: declIface[m], v: v, want: want})
					}
					if p, pinned := t.pins[v]; !pinned || p != want {
						t.pins[v] = want
						changed = true
					}
				}
				if want >= 0 && mm != want {
					t.modes[v] = want
					changed = true
				}
			}
		}
	}
	// io.Reader / io.Writer implementations
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv == nil {
			continue
		}
		ps := t.paramVars(fd)
		sig := fn.Type().(*types.Signature)
		// (an unnamed parameter has no variable, and so no mode)
		if len(ps) == 1 && ps[0] != nil && sig.Results().Len() == 2 && types.Identical(ps[0].Type(), types.NewSlice(types.Typ[types.Byte])) {
			want := mOwned
			switch fn.Name() {
			case "Read":
				want = mMutView
			case "Write":
				want = mView
			default:
				continue
			}
			if m, ok := t.modes[ps[0]]; ok && m != want && m != mOwned {
				t.modes[ps[0]] = want
				changed = true
			}
		}
		// container/heap.Interface implementations: Push owns its
		// element (heap's //gbc:param x=own; M70)
		if fn.Name() == "Push" && len(ps) == 1 && ps[0] != nil && implementsHeap(fn) {
			if p, ok := t.pins[ps[0]]; !ok || p != mOwned {
				t.pins[ps[0]] = mOwned
				t.modes[ps[0]] = mOwned
				changed = true
			}
		}
		// database/sql/driver implementations take the parameter modes
		// the interfaces pin (strings and contexts borrowed, argument
		// lists owned, Next's dest a mutable view; M80 T4)
		if sig := sqlDriverImplSig(fn); sig != nil && len(sig.params) == len(ps) {
			for k, v := range ps {
				if v == nil {
					continue
				}
				if _, ok := t.modes[v]; !ok {
					continue // passed by value
				}
				want := sig.params[k]
				if p, ok := t.pins[v]; !ok || p != want {
					t.pins[v] = want
					t.modes[v] = want
					changed = true
				}
			}
		}
		// http.Handler implementations: ServeHTTP borrows the writer and
		// the request mutably (0050 decision 5, M34)
		if fn.Name() == "ServeHTTP" && len(ps) == 2 && ps[0] != nil && ps[1] != nil && isHTTPHandlerParams(ps[0].Type(), ps[1].Type()) {
			for _, v := range ps {
				if p, ok := t.pins[v]; !ok || p != mMut {
					t.pins[v] = mMut
					t.modes[v] = mMut
					changed = true
				}
			}
		}
	}
	return changed
}

// sqlDriverImplSig returns the GBC signature of the method of a
// database/sql/driver or log/slog interface that method fn implements (its receiver
// type implements the interface, which fn's package imports), or nil.
func sqlDriverImplSig(fn *types.Func) *stdSig {
	if fn.Pkg() == nil {
		return nil
	}
	if s := sqlScannerImplSig(fn); s != nil {
		return s
	}
	for _, p := range fn.Pkg().Imports() {
		// log/slog: Handler implementations (M99 T11, 0078 decision 6:
		// Handle owns its Record, WithAttrs its attributes)
		if p.Path() != "database/sql/driver" && p.Path() != "log/slog" {
			continue
		}
		recv := fn.Type().(*types.Signature).Recv().Type()
		if ptr, ok := recv.(*types.Pointer); ok {
			recv = ptr.Elem()
		}
		for _, name := range p.Scope().Names() { // sorted
			tn, ok := p.Scope().Lookup(name).(*types.TypeName)
			if !ok {
				continue
			}
			it, ok := tn.Type().Underlying().(*types.Interface)
			if !ok {
				continue
			}
			declared := false
			for i := 0; i < it.NumExplicitMethods(); i++ {
				declared = declared || it.ExplicitMethod(i).Name() == fn.Name()
			}
			if !declared || !(types.Implements(recv, it) || types.Implements(types.NewPointer(recv), it)) {
				continue
			}
			if s := stdSigFor(p.Path() + "." + name + "." + fn.Name()); s != nil {
				return s
			}
		}
	}
	return nil
}

// sqlScannerImplSig returns the GBC signature of database/sql's
// Scanner.Scan for a method Scan(src any) error of a package that
// imports database/sql or database/sql/driver (a Scan destination type,
// oklog/ulid's ULID; M80 T5): its src is borrowed for the call (0076
// decision 4), so the method implements GBC's Scanner.
func sqlScannerImplSig(fn *types.Func) *stdSig {
	sig := fn.Type().(*types.Signature)
	if fn.Name() != "Scan" || sig.Recv() == nil || sig.Variadic() || sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return nil
	}
	if !isEmptyIfaceType(sig.Params().At(0).Type()) || sig.Results().At(0).Type().String() != "error" {
		return nil
	}
	for _, p := range fn.Pkg().Imports() {
		if p.Path() == "database/sql" || p.Path() == "database/sql/driver" {
			return stdSigFor("database/sql.Scanner.Scan")
		}
	}
	return nil
}

// implementsHeap reports whether method fn's receiver type implements
// container/heap.Interface, imported by fn's package.
func implementsHeap(fn *types.Func) bool {
	if fn.Pkg() == nil {
		return false
	}
	for _, p := range fn.Pkg().Imports() {
		if p.Path() != "container/heap" {
			continue
		}
		tn, ok := p.Scope().Lookup("Interface").(*types.TypeName)
		if !ok {
			return false
		}
		it, ok := tn.Type().Underlying().(*types.Interface)
		if !ok {
			return false
		}
		recv := fn.Type().(*types.Signature).Recv().Type()
		if ptr, ok := recv.(*types.Pointer); ok {
			recv = ptr.Elem()
		}
		return types.Implements(recv, it) || types.Implements(types.NewPointer(recv), it)
	}
	return false
}

// isHTTPHandlerParams reports whether w and r are http.ResponseWriter
// and *http.Request.
func isHTTPHandlerParams(w, r types.Type) bool {
	isNamed := func(ty types.Type, name string) bool {
		n, ok := ty.(*types.Named)
		return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "net/http" && n.Obj().Name() == name
	}
	p, ok := r.(*types.Pointer)
	return isNamed(w, "ResponseWriter") && ok && isNamed(p.Elem(), "Request")
}

// importsPkg reports whether package a imports b, directly or not.
func (t *translator) importsPkg(a, b *types.Package) bool {
	seen := map[*types.Package]bool{}
	var walk func(*types.Package) bool
	walk = func(p *types.Package) bool {
		if p == b {
			return true
		}
		if seen[p] {
			return false
		}
		seen[p] = true
		for _, q := range p.Imports() {
			if walk(q) {
				return true
			}
		}
		return false
	}
	return a != nil && walk(a)
}

func (t *translator) paramVars(fd *ast.FuncDecl) []*types.Var {
	var out []*types.Var
	for _, fl := range fd.Type.Params.List {
		for _, nm := range fl.Names {
			v, _ := t.info.Defs[nm].(*types.Var)
			out = append(out, v)
		}
		if len(fl.Names) == 0 {
			out = append(out, nil)
		}
	}
	return out
}

// planLocals decides range loops, address-of locals and comparators.
func (t *translator) planLocals() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.RangeStmt:
				t.planRange(n)
			case *ast.UnaryExpr:
				if _, lit := unparen(n.X).(*ast.CompositeLit); n.Op == token.AND && !lit {
					if v := t.definedBy(n); v != nil {
						e := t.effects(v)
						if e&(effMut|effLocal) != 0 {
							t.addrMut[n] = true
							t.borrowed[v] = mMut
						} else if e&(effEscape|effReassign) == 0 {
							t.borrowed[v] = mRef
						}
					}
				}
			case *ast.CallExpr:
				t.planComparator(n)
			case *ast.AssignStmt:
				t.planLocalBorrow(n)
				t.planAssertOK(n)
			case *ast.TypeSwitchStmt:
				t.planTypeSwitch(n)
			}
			return true
		})
	}
	t.declRefModes()
}

// planAssertOK makes v of v, ok := x.(T) (T a Copy type, not an
// interface or a pointer) a borrowed variable: GBC's assertion lends the
// dynamic value (ref[T], 0005), so its uses read *v (genUse), as Go's
// copy would.
func (t *translator) planAssertOK(as *ast.AssignStmt) {
	if as.Tok != token.DEFINE || len(as.Lhs) != 2 || len(as.Rhs) != 1 {
		return
	}
	ta, ok := unparen(as.Rhs[0]).(*ast.TypeAssertExpr)
	if !ok || ta.Type == nil {
		return
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok || isBlank(id) {
		return
	}
	v, _ := t.info.Defs[id].(*types.Var)
	if v == nil || !isCopy(v.Type()) || isIfaceType(v.Type()) {
		return
	}
	if _, ptr := v.Type().Underlying().(*types.Pointer); ptr {
		return
	}
	if t.effects(v)&(effMut|effReassign) != 0 {
		return
	}
	t.borrowed[v] = mRef
}

// planTypeSwitch makes the variable of switch v := x.(type) in a case
// with one type (not a pointer) a borrowed variable:
// GBC binds it as ref[T]/mut[T] (0005), so a Copy value is read through
// it (*v) and a slice is ranged as *v (genUse), as Go's copy would be.
// A case whose variable is assigned, or a Copy one mutated, keeps Go's
// form (GBC then reports it).
func (t *translator) planTypeSwitch(ts *ast.TypeSwitchStmt) {
	for _, st := range ts.Body.List {
		cc := st.(*ast.CaseClause)
		if len(cc.List) != 1 || isNilExpr(t, cc.List[0]) {
			continue
		}
		v, _ := t.info.Implicits[cc].(*types.Var)
		if v == nil {
			continue
		}
		if isIfaceType(v.Type()) {
			// case image.RGBA64Image: GBC binds an interface reference
			// (ref[J]/mut[J], 0005) as for a borrowed interface
			// parameter, so it is passed on as it is, not borrowed again
			// (M82 T2: draw's src0 lent to an interface parameter)
			if e := t.effects(v); e&effReassign == 0 {
				if e&effMut != 0 {
					t.borrowed[v] = mMut
				} else {
					t.borrowed[v] = mRef
				}
			}
			continue
		}
		if _, ptr := v.Type().Underlying().(*types.Pointer); ptr {
			continue
		}
		e := t.effects(v)
		if e&effReassign != 0 || (isCopy(v.Type()) && e&effMut != 0) {
			continue
		}
		t.borrowed[v] = mRef
	}
}

// mutBorrows reports whether a local initialized from (or ranging over)
// an element is only used in place and mutates through it.
func (t *translator) mutBorrows(v *types.Var) bool {
	if t.inMut == nil {
		t.inMut = map[*types.Var]bool{} // planMutexes runs before infer
	}
	if t.inMut[v] {
		return false // recursion guard
	}
	t.inMut[v] = true
	defer delete(t.inMut, v)
	e := t.effects(v)
	return e&effMut != 0 && e&(effEscape|effReassign|effLocal) == 0
}

// planLocalBorrow: "v := xs[i]" / "v := m[k]" / "v := x.f" of a
// non-Copy value used only in place becomes a borrow (&xs[i], or
// mut(xs[i]) when v mutates through it). Exactly cloneable values are
// left to the clone repair (a clone never conflicts with later uses of
// the container).
func (t *translator) planLocalBorrow(as *ast.AssignStmt) {
	if as.Tok != token.DEFINE || len(as.Rhs) != 1 || len(as.Lhs) > 2 {
		return
	}
	for _, s := range t.takeSites {
		if s.from <= as.Pos() && as.Pos() < s.to {
			return // //gbc:take: the value moves out (takesites.go)
		}
	}
	if t.moveSite(as.Rhs[0].Pos()) {
		return // //gbc:move asserts a move: never a silent borrow (GBC reports a move out of the container)
	}
	rhs := unparen(as.Rhs[0])
	commaOk := len(as.Lhs) == 2
	if ta, ok := rhs.(*ast.TypeAssertExpr); ok {
		t.planAssertBorrow(as, ta)
		return
	}
	switch x := rhs.(type) {
	case *ast.IndexExpr:
		switch t.typeOf(x.X).Underlying().(type) {
		case *types.Map:
		case *types.Slice, *types.Array, *types.Pointer:
			if commaOk {
				return
			}
		default:
			return
		}
	case *ast.SelectorExpr:
		if sel := t.info.Selections[x]; sel == nil || sel.Kind() != types.FieldVal || commaOk {
			return
		}
		if _, ms := t.lockedFuncField(x); ms != nil {
			return // a lock-guarded closure field moves out (lockedfuncs.go)
		}
	default:
		return
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	v, _ := t.info.Defs[id].(*types.Var)
	if v == nil || isCopy(v.Type()) || t.exactClone(v.Type()) {
		return
	}
	e := t.effects(v)
	if e&(effEscape|effReassign|effLocal) != 0 {
		return
	}
	if e&effMut != 0 {
		if commaOk {
			return
		}
		t.localBorrows[as] = true
		t.borrowed[v] = t.elemBorrow(v, mMut)
		return
	}
	t.localBorrows[as] = false
	t.borrowed[v] = t.elemBorrow(v, mRef)
}

// planAssertBorrow: v, ok := a.(T) where a is a borrowed interface
// (ref[any] in GBC) makes v a borrow of a's dynamic value, ref[T] (0063
// decision 3): v is then a borrowed variable, dereferenced where Go
// uses it as a value and passed on as is where a parameter borrows it.
// A v that is reassigned or whose address is taken stays as GBC types
// it (GBC reports the conflict).
func (t *translator) planAssertBorrow(as *ast.AssignStmt, ta *ast.TypeAssertExpr) {
	if ta.Type == nil {
		return // a type switch
	}
	x, ok := unparen(ta.X).(*ast.Ident)
	if !ok {
		return
	}
	xm, ok := t.borrowMode(t.varOf(x))
	if !ok || !isIfaceType(t.typeOf(x)) || (xm != mRef && xm != mMut) {
		return
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok || id.Name == "_" {
		return
	}
	v, _ := t.info.Defs[id].(*types.Var)
	if v == nil || isIfaceType(v.Type()) || t.isBox(v.Type()) {
		return
	}
	if e := t.effects(v); e&(effReassign|effLocal|effMut) != 0 && xm == mRef {
		return
	}
	for _, u := range t.uses[v] {
		if t.isAddrOf(u) {
			return
		}
	}
	t.borrowed[v] = xm
}

// elemBorrow is the mode of a local bound to an element or field in
// place (planLocalBorrow, planRange): a Go *T element is a box, so the
// local is a borrow of the box (ref[*T], mut[*T]), which a call passes
// to a *T parameter as &**v (M41 T4: walking a []*T tree).
func (t *translator) elemBorrow(v *types.Var, m mode) mode {
	if !t.isBox(v.Type()) {
		return m
	}
	if m == mMut {
		return mMutBox
	}
	return mRefBox
}

func (t *translator) planRange(r *ast.RangeStmt) {
	if r.Tok != token.DEFINE {
		return
	}
	if t.planIterRange(r) {
		return
	}
	if _, isMap := t.typeOf(r.X).Underlying().(*types.Map); isMap {
		// GBC binds non-Copy map keys (and values) as ref[...]
		if kid, ok := r.Key.(*ast.Ident); ok && !isBlank(kid) {
			if kv, _ := t.info.Defs[kid].(*types.Var); kv != nil && !isCopy(kv.Type()) {
				t.borrowed[kv] = mRef
			}
		}
	}
	if r.Value == nil || isBlank(r.Value) {
		return
	}
	id, ok := r.Value.(*ast.Ident)
	if !ok {
		return
	}
	v, _ := t.info.Defs[id].(*types.Var)
	if v == nil || isCopy(v.Type()) {
		return
	}
	e := t.effects(v)
	switch xt := t.typeOf(r.X).Underlying().(type) {
	case *types.Map:
		t.borrowed[v] = mRef
		if e&(effEscape|effReassign|effLocal|effMut) != 0 {
			if ok, _ := t.cloneOK(r.Pos()); t.exactClone(v.Type()) || ok {
				t.ranges[r] = &rangePlan{elem: v, clone: true}
				delete(t.borrowed, v)
			}
		}
		_ = xt
		return
	case *types.Slice, *types.Array, *types.Pointer:
	default:
		return
	}
	plan := &rangePlan{elem: v}
	if e&(effEscape|effReassign|effLocal) != 0 {
		ok, warn := t.cloneOK(r.Pos())
		if !t.exactClone(v.Type()) && !ok {
			return // left as is: GBC reports the copy
		}
		if !t.exactClone(v.Type()) && warn {
			t.warnf(r.Value.Pos(), "-clone: %s is a copy of the element (Go copies the element; mutations of the copy's shared parts differ)", v.Name())
		}
		plan.clone = true
	} else if e&effMut != 0 {
		t.borrowed[v] = t.elemBorrow(v, mMut)
		plan.mut = true
	} else {
		t.borrowed[v] = t.elemBorrow(v, mRef)
	}
	if r.Key == nil || isBlank(r.Key) {
		plan.idx = t.freshName(r, "i")
	}
	t.ranges[r] = plan
}

// freshName returns a name not used anywhere in the package and not
// handed out before; the name is remembered per (node, base) so it stays
// the same across repair rounds.
func (t *translator) freshName(n ast.Node, base string) string {
	key := freshKey{n, base}
	if name, ok := t.freshNames[key]; ok && n != nil {
		return name
	}
	for i := 1; ; i++ {
		name := "_" + base
		if i > 1 {
			name = fmt.Sprintf("_%s%d", base, i)
		}
		// taken per package: a whole-program translation names a
		// package's temporaries as its bottom-up translation does
		// (TestBottomUp), whatever other packages use
		taken := name
		if n != nil {
			if fi := t.fileIndex(n.Pos()); fi >= 0 {
				taken = fmt.Sprintf("%d/%s", t.pkgOfFile[fi], name)
			}
		}
		if !t.declared(name) && !t.usedName(name) && !t.freshTaken[taken] {
			t.freshTaken[taken] = true
			t.freshNames[key] = name
			return name
		}
	}
}

type freshKey struct {
	n    ast.Node
	base string
}

func (t *translator) usedName(name string) bool {
	for id := range t.info.Defs {
		if id.Name == name {
			return true
		}
	}
	for id := range t.info.Uses {
		if id.Name == name {
			return true
		}
	}
	return false
}

// planComparator recognizes sort.Slice(x, func(i, j int) bool {...}).
func (t *translator) planComparator(call *ast.CallExpr) {
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "sort" {
		return
	}
	switch fn.Name() {
	case "Slice", "SliceStable", "SliceIsSorted":
	default:
		return
	}
	if len(call.Args) != 2 {
		return
	}
	lit, ok := call.Args[1].(*ast.FuncLit)
	if !ok || len(lit.Type.Params.List) == 0 {
		return
	}
	var vars []*types.Var
	for _, fl := range lit.Type.Params.List {
		for _, nm := range fl.Names {
			v, _ := t.info.Defs[nm].(*types.Var)
			vars = append(vars, v)
		}
	}
	if len(vars) != 2 || vars[0] == nil || vars[1] == nil {
		return
	}
	sl, ok := t.typeOf(call.Args[0]).Underlying().(*types.Slice)
	if !ok {
		return
	}
	p := &cmpPlan{slice: t.srcOf(call.Args[0]), i: vars[0], j: vars[1], elem: sl.Elem(), params: lit.Type.Params}
	p.a, p.b = t.freshName(lit, "a"), t.freshName(lit, "b")
	for _, v := range []*types.Var{p.i, p.j} {
		for _, id := range t.uses[v] {
			ix, ok := t.parent[id].(*ast.IndexExpr)
			if !ok || ix.Index != ast.Expr(id) || t.srcOf(ix.X) != p.slice {
				p.bad = id.Pos()
			}
		}
	}
	t.cmpRefs[lit] = p
}

// multiArgCallees makes the parameters of a function called as f(g()),
// with g returning several results, owned: the results are temporaries of
// the call, so the call site cannot borrow them
// (docs/design/0024-go-compat-gaps.md); and of a function started with
// go f(...) (not wg.Go): the goroutine owns its arguments.
func (t *translator) multiArgCallees() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			// go f(x): the goroutine owns its arguments, so f's
			// parameters stay owned (a borrow could not outlive the
			// spawning function)
			_, spawned := t.parent[call].(*ast.GoStmt)
			spawned = spawned && !t.isWGGo(call)
			if !spawned {
				if len(call.Args) != 1 {
					return true
				}
				if _, multi := t.info.TypeOf(call.Args[0]).(*types.Tuple); !multi {
					return true
				}
			}
			fn := t.calleeFunc(call)
			if fn == nil {
				return true
			}
			sig := fn.Type().(*types.Signature)
			ps := sig.Params()
			for i := 0; i < ps.Len(); i++ {
				if !spawned && sig.Variadic() && i == ps.Len()-1 {
					break // a native ...T takes the results itself (0019)
				}
				if _, ok := t.modes[ps.At(i)]; ok {
					t.modes[ps.At(i)] = mOwned
				}
			}
			return true
		})
	}
}

// unprintable rejects printing values that GBC formats differently from
// Go: a translation must never run with different output. Go's fmt does
// not call methods on values reached through unexported struct fields
// and prints a time.Time there as its internal fields (with a pointer),
// where GBC calls its String method (since M39,
// docs/design/0035-time-timers-context.md).
func (t *translator) unprintable() {
	// hasTime reports whether ty holds a time.Time inside an unexported
	// field (hidden: the path so far went through one).
	var hasTime func(ty types.Type, hidden bool, seen map[types.Type]bool) bool
	hasTime = func(ty types.Type, hidden bool, seen map[types.Type]bool) bool {
		if seen[ty] {
			return false
		}
		seen[ty] = true
		defer delete(seen, ty)
		if n, ok := ty.(*types.Named); ok {
			if o := n.Obj(); o.Pkg() != nil && o.Pkg().Path() == "time" && o.Name() == "Time" {
				return hidden
			}
			if _, ok := n.Underlying().(*types.Interface); ok {
				return false
			}
			if !hidden {
				if m, _, _ := types.LookupFieldOrMethod(n, true, n.Obj().Pkg(), "String"); m != nil {
					if _, ok := m.(*types.Func); ok {
						return false // the program's own String decides
					}
				}
			}
			return hasTime(n.Underlying(), hidden, seen)
		}
		switch ty := ty.(type) {
		case *types.Pointer:
			return hasTime(ty.Elem(), hidden, seen)
		case *types.Slice:
			return hasTime(ty.Elem(), hidden, seen)
		case *types.Array:
			return hasTime(ty.Elem(), hidden, seen)
		case *types.Map:
			return hasTime(ty.Key(), hidden, seen) || hasTime(ty.Elem(), hidden, seen)
		case *types.Struct:
			for i := 0; i < ty.NumFields(); i++ {
				if hasTime(ty.Field(i).Type(), hidden || !ty.Field(i).Exported(), seen) {
					return true
				}
			}
		}
		return false
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			fn, ok := t.info.Uses[sel.Sel].(*types.Func)
			if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "fmt" {
				return true
			}
			args := call.Args
			switch fn.Name() {
			case "Print", "Println", "Sprint", "Sprintln":
			case "Printf", "Sprintf", "Errorf", "Fprint", "Fprintln":
				args = args[min(1, len(args)):]
			case "Fprintf":
				args = args[min(2, len(args)):]
			default:
				return true
			}
			for _, a := range args {
				if ty := t.typeOf(a); ty != nil && hasTime(ty, false, map[types.Type]bool{}) {
					t.errorf(a.Pos(), "printing a time.Time in an unexported struct field: Go prints its internal fields there, GBC its String form")
				}
			}
			return true
		})
	}
}

// lentIterElem: for a range over a library iterator that lends its
// elements in GBC (slices.All/Values/Backward, maps.Values/All;
// docs/design/0014-stdlib.md "Library iterators"), the loop variable
// bound to the element.
func (t *translator) lentIterElem(r *ast.RangeStmt) ast.Expr {
	call, ok := unparen(r.X).(*ast.CallExpr)
	if !ok {
		return nil
	}
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil {
		return nil
	}
	switch qualifiedName(fn) {
	case "slices.Values", "maps.Values":
		return r.Key
	case "slices.All", "slices.Backward", "maps.All":
		return r.Value
	}
	return nil
}

// planIterRange: the element variable of a lending iterator is a ref[T]
// when T is not Copy; a body that keeps, moves or mutates it gets an
// exact clone (Go's variable is a copy).
func (t *translator) planIterRange(r *ast.RangeStmt) bool {
	x := t.lentIterElem(r)
	if x == nil {
		return false
	}
	id, ok := x.(*ast.Ident)
	if !ok || isBlank(id) {
		return true
	}
	v, _ := t.info.Defs[id].(*types.Var)
	if v == nil || isCopy(v.Type()) {
		return true
	}
	if e := t.effects(v); e&(effEscape|effReassign|effLocal|effMut) != 0 {
		if !t.exactClone(v.Type()) {
			ok, warn := t.cloneOK(id.Pos())
			if !ok {
				return true // left as is: GBC reports the move
			}
			if warn {
				t.warnf(id.Pos(), "-clone: %s is a copy of the element (Go copies the element; mutations of the copy's shared parts differ)", v.Name())
			}
		}
		t.ranges[r] = &rangePlan{elem: v, iter: id}
		return true
	}
	t.borrowed[v] = mRef
	return true
}

// mutFieldStore reports whether n is stored into a mutview or mut field
// of a borrowing struct literal (S{f: p[a:b]}): the field writes through
// n, so n's variable is borrowed mutably (0052 decision 4a: a field
// written through at one construction is a mutview at every one).
func (t *translator) mutFieldStore(n ast.Expr) bool {
	if t.borrowStructs == nil {
		return false
	}
	var cl *ast.CompositeLit
	switch p := t.parent[n].(type) {
	case *ast.KeyValueExpr:
		cl, _ = t.parent[p].(*ast.CompositeLit)
	case *ast.CompositeLit:
		cl = p
	}
	if cl == nil {
		return false
	}
	nt, ok := t.typeOf(cl).(*types.Named)
	if !ok {
		return false
	}
	bs := t.borrowStructs[nt.Obj()]
	if bs == nil {
		return false
	}
	m := bs.fields[t.storeField(n, bs)]
	return m == mMutView || m == mMut
}

// resultOfOwnArg reports "..., v, ... = f(..., v, ...)" (one call, Lhs[i]
// the variable v) where f's result i borrows from the parameter v is
// passed for (refresults.go): v narrowed to a view of itself (0072
// decision 8, tlog's "th, hashes = subTreeHash(lo, hi, hashes)").
func (t *translator) resultOfOwnArg(as *ast.AssignStmt, i int) bool {
	call, ok := unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := t.calleeFunc(call)
	if fn == nil {
		return false
	}
	rf := t.refFuncs[fn]
	if rf == nil || rf.narrowed {
		return false
	}
	if _, ok := rf.results[i]; !ok {
		return false
	}
	sig := fn.Type().(*types.Signature)
	if sig.Results().Len() != len(as.Lhs) || sig.Variadic() {
		return false
	}
	v := t.varOf(as.Lhs[i])
	if v == nil {
		return false
	}
	for j, a := range call.Args {
		if j < sig.Params().Len() && t.varOf(a) == v && rf.sources[sig.Params().At(j)] {
			if id, ok := unparen(a).(*ast.Ident); ok && t.info.Uses[id] == types.Object(v) {
				return true
			}
		}
	}
	return false
}
