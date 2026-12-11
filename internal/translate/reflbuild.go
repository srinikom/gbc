package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Values built by reflect and stored into another Value
// (docs/design/0075-reflect-build-then-store.md; M92 T2). A constructor
// (New, Zero, MakeSlice, MakeMap, MakeMapWithSize) whose result is
// navigated, set or stored gets an owned anchor: the call is hoisted
// into a temporary before its statement and its Go Value becomes the
// anchor's MutValue (New: the pointer view, Go's *T; the others: the
// value). A store (Set, SetMapIndex) whose argument is a Value of an
// anchor in the same function moves the built value out with Take
// (decision 1 (B)); a later use of a Value of that anchor is reported.
// Everything emitted is checked again by the move and borrow checkers.

// reflBuild is the translator's state for built values.
type reflBuild struct {
	anchor    map[*ast.CallExpr]bool          // constructor calls given an anchor
	take      map[ast.Expr]bool               // store arguments moved out with Take
	selfApp   map[*ast.AssignStmt]bool        // x = reflect.Append(x, e): x.Append(e)
	ifaceOwn  map[*ast.CallExpr]*ast.CallExpr // constructor -> its .Interface() call: the owned any
	varAnchor map[*types.Var]*ast.CallExpr    // a local Value variable's anchor (nil: none)
	varTop    map[*types.Var]bool             // reflAnchorTop of a variable, memoized
	// helpers returning a settable Value (decision 2 (B), reflhelper.go)
	helpers     map[*types.Func]*reflHelper
	helperState map[*types.Func]int // 1: being planned, 2: planned
	// in-place-or-new variables (decision 3 (B), reflinplace.go)
	inPlace map[*types.Var]*reflInPlace
	ipStore map[*ast.CallExpr]*reflInPlace // target.Set(v)
	ipCtor  map[*ast.CallExpr]*reflInPlace // v = constructor
}

func (t *translator) resetReflBuild() {
	t.rb = reflBuild{
		anchor:    map[*ast.CallExpr]bool{},
		take:      map[ast.Expr]bool{},
		selfApp:   map[*ast.AssignStmt]bool{},
		ifaceOwn:  map[*ast.CallExpr]*ast.CallExpr{},
		varAnchor: map[*types.Var]*ast.CallExpr{},
		varTop:    map[*types.Var]bool{},

		helpers:     map[*types.Func]*reflHelper{},
		helperState: map[*types.Func]int{},
		inPlace:     map[*types.Var]*reflInPlace{},
		ipStore:     map[*ast.CallExpr]*reflInPlace{},
		ipCtor:      map[*ast.CallExpr]*reflInPlace{},
	}
}

// reflSelfAppend reports whether as is x = reflect.Append(x, e) with one
// value appended to the variable assigned.
func (t *translator) reflSelfAppend(as *ast.AssignStmt) bool {
	if as.Tok != token.ASSIGN || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return false
	}
	c := t.reflCallOf(as.Rhs[0], "Append")
	if c == nil || len(c.Args) != 2 || c.Ellipsis.IsValid() {
		return false
	}
	l, ok := as.Lhs[0].(*ast.Ident)
	a, ok2 := unparen(c.Args[0]).(*ast.Ident)
	return ok && ok2 && t.info.Uses[l] != nil && t.info.Uses[l] == t.info.Uses[a]
}

// reflAnchorable reports whether the constructor call k can get an
// anchor (reporting why not): there is a statement to declare it
// before, and a variable it is assigned to (=) is declared in that
// statement's block, so the anchor lives as long as the variable.
func (t *translator) reflAnchorable(k *ast.CallExpr, name string) bool {
	st, ok := t.hoistPoint(k)
	if !ok {
		t.errorf(k.Pos(), "reflect.%s's result is navigated or set here, where GBC has no statement to keep the value it builds in before (assign it to a variable first; docs/design/0075-reflect-build-then-store.md)", name)
		return false
	}
	// the expression k initializes: k, reflect.Indirect(k), k.Elem()
	var e ast.Node = k
	for {
		p := t.parent[e]
		if pe, ok := p.(*ast.ParenExpr); ok {
			e = pe
			continue
		}
		if c, ok := p.(*ast.CallExpr); ok && (t.reflFunc(c) == "Indirect" || t.reflHelperCallArg(c) == e) {
			e = c // reflect.Indirect(k), indirect(k): a helper's result borrows k
			continue
		}
		if sel, ok := p.(*ast.SelectorExpr); ok && sel.Sel.Name == "Elem" {
			if c, ok := t.parent[sel].(*ast.CallExpr); ok && c.Fun == sel {
				e = c
				continue
			}
		}
		break
	}
	as, ok := t.parent[e].(*ast.AssignStmt)
	if !ok || as.Tok != token.ASSIGN {
		return true
	}
	for i, r := range as.Rhs {
		if r != e || i >= len(as.Lhs) {
			continue
		}
		v := t.varOf(as.Lhs[i])
		blk, _ := t.parent[st].(*ast.BlockStmt)
		if v == nil || blk == nil || v.Parent() != t.info.Scopes[blk] {
			t.errorf(k.Pos(), "reflect.%s's result is assigned to %s, declared in an outer block: GBC keeps the value it builds in a local that %s borrows, which must live as long as %s; declare %s where it is assigned (docs/design/0075-reflect-build-then-store.md decision 8)", name, t.srcOf(as.Lhs[i]), t.srcOf(as.Lhs[i]), t.srcOf(as.Lhs[i]), t.srcOf(as.Lhs[i]))
			return false
		}
	}
	return true
}

// reflVarOf is the variable an assignment's left side names (defined
// or used), or nil.
func (t *translator) reflVarOf(e ast.Expr) *types.Var {
	if id, ok := unparen(e).(*ast.Ident); ok {
		if v, ok := t.info.Defs[id].(*types.Var); ok {
			return v
		}
	}
	return t.varOf(e)
}

// planVarAnchors computes t.rb.varAnchor: a local Value variable (not a
// parameter) every assignment of which is a Value of one anchor.
func (t *translator) planVarAnchors() {
	assigns := map[*types.Var][]ast.Expr{}
	var vars []*types.Var
	add := func(v *types.Var, e ast.Expr) {
		if v == nil || !isReflectValue(v.Type()) {
			return
		}
		if _, ok := assigns[v]; !ok {
			vars = append(vars, v)
		}
		assigns[v] = append(assigns[v], e)
	}
	params := map[*types.Var]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Field:
				for _, id := range n.Names {
					if v, ok := t.info.Defs[id].(*types.Var); ok {
						params[v] = true
					}
				}
			case *ast.AssignStmt:
				if t.rb.selfApp[n] {
					return true
				}
				if len(n.Lhs) == len(n.Rhs) {
					for i, l := range n.Lhs {
						add(t.reflVarOf(l), n.Rhs[i])
					}
				} else {
					for _, l := range n.Lhs {
						add(t.reflVarOf(l), nil)
					}
				}
			case *ast.ValueSpec:
				for i, id := range n.Names {
					v, _ := t.info.Defs[id].(*types.Var)
					if len(n.Values) == len(n.Names) {
						add(v, n.Values[i])
					} else if len(n.Values) > 0 {
						add(v, nil)
					}
				}
			case *ast.RangeStmt:
				for _, x := range []ast.Expr{n.Key, n.Value} {
					if x != nil {
						add(t.reflVarOf(x), nil)
					}
				}
			}
			return true
		})
	}
	state := map[*types.Var]int{} // 1: in progress, 2: done
	var resolve func(v *types.Var) *ast.CallExpr
	var exprAnchor func(e ast.Expr) *ast.CallExpr
	exprAnchor = func(e ast.Expr) *ast.CallExpr {
		switch e := unparen(e).(type) {
		case *ast.Ident:
			if v, ok := t.info.Uses[e].(*types.Var); ok {
				return resolve(v)
			}
		case *ast.CallExpr:
			if t.rb.anchor[e] {
				return e
			}
			if recv, name := t.reflMethod(e); recv != nil && reflNav[name] {
				return exprAnchor(recv)
			}
			if t.reflFunc(e) == "Indirect" && len(e.Args) == 1 {
				return exprAnchor(e.Args[0])
			}
			if a := t.reflHelperCallArg(e); a != nil {
				return exprAnchor(a)
			}
		}
		return nil
	}
	resolve = func(v *types.Var) *ast.CallExpr {
		switch state[v] {
		case 1:
			return nil
		case 2:
			return t.rb.varAnchor[v]
		}
		state[v] = 1
		var a *ast.CallExpr
		if !params[v] {
			for i, e := range assigns[v] {
				var x *ast.CallExpr
				if e != nil {
					x = exprAnchor(e)
				}
				if x == nil || (i > 0 && x != a) {
					a = nil
					break
				}
				a = x
			}
		}
		state[v] = 2
		t.rb.varAnchor[v] = a
		return a
	}
	for _, v := range vars {
		resolve(v)
	}
}

// reflAnchorOf returns the anchored constructor a Value expression
// reflects into (through variables, navigation and Indirect), or nil.
func (t *translator) reflAnchorOf(e ast.Expr) *ast.CallExpr {
	switch e := unparen(e).(type) {
	case *ast.Ident:
		if v, ok := t.info.Uses[e].(*types.Var); ok {
			return t.rb.varAnchor[v]
		}
	case *ast.CallExpr:
		if t.rb.anchor[e] {
			return e
		}
		if recv, name := t.reflMethod(e); recv != nil && reflNav[name] {
			return t.reflAnchorOf(recv)
		}
		if t.reflFunc(e) == "Indirect" && len(e.Args) == 1 {
			return t.reflAnchorOf(e.Args[0])
		}
		if a := t.reflHelperCallArg(e); a != nil {
			return t.reflAnchorOf(a)
		}
	}
	return nil
}

// reflAnchorTop reports whether e is the anchored constructor's own
// Value (no navigation), through variables and Indirect (a no-op on a
// value that is not a pointer).
func (t *translator) reflAnchorTop(e ast.Expr) bool {
	switch e := unparen(e).(type) {
	case *ast.Ident:
		v, ok := t.info.Uses[e].(*types.Var)
		if !ok || t.rb.varAnchor[v] == nil {
			return false
		}
		if top, ok := t.rb.varTop[v]; ok {
			return top
		}
		t.rb.varTop[v] = false // a cycle of assignments: not known to be the top
		top := t.reflVarTop(v)
		t.rb.varTop[v] = top
		return top
	case *ast.CallExpr:
		if t.rb.anchor[e] {
			return true
		}
		if t.reflFunc(e) == "Indirect" && len(e.Args) == 1 {
			return t.reflAnchorTop(e.Args[0])
		}
		if a := t.reflHelperCallArg(e); a != nil {
			// a helper may return its argument itself: taken as the
			// top, so setters Go refuses stay reported (conservative)
			return t.reflAnchorTop(a)
		}
	}
	return false
}

// reflVarTop reports whether every assignment of the anchored variable v
// is its anchor's own Value.
func (t *translator) reflVarTop(v *types.Var) bool {
	top := true
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == len(n.Rhs) {
					for i, l := range n.Lhs {
						if t.reflVarOf(l) == v && !t.reflAnchorTop(n.Rhs[i]) {
							top = false
						}
					}
				}
			case *ast.ValueSpec:
				for i, id := range n.Names {
					if t.info.Defs[id] == v && i < len(n.Values) && !t.reflAnchorTop(n.Values[i]) {
						top = false
					}
				}
			}
			return top
		})
	}
	return top
}

// reflNotAddressable reports a setter Go refuses on the Value of
// MakeMap, MakeSlice or Zero ("using unaddressable value"): the anchor's
// MutValue is settable in GBC, so the program is reported rather than
// translated into one that succeeds where Go panics (0075 decision 4).
// SetMapIndex needs no addressable map.
func (t *translator) reflNotAddressable(call *ast.CallExpr, recv ast.Expr, name string) bool {
	if name == "SetMapIndex" {
		return false
	}
	a := t.reflAnchorOf(recv)
	if a == nil {
		return false
	}
	ctor := t.reflFunc(a)
	if ctor == "New" {
		return false
	}
	if !t.reflAnchorTop(recv) && !(ctor == "Zero" && t.reflFieldsOnly(recv)) {
		return false
	}
	t.errorf(call.Pos(), "reflect.Value.%s on the Value of reflect.%s: Go panics (using unaddressable value); GBC's value built by reflect.%s would be set (docs/design/0075-reflect-build-then-store.md decision 4)", name, ctor, ctor)
	return true
}

// reflFieldsOnly reports whether e reaches its anchor through Field and
// FieldByName only (Go: never addressable from a Zero value).
func (t *translator) reflFieldsOnly(e ast.Expr) bool {
	switch e := unparen(e).(type) {
	case *ast.Ident:
		return t.reflAnchorTop(e)
	case *ast.CallExpr:
		if t.rb.anchor[e] {
			return true
		}
		if recv, name := t.reflMethod(e); recv != nil && (name == "Field" || name == "FieldByName") {
			return t.reflFieldsOnly(recv)
		}
		if t.reflFunc(e) == "Indirect" && len(e.Args) == 1 {
			return t.reflFieldsOnly(e.Args[0])
		}
		if a := t.reflHelperCallArg(e); a != nil {
			return t.reflFieldsOnly(a)
		}
	}
	return false
}

// planReflStoreUses reports a Value of an anchor used after a store
// moved the built value out (0075 decision 1 (B), B-I2): Go shares (or
// keeps its own copy of) the value, GBC moved it into the target.
func (t *translator) planReflStoreUses(stores map[ast.Expr]*ast.CallExpr) {
	type st struct {
		arg  ast.Expr
		call *ast.CallExpr
	}
	var list []st
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if e, ok := n.(ast.Expr); ok && stores[e] != nil {
				list = append(list, st{e, stores[e]})
			}
			return true
		})
	}
	for _, s := range list {
		a := t.reflAnchorOf(s.arg)
		var body ast.Node
		for p := t.parent[s.call]; p != nil; p = t.parent[p] {
			if fl, ok := p.(*ast.FuncLit); ok {
				body = fl.Body
				break
			}
			if fd, ok := p.(*ast.FuncDecl); ok {
				body = fd.Body
				break
			}
		}
		if body == nil {
			continue
		}
		var bad *ast.Ident
		ast.Inspect(body, func(n ast.Node) bool {
			if bad != nil {
				return false
			}
			id, ok := n.(*ast.Ident)
			if !ok || id.Pos() < s.call.End() {
				return true
			}
			v, ok := t.info.Uses[id].(*types.Var)
			if !ok || t.rb.varAnchor[v] != a {
				return true
			}
			if as, ok := t.parent[id].(*ast.AssignStmt); ok {
				for _, l := range as.Lhs {
					if l == id {
						return true // assigned again
					}
				}
			}
			bad = id
			return false
		})
		if bad != nil {
			sel := unparen(s.call.Fun).(*ast.SelectorExpr)
			t.errorf(bad.Pos(), "%s is used after the value reflect.%s built was stored by %s (line %d): GBC moves a value built by reflect into its target, where Go shares it; finish filling it before storing it (docs/design/0075-reflect-build-then-store.md)", bad.Name, t.reflFunc(a), sel.Sel.Name, t.fset.Position(s.call.Pos()).Line)
		}
	}
}

// genReflBuild writes the anchors, Takes, in-place appends and owned
// Interface() results of file f.
func (t *translator) genReflBuild(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if t.rb.anchor[n] {
				sel := unparen(n.Fun).(*ast.SelectorExpr)
				pkg := t.srcOf(sel.X)
				if t.hoist(n) == "" {
					return true
				}
				post := "))"
				if t.reflFunc(n) != "New" {
					post += ".Elem()" // the value, not the pointer view
				}
				t.wrapNode(n, pkg+".MutValueOf(mut(", post, lvAdapt)
			}
			if ic := t.rb.ifaceOwn[n]; ic != nil {
				if t.reflEqualIface(n, ic) {
					return true
				}
				// the owned any in a temporary the result may borrow
				// (an assertion), as long as its block
				if t.hoist(n) != "" {
					t.replaceRange(n.End(), ic.End(), "")
				}
			}
		case *ast.AssignStmt:
			if t.rb.selfApp[n] {
				c := t.reflCallOf(n.Rhs[0], "Append")
				x := t.srcOf(n.Lhs[0])
				t.replaceRange(n.Pos(), c.Args[1].Pos(), x+".Append(")
				a := unparen(c.Args[1])
				if in := t.reflValueOfArg(a); in != nil {
					t.replaceRange(a.Pos(), in.Pos(), "")
					t.replaceRange(in.End(), a.End(), "")
				}
				t.replaceRange(c.Args[1].End(), n.End(), ")")
			}
		}
		if e, ok := n.(ast.Expr); ok && t.rb.take[e] {
			t.wrapNode(e, "", ".Take()", lvAdapt)
		}
		return true
	})
}

// reflEqualIface rewrites reflect.Zero(t).Interface() == v.Interface()
// (toml's isEmpty; either order, or !=), which compares interface values
// GBC cannot compare, to reflect.ValueOf(&z).Equal(v) with the zero value
// z in a temporary (0075 decision 4).
func (t *translator) reflEqualIface(n, ic *ast.CallExpr) bool {
	b, ok := t.parent[ic].(*ast.BinaryExpr)
	if !ok || (b.Op != token.EQL && b.Op != token.NEQ) {
		return false
	}
	o := b.Y
	if b.Y == ast.Expr(ic) {
		o = b.X
	}
	oc, ok := unparen(o).(*ast.CallExpr)
	if !ok {
		return false
	}
	recv, name := t.reflMethod(oc)
	if recv == nil || name != "Interface" || t.reflMutExpr(recv) {
		return false
	}
	sel := unparen(n.Fun).(*ast.SelectorExpr)
	pkg := t.srcOf(sel.X)
	if t.hoist(n) == "" {
		return true
	}
	t.wrapNode(n, pkg+".ValueOf(&", ")", lvAdapt)
	if b.Op == token.NEQ {
		t.wrapNode(b, "!(", ")", lvAdapt)
	}
	// the other Value is the receiver (it may be a borrowed parameter):
	// v.Equal(reflect.ValueOf(&z))
	t.wrapNode(ic, t.srcOf(recv)+".Equal(", ")", lvAdapt+1)
	t.replaceRange(n.End(), ic.End(), "")
	if b.X == ast.Expr(ic) {
		t.replaceRange(ic.End(), b.Y.End(), "")
	} else {
		t.replaceRange(b.X.Pos(), ic.Pos(), "")
	}
	return true
}

// reflParam reports whether the group node r is a function parameter.
func (t *translator) reflParam(r any) bool {
	v, ok := r.(*types.Var)
	if !ok {
		return false
	}
	for _, fd := range t.funcs {
		if fd.Type.Params != nil && fd.Type.Params.Pos() <= v.Pos() && v.Pos() < fd.Type.Params.End() {
			return true
		}
	}
	return false
}

// reflSplitSpec splits var a, b reflect.Value [= x, y] whose names are
// settable and read-only into one declaration per name (0075 decision
// 5), keeping the initializers' text (and their edits).
func (t *translator) reflSplitSpec(spec *ast.ValueSpec, pkg string) {
	tyOf := func(id *ast.Ident) string {
		if v, ok := t.info.Defs[id].(*types.Var); ok && t.rmVars[v] {
			return pkg + ".MutValue"
		}
		return pkg + ".Value"
	}
	kw := "var "
	if gd, ok := t.parent[spec].(*ast.GenDecl); ok && gd.Lparen.IsValid() {
		kw = ""
	}
	src := t.srcs[t.fileIndex(spec.Pos())]
	lo := t.off(spec.Pos())
	for lo > 0 && src[lo-1] != '\n' {
		lo--
	}
	ind := ""
	for i := lo; i < len(src) && (src[i] == ' ' || src[i] == '\t'); i++ {
		ind += string(src[i])
	}
	if len(spec.Values) != 0 && len(spec.Values) != len(spec.Names) {
		t.errorf(spec.Pos(), "settable and read-only reflect.Values declared together from one call: declare them separately")
		return
	}
	if len(spec.Values) == 0 {
		text := ""
		for i, id := range spec.Names {
			if i > 0 {
				text += "\n" + ind + kw
			}
			text += id.Name + " " + tyOf(id)
		}
		t.replaceRange(spec.Names[0].Pos(), spec.Type.End(), text)
		return
	}
	t.replaceRange(spec.Names[0].Pos(), spec.Values[0].Pos(), spec.Names[0].Name+" "+tyOf(spec.Names[0])+" = ")
	for i := 1; i < len(spec.Names); i++ {
		t.replaceRange(spec.Values[i-1].End(), spec.Values[i].Pos(), "\n"+ind+kw+spec.Names[i].Name+" "+tyOf(spec.Names[i])+" = ")
	}
}
