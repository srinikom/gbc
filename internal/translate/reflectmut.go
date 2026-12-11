package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Go's reflect.Value used to set (docs/design/0057-reflect-mutvalue.md
// decision 9; M64 T2). GBC's Value is a read-only shared borrow; writes
// go through the affine MutValue, made from a mutable borrow. Values are
// grouped by data flow: a variable and what initializes or is assigned
// to it, a parameter and the arguments of every call, through
// navigation (Elem, Field, FieldByName, Index, reflect.Indirect) back to
// a root. A group with a setter is mutable: its variables become
// reflect.MutValue, its reflect.ValueOf(p) roots reflect.MutValueOf(p)
// with p lent mutably, navigation on a variable used again reborrows it,
// and the setters' arguments become the owned values GBC's setters take.
// Other shapes in a mutable group are reported, never translated into
// something weaker.

// reflSetters are the Value methods that write.
var reflSetters = map[string]bool{
	"Set": true, "SetInt": true, "SetUint": true, "SetFloat": true, "SetBool": true,
	"SetString": true, "SetBytes": true, "SetZero": true, "SetLen": true, "SetCap": true,
	"SetMapIndex": true,
}

// reflNav are the Value methods whose result is a place inside the
// receiver's value.
var reflNav = map[string]bool{"Elem": true, "Field": true, "FieldByName": true, "Index": true}

// reflMakers are reflect's constructors: GBC returns an owned any, which
// GBC's Set takes directly.
var reflMakers = map[string]bool{"New": true, "Zero": true, "MakeSlice": true, "MakeMap": true, "MakeMapWithSize": true}

// isReflectValue reports whether ty is reflect.Value.
func isReflectValue(ty types.Type) bool {
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "reflect" && n.Obj().Name() == "Value"
}

// reflMethod returns the receiver and name of a call of a reflect.Value
// method (nil if call is not one).
func (t *translator) reflMethod(call *ast.CallExpr) (ast.Expr, string) {
	sel, ok := unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || !isReflectValue(t.typeOf(sel.X)) {
		return nil, ""
	}
	if _, ok := t.info.Selections[sel]; !ok {
		return nil, ""
	}
	return sel.X, sel.Sel.Name
}

// reflFunc returns the name of the package-level reflect function call
// calls ("" if it is not one).
func (t *translator) reflFunc(call *ast.CallExpr) string {
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "reflect" {
		return ""
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		return ""
	}
	return fn.Name()
}

// planReflectMut computes the mutable groups (t.rmVars, t.rmValueOf)
// and the setter rewrites (t.rmArgs), reporting the shapes it cannot
// translate.
func (t *translator) planReflectMut() {
	t.rmVars = map[*types.Var]bool{}
	t.rmValueOf = map[*ast.CallExpr]bool{}
	t.rmArgs = map[*ast.CallExpr]bool{}
	t.rmOwnArg = map[*ast.CallExpr]bool{}
	t.resetReflBuild()
	parent := map[any]any{}
	var order []any // nodes in source order (deterministic reports)
	var find func(k any) any
	find = func(k any) any {
		p, ok := parent[k]
		if !ok {
			parent[k] = k
			order = append(order, k)
			return k
		}
		if p == k {
			return k
		}
		r := find(p)
		parent[k] = r
		return r
	}
	union := func(a, b any) {
		if a == nil || b == nil {
			return
		}
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[ra] = rb
		}
	}
	// root is the group node of a Value expression: a variable, a call
	// that makes a Value (reflect.ValueOf, a constructor, another
	// function), a local function's results; nil for other shapes
	// (fields, elements, ...).
	var root func(e ast.Expr) any
	root = func(e ast.Expr) any {
		switch e := unparen(e).(type) {
		case *ast.Ident:
			if v, ok := t.info.Uses[e].(*types.Var); ok && isReflectValue(v.Type()) {
				return v
			}
		case *ast.CallExpr:
			if recv, name := t.reflMethod(e); recv != nil {
				if reflNav[name] {
					return root(recv)
				}
				return e
			}
			if t.reflFunc(e) == "Indirect" && len(e.Args) == 1 {
				return root(e.Args[0])
			}
			if fn := t.calleeFunc(e); fn != nil && t.funcs[fn] != nil {
				return fn
			}
			return e
		}
		return nil
	}
	type seed struct {
		pos  token.Pos
		node any
	}
	var seeds []seed
	var stored []any // stored Values (Set and SetMapIndex arguments)
	var curFn []*types.Func
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				fn, _ := t.info.Defs[n.Name].(*types.Func)
				curFn = append(curFn[:0], fn)
			case *ast.AssignStmt:
				if t.reflSelfAppend(n) {
					// x = reflect.Append(x, e): in place on a built
					// x (0075 decision 6), checked below
					t.rb.selfApp[n] = true
					return true
				}
				if len(n.Lhs) == len(n.Rhs) {
					for i, l := range n.Lhs {
						id, ok := l.(*ast.Ident)
						if !ok {
							continue
						}
						v, _ := t.info.Defs[id].(*types.Var)
						if v == nil {
							v, _ = t.info.Uses[id].(*types.Var)
						}
						if v != nil && isReflectValue(v.Type()) {
							union(v, root(n.Rhs[i]))
						}
					}
				}
			case *ast.ValueSpec:
				if len(n.Names) == len(n.Values) {
					for i, id := range n.Names {
						if v, ok := t.info.Defs[id].(*types.Var); ok && isReflectValue(v.Type()) {
							union(v, root(n.Values[i]))
						}
					}
				}
			case *ast.ReturnStmt:
				if len(curFn) > 0 && curFn[0] != nil {
					for _, r := range n.Results {
						if isReflectValue(t.typeOf(r)) {
							union(curFn[0], root(r))
						}
					}
				}
			case *ast.CallExpr:
				if fn := t.calleeFunc(n); fn != nil {
					if fd := t.funcs[fn]; fd != nil {
						i := 0
						for _, fl := range fd.Type.Params.List {
							for _, nm := range fl.Names {
								if i < len(n.Args) {
									if v, ok := t.info.Defs[nm].(*types.Var); ok && isReflectValue(v.Type()) {
										union(v, root(n.Args[i]))
									}
								}
								i++
							}
							if len(fl.Names) == 0 {
								i++
							}
						}
					}
				}
				if recv, name := t.reflMethod(n); recv != nil && (name == "Set" || name == "SetMapIndex") {
					// a stored Value: its group is settable if a
					// constructor built it (decided below)
					for _, a := range n.Args {
						if t.reflValueOfArg(a) == nil && t.reflMakerArg(a) == nil && !t.reflZeroArg(a) && t.reflCallOf(a, "Append") == nil && !t.reflNilValue(a) {
							// a parameter's Value is not built here
							// (0075 decision 7: today's reports)
							if r := root(a); r != nil && !t.reflParam(r) {
								find(r)
								stored = append(stored, r)
							}
						}
					}
				}
				if recv, name := t.reflMethod(n); recv != nil && reflSetters[name] {
					r := root(recv)
					if r == nil {
						t.errorf(n.Pos(), "reflect.Value.%s on a Value stored in a field, element or map: GBC's settable reflect.MutValue is a borrow and lives only in variables and parameters (docs/design/0057-reflect-mutvalue.md)", name)
						return true
					}
					find(r)
					seeds = append(seeds, seed{n.Pos(), r})
				}
			}
			return true
		})
	}
	reported := map[*ast.CallExpr]bool{} // constructors reported here
	mutRoots := map[any]bool{}
	for _, s := range seeds {
		mutRoots[find(s.node)] = true
	}
	built := map[any]bool{} // groups holding a constructor's result
	for _, k := range order {
		if c, ok := k.(*ast.CallExpr); ok && reflMakers[t.reflFunc(c)] {
			built[find(k)] = true
		}
	}
	for _, r := range stored {
		if built[find(r)] {
			mutRoots[find(r)] = true
		}
	}
	// functions whose Value result is set: helpers returning a MutValue
	// (0075 decision 2 (B)) or reported
	mutFn := func(fn *types.Func) bool { return mutRoots[find(fn)] }
	for _, k := range order {
		if fn, ok := k.(*types.Func); ok && mutFn(fn) {
			t.planReflHelper(fn, mutFn)
		}
	}
	t.planReflInPlace(func(v *types.Var) bool { return mutRoots[find(v)] })
	for _, k := range order {
		if !mutRoots[find(k)] {
			continue
		}
		switch k := k.(type) {
		case *types.Var:
			t.rmVars[k] = true
		case *ast.CallExpr:
			switch name := t.reflFunc(k); {
			case name == "ValueOf" && len(k.Args) == 1:
				if !t.reflPointerArg(k.Args[0]) {
					t.errorf(k.Pos(), "reflect.ValueOf of a non-pointer is set: Go's reflect cannot set it either; pass a pointer")
					continue
				}
				t.rmValueOf[k] = true
			case reflMakers[name] && t.rb.ipCtor[k] != nil:
				reported[k] = true // in place or new: reflinplace.go
			case reflMakers[name]:
				// an owned anchor (0075 decisions 1 and 8)
				reported[k] = true
				if t.reflAnchorable(k, name) {
					t.rb.anchor[k] = true
				}
			default:
				t.errorf(k.Pos(), "a reflect.Value made by this call is set: GBC's reflect.MutValue is made only by reflect.ValueOf of a pointer (docs/design/0057-reflect-mutvalue.md)")
			}
		}
	}
	t.planVarAnchors()
	for as := range t.rb.selfApp {
		if v := t.varOf(as.Lhs[0]); t.rb.varAnchor[v] == nil && t.rb.inPlace[v] == nil {
			delete(t.rb.selfApp, as) // not built here: reported below
		}
	}
	t.planReflSetArgs(reported)
}

// reflPointerArg reports whether ValueOf's argument can be lent mutably:
// a pointer, or an interface (holding one).
func (t *translator) reflPointerArg(a ast.Expr) bool {
	switch t.typeOf(a).Underlying().(type) {
	case *types.Pointer, *types.Interface:
		return true
	}
	return false
}

// reflMutExpr reports whether the Value expression e belongs to a
// mutable group.
func (t *translator) reflMutExpr(e ast.Expr) bool {
	switch e := unparen(e).(type) {
	case *ast.Ident:
		v, _ := t.info.Uses[e].(*types.Var)
		return v != nil && t.rmVars[v]
	case *ast.CallExpr:
		if recv, name := t.reflMethod(e); recv != nil && reflNav[name] {
			return t.reflMutExpr(recv)
		}
		if t.reflFunc(e) == "Indirect" && len(e.Args) == 1 {
			return t.reflMutExpr(e.Args[0])
		}
		return t.rmValueOf[e] || t.rb.anchor[e]
	}
	return false
}

// planReflSetArgs checks the arguments of the setters of mutable groups
// (t.rmArgs: the setter calls whose arguments genReflectMut rewrites)
// and reports reflect constructors and Append used where GBC's owned
// results do not fit.
func (t *translator) planReflSetArgs(reported map[*ast.CallExpr]bool) {
	ok := map[*ast.CallExpr]bool{} // constructor/Append calls in a supported place or reported
	for c := range reported {
		ok[c] = true
	}
	stores := map[ast.Expr]*ast.CallExpr{}
	for as := range t.rb.selfApp {
		c := t.reflCallOf(as.Rhs[0], "Append")
		ok[c] = true
		switch a := unparen(c.Args[1]); {
		case t.reflValueOfArg(a) != nil:
			t.rmOwnArg[a.(*ast.CallExpr)] = true
		case t.reflZeroArg(a):
			ok[a.(*ast.CallExpr)] = true
		default:
			t.errorf(a.Pos(), "reflect.Append of a Value other than reflect.ValueOf(x) or reflect.Zero(t) to a value built by reflect: GBC appends an owned value in place (docs/design/0075-reflect-build-then-store.md decision 6)")
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, isCall := n.(*ast.CallExpr)
			if !isCall {
				return true
			}
			recv, name := t.reflMethod(call)
			if recv == nil {
				return true
			}
			if name == "Interface" && len(call.Args) == 0 {
				// reflect.New(t).Interface(): the owned any itself
				// (0075 decision 4)
				if c, isC := unparen(recv).(*ast.CallExpr); isC && reflMakers[t.reflFunc(c)] && !t.rb.anchor[c] {
					ok[c] = true
					t.rb.ifaceOwn[c] = call
				}
				return true
			}
			if !t.reflMutExpr(recv) || t.rb.ipStore[call] != nil {
				return true // in place or new: emitted by genReflInPlace
			}
			if reflSetters[name] && t.reflNotAddressable(call, recv, name) {
				return true
			}
			switch name {
			case "Set":
				if len(call.Args) != 1 {
					return true
				}
				a := unparen(call.Args[0])
				switch {
				case t.reflValueOfArg(a) != nil:
					t.rmOwnArg[a.(*ast.CallExpr)] = true
				case t.reflMakerArg(a) != nil:
					ok[t.reflMakerArg(a)] = true
				case t.reflZeroArg(a):
					ok[unparen(a).(*ast.CallExpr)] = true
				case t.reflAppendArg(recv, a) != nil:
					ok[unparen(a).(*ast.CallExpr)] = true
					t.rmOwnArg[unparen(unparen(a).(*ast.CallExpr).Args[1]).(*ast.CallExpr)] = true
				case t.reflAnchorOf(a) != nil:
					// a value built here: moved out (0075 decision 1 (B))
					if t.reflAnchorOf(a) == t.reflAnchorOf(recv) {
						t.errorf(a.Pos(), "reflect.Value.Set of a value built by reflect into itself: GBC cannot move a value into a place inside it (docs/design/0075-reflect-build-then-store.md)")
						return true
					}
					t.rb.take[a] = true
					stores[a] = call
				case t.reflCallOf(a, "Append") != nil:
					ok[t.reflCallOf(a, "Append")] = true
					t.errorf(a.Pos(), "reflect.Append of a Value other than the one set, or of several values: GBC's Append appends one value to the Value it is called on; write v.Set(reflect.Append(v, reflect.ValueOf(x)))")
					return true
				case t.reflMutExpr(a):
					t.errorf(a.Pos(), "reflect.Value.Set from a Value that is also set: GBC's MutValue cannot be read while another one borrows its target; set from a value (reflect.ValueOf(x)) instead")
					return true
				default:
					// GBC's SetFrom copies the value deeply (0057
					// decision 6): exact only for values without
					// slices, maps or pointers, which a Value's static
					// type does not tell
					ok, warn := t.cloneOK(call.Pos())
					if !ok {
						t.errorf(a.Pos(), "reflect.Value.Set from another Value: Go shares the slices, maps and pointers it holds, GBC's SetFrom copies them (allow the copy with //gbc:clone or -clone, or set from reflect.ValueOf(x))")
						return true
					}
					if warn {
						t.warnf(call.Pos(), "-clone: the value set here is copied (Go shares its slices, maps and pointers; the copies differ if either is modified afterwards)")
					}
				}
				t.rmArgs[call] = true
			case "SetMapIndex":
				if len(call.Args) != 2 {
					return true
				}
				for _, a := range call.Args {
					switch {
					case t.reflValueOfArg(a) != nil:
						t.rmOwnArg[unparen(a).(*ast.CallExpr)] = true
					case t.reflNilValue(a):
					case t.reflMakerArg(a) != nil:
						ok[t.reflMakerArg(a)] = true
					case t.reflAnchorOf(a) != nil:
						if t.reflAnchorOf(a) == t.reflAnchorOf(recv) {
							t.errorf(a.Pos(), "reflect.Value.SetMapIndex of a value built by reflect into itself: GBC cannot move a value into a place inside it (docs/design/0075-reflect-build-then-store.md)")
							return true
						}
						t.rb.take[a] = true
						stores[a] = call
					default:
						t.errorf(a.Pos(), "reflect.Value.SetMapIndex argument: GBC's SetMapIndex takes owned values; pass reflect.ValueOf(x), reflect.Value{}, a reflect constructor or a value built by one in this function")
						return true
					}
				}
				t.rmArgs[call] = true
			}
			return true
		})
	}
	for c := range t.rb.anchor {
		ok[c] = true
	}
	t.planReflStoreUses(stores)
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if call, isCall := n.(*ast.CallExpr); isCall && !ok[call] {
				if name := t.reflFunc(call); reflMakers[name] || name == "Append" {
					t.errorf(call.Pos(), "reflect.%s outside reflect.Value.Set: GBC's reflect.%s returns an owned any (docs/design/0057-reflect-mutvalue.md decision 7); use it as the argument of a settable Value's Set (Append: v.Set(reflect.Append(v, reflect.ValueOf(x))))", name, name)
				}
			}
			return true
		})
	}
}

// reflValueOfArg returns x of a reflect.ValueOf(x) argument, or nil.
func (t *translator) reflValueOfArg(a ast.Expr) ast.Expr {
	if c, ok := unparen(a).(*ast.CallExpr); ok && t.reflFunc(c) == "ValueOf" && len(c.Args) == 1 && !t.rmValueOf[c] {
		return c.Args[0]
	}
	return nil
}

// reflMakerArg returns the constructor call of an argument
// reflect.New(t), reflect.New(t).Elem(), reflect.MakeSlice(...), ...
// (not Zero: Set(reflect.Zero(t)) is SetZero), or nil.
func (t *translator) reflMakerArg(a ast.Expr) *ast.CallExpr {
	c, ok := unparen(a).(*ast.CallExpr)
	if !ok {
		return nil
	}
	if recv, name := t.reflMethod(c); recv != nil && name == "Elem" && len(c.Args) == 0 {
		if in, ok := unparen(recv).(*ast.CallExpr); ok && t.reflFunc(in) == "New" {
			return in
		}
		return nil
	}
	if name := t.reflFunc(c); reflMakers[name] && name != "Zero" {
		return c
	}
	return nil
}

// reflZeroArg reports whether a is reflect.Zero(t).
func (t *translator) reflZeroArg(a ast.Expr) bool {
	c, ok := unparen(a).(*ast.CallExpr)
	return ok && t.reflFunc(c) == "Zero"
}

// reflNilValue reports whether a is reflect.Value{} (Go's zero Value).
func (t *translator) reflNilValue(a ast.Expr) bool {
	cl, ok := unparen(a).(*ast.CompositeLit)
	return ok && len(cl.Elts) == 0 && isReflectValue(t.typeOf(cl))
}

// reflAppendArg returns x of an argument reflect.Append(recv,
// reflect.ValueOf(x)) appending to the setter's own receiver (the same
// variable, or the same navigation without side effects), or nil.
func (t *translator) reflAppendArg(recv, a ast.Expr) ast.Expr {
	c, ok := unparen(a).(*ast.CallExpr)
	if !ok || t.reflFunc(c) != "Append" || len(c.Args) != 2 || c.Ellipsis.IsValid() {
		return nil
	}
	if !t.reflPureNav(recv) || t.srcOf(unparen(recv)) != t.srcOf(unparen(c.Args[0])) {
		return nil
	}
	return t.reflValueOfArg(c.Args[1])
}

// reflPureNav reports whether e is a variable or navigation from one
// whose arguments are constants or variables: evaluating it twice gives
// the same place.
func (t *translator) reflPureNav(e ast.Expr) bool {
	switch e := unparen(e).(type) {
	case *ast.Ident:
		_, ok := t.info.Uses[e].(*types.Var)
		return ok
	case *ast.CallExpr:
		recv, name := t.reflMethod(e)
		if recv == nil || !reflNav[name] {
			return false
		}
		for _, a := range e.Args {
			switch a := unparen(a).(type) {
			case *ast.BasicLit:
			case *ast.Ident:
				if _, ok := t.info.Uses[a].(*types.Var); !ok && t.info.Types[a].Value == nil {
					return false
				}
			default:
				return false
			}
		}
		return t.reflPureNav(recv)
	}
	return false
}

// genReflectMut writes file f's rewrites for the mutable groups.
func (t *translator) genReflectMut(f *ast.File) {
	t.genReflBuild(f)
	t.genReflHelpers(f)
	t.genReflInPlace(f)
	if len(t.rmVars) == 0 && len(t.rmValueOf) == 0 {
		return
	}
	var calls []*ast.CallExpr
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			t.reflRetype(n.Type, n.Names, nil)
		case *ast.ValueSpec:
			if n.Type != nil {
				t.reflRetype(n.Type, n.Names, n)
			}
		case *ast.CallExpr:
			calls = append(calls, n)
		}
		return true
	})
	sort.SliceStable(calls, func(i, j int) bool { return calls[i].Pos() < calls[j].Pos() })
	// text the rewrites delete gets no edits: the receiver repeated as
	// Append's first argument (Set(Append(v, ValueOf(x))) is Append(x)),
	// Zero's argument (Set(Zero(t)) is SetZero())
	var dropped []ast.Expr
	for _, call := range calls {
		recv, name := t.reflMethod(call)
		if recv == nil || name != "Set" || !t.rmArgs[call] {
			continue
		}
		switch a := call.Args[0]; {
		case t.reflZeroArg(a):
			dropped = append(dropped, a) // Set(Zero(t)) is SetZero()
		case t.reflAppendArg(recv, a) != nil:
			dropped = append(dropped, unparen(a).(*ast.CallExpr).Args[0])
		}
	}
	inDropped := func(n ast.Node) bool {
		for _, d := range dropped {
			if d.Pos() <= n.Pos() && n.End() <= d.End() {
				return true
			}
		}
		return false
	}
	for _, call := range calls {
		if inDropped(call) {
			continue
		}
		if t.rmValueOf[call] {
			t.replaceNode(unparen(call.Fun).(*ast.SelectorExpr).Sel, "MutValueOf")
			continue
		}
		if t.reflFunc(call) == "Indirect" && len(call.Args) == 1 && t.reflMutExpr(call.Args[0]) {
			t.replaceNode(unparen(call.Fun).(*ast.SelectorExpr).Sel, "IndirectMut")
			t.reflReborrow(call.Args[0], call)
			continue
		}
		if fn := t.calleeFunc(call); fn != nil && t.funcs[fn] != nil {
			for _, a := range call.Args {
				t.reflReborrow(a, call)
			}
		}
		recv, name := t.reflMethod(call)
		if recv == nil || !t.reflMutExpr(recv) {
			continue
		}
		if reflNav[name] {
			t.reflReborrow(recv, call)
		}
		if t.rmArgs[call] {
			t.reflSetArgs(call, recv, name)
		}
	}
	// w := v (a copy of a settable Value): a reborrow
	ast.Inspect(f, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok && len(as.Lhs) == len(as.Rhs) {
			for _, r := range as.Rhs {
				if id, ok := unparen(r).(*ast.Ident); ok {
					t.reflReborrow(id, as)
				}
			}
		}
		return true
	})
}

// reflRetype rewrites the type reflect.Value of a declaration whose
// names are settable to reflect.MutValue (MutValue[a] for a reflect
// helper's source parameter, 0075 decision 2).
func (t *translator) reflRetype(typ ast.Expr, names []*ast.Ident, spec *ast.ValueSpec) {
	sel, ok := unparen(typ).(*ast.SelectorExpr)
	if !ok || !isReflectValue(t.typeOf(typ)) || len(names) == 0 {
		return
	}
	tyOf := func(id *ast.Ident) string {
		v, _ := t.info.Defs[id].(*types.Var)
		if v == nil || !t.rmVars[v] {
			return "Value"
		}
		if l := t.reflHelperParamLife(v); l != "" {
			return "MutValue[" + l + "]"
		}
		return "MutValue"
	}
	same := true
	for _, id := range names {
		if tyOf(id) != tyOf(names[0]) {
			same = false
		}
	}
	switch {
	case same:
		if ty := tyOf(names[0]); ty != "Value" {
			t.replaceNode(sel.Sel, ty)
		}
	default:
		// split when emitted (0075 decision 5): each name gets its own
		// type, the last one keeps the declared type's text
		pkg := t.srcOf(sel.X)
		if spec != nil {
			t.reflSplitSpec(spec, pkg)
			return
		}
		for i, id := range names {
			ty := tyOf(id)
			if i == len(names)-1 {
				if ty != "Value" {
					t.replaceNode(sel.Sel, ty)
				}
				continue
			}
			t.wrapNode(id, "", " "+pkg+"."+ty, lvAdapt)
		}
	}
}

// reflReborrow appends .Reborrow() to a settable variable e used by
// parent (a navigation call, an argument, an assignment's source) unless
// the use moves it on purpose: v = v.Elem(), return v.Field(0).
func (t *translator) reflReborrow(e ast.Expr, use ast.Node) {
	id, ok := unparen(e).(*ast.Ident)
	if !ok {
		return
	}
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || !t.rmVars[v] {
		return
	}
	for n := use; n != nil; n = t.parent[n] {
		switch p := n.(type) {
		case *ast.ReturnStmt:
			return
		case *ast.AssignStmt:
			for _, l := range p.Lhs {
				if lid, ok := l.(*ast.Ident); ok && t.info.Uses[lid] == v {
					return // v = v.Elem(): a move
				}
			}
			goto done
		case ast.Stmt:
			goto done
		}
	}
done:
	t.wrapNode(id, "", ".Reborrow()", lvAdapt)
}

// reflSetArgs rewrites a setter's arguments to the owned values GBC's
// setters take (planReflSetArgs checked them).
func (t *translator) reflSetArgs(call *ast.CallExpr, recv ast.Expr, name string) {
	sel := unparen(call.Fun).(*ast.SelectorExpr)
	unwrap := func(outer ast.Node, inner ast.Expr) {
		t.replaceRange(outer.Pos(), inner.Pos(), "")
		t.replaceRange(inner.End(), outer.End(), "")
	}
	switch name {
	case "Set":
		a := unparen(call.Args[0])
		switch {
		case t.reflValueOfArg(a) != nil:
			unwrap(a, t.reflValueOfArg(a))
		case t.reflMakerArg(a) != nil:
			if in := t.reflMakerArg(a); in != a {
				t.replaceRange(in.End(), a.End(), "") // reflect.New(t).Elem(): the any moves into a T
			}
		case t.reflZeroArg(a):
			t.replaceNode(sel.Sel, "SetZero")
			t.replaceRange(call.Lparen+1, call.Rparen, "")
		case t.reflAppendArg(recv, a) != nil:
			t.replaceNode(sel.Sel, "Append")
			unwrap(a, t.reflAppendArg(recv, a))
		case t.rb.take[a]:
			// moved out with Take (genReflBuild)
		default:
			t.replaceNode(sel.Sel, "SetFrom") // a read-only Value: cloned
		}
	case "SetMapIndex":
		for _, a := range call.Args {
			switch {
			case t.reflValueOfArg(a) != nil:
				unwrap(unparen(a), t.reflValueOfArg(a))
			case t.reflNilValue(a):
				t.replaceNode(a, "nil")
			}
		}
	}
}

// reflOwnedArg reports whether e is the x of a reflect.ValueOf(x) that
// a setter's rewrite unwrapped to an owned argument.
func (t *translator) reflOwnedArg(e ast.Expr) bool {
	c, ok := t.parent[e].(*ast.CallExpr)
	return ok && t.rmOwnArg[c] && len(c.Args) == 1 && c.Args[0] == e
}

// reflCallOf returns a as a call of the reflect function name, or nil.
func (t *translator) reflCallOf(a ast.Expr, name string) *ast.CallExpr {
	if c, ok := unparen(a).(*ast.CallExpr); ok && t.reflFunc(c) == name {
		return c
	}
	return nil
}
