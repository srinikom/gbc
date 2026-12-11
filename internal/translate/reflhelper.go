package translate

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"
)

// Translated functions returning a settable reflect.Value
// (docs/design/0075-reflect-build-then-store.md decision 2 (B); M92 T3):
// toml's indirect and rvalue, mapstructure's
// dereferencePtrToStructIfNeeded. Every return of the Value result is
// traced back, through local variables, navigation, reflect.Indirect,
// reflect.ValueOf of a parameter and calls of other such helpers, to the
// function's parameters. When it comes from exactly one parameter (a
// Value, or a pointer or interface lent mutably), the function returns
// reflect.MutValue[a], a the lifetime that parameter's type names; a
// method cannot declare lifetimes, so its result keeps the elided
// lifetime (it borrows every reference argument, the receiver
// included). A result that may come from two parameters, from a local
// or from a value the function builds is reported. Callers pass a
// reborrow when they use their Value again (genReflectMut); the borrow
// checker checks the result.

// reflHelper is a function whose Value result borrows one parameter.
type reflHelper struct {
	decl *ast.FuncDecl
	src  int    // index of the parameter the result borrows
	life string // its lifetime name ("": a method, elided)
}

// reflHelperOf returns the plan of fn if it is a helper returning a
// settable Value (nil otherwise).
func (t *translator) reflHelperOf(fn *types.Func) *reflHelper {
	if fn == nil {
		return nil
	}
	return t.rb.helpers[fn]
}

// reflHelperCallArg returns the argument of a call of a helper the
// helper's result borrows (nil if call is not one).
func (t *translator) reflHelperCallArg(call *ast.CallExpr) ast.Expr {
	h := t.reflHelperOf(t.calleeFunc(call))
	if h == nil || h.src >= len(call.Args) {
		return nil
	}
	return call.Args[h.src]
}

// planReflHelper decides whether fn, whose Value result is set by its
// callers, can return a MutValue, reporting why not. mutable reports
// whether a function is in a mutable group (its result is set).
func (t *translator) planReflHelper(fn *types.Func, mutable func(*types.Func) bool) *reflHelper {
	switch t.rb.helperState[fn] {
	case 1:
		return nil // in progress: a recursive call
	case 2:
		return t.rb.helpers[fn]
	}
	t.rb.helperState[fn] = 1
	h := t.planReflHelper1(fn, mutable)
	t.rb.helperState[fn] = 2
	if h != nil {
		t.rb.helpers[fn] = h
	}
	return h
}

func (t *translator) planReflHelper1(fn *types.Func, mutable func(*types.Func) bool) *reflHelper {
	fd := t.funcs[fn]
	sig, _ := fn.Type().(*types.Signature)
	report := func() *reflHelper {
		t.errorf(fd.Pos(), "%s returns a reflect.Value that is set: GBC's settable reflect.MutValue borrows its target and is returned only when it comes from one parameter (docs/design/0075-reflect-build-then-store.md decision 2)", fn.Name())
		return nil
	}
	if fd == nil || sig == nil || fd.Body == nil {
		return report()
	}
	ri := -1
	for i := 0; i < sig.Results().Len(); i++ {
		if isReflectValue(sig.Results().At(i).Type()) {
			if ri >= 0 {
				return report()
			}
			ri = i
		}
	}
	if ri < 0 || sig.Results().At(ri).Name() != "" {
		return report() // named results: not traced
	}
	params := map[*types.Var]int{}
	for i := 0; i < sig.Params().Len(); i++ {
		params[sig.Params().At(i)] = i
	}
	srcs := map[int]bool{}
	local, unknown := "", false
	var why ast.Expr // the first returned expression not traced to a parameter
	seen := map[*types.Var]bool{}
	var trace func(e ast.Expr)
	traceVar := func(v *types.Var) {
		if i, ok := params[v]; ok {
			srcs[i] = true
			return
		}
		if seen[v] {
			return
		}
		seen[v] = true
		found := false
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for i, l := range n.Lhs {
					if t.reflVarOf(l) != v {
						continue
					}
					found = true
					if len(n.Lhs) != len(n.Rhs) {
						unknown = true
						continue
					}
					trace(n.Rhs[i])
				}
			case *ast.ValueSpec:
				for i, id := range n.Names {
					if t.info.Defs[id] != v {
						continue
					}
					found = true
					if len(n.Values) != len(n.Names) {
						unknown = true
						continue
					}
					trace(n.Values[i])
				}
			case *ast.RangeStmt:
				for _, x := range []ast.Expr{n.Key, n.Value} {
					if x != nil && t.reflVarOf(x) == v {
						unknown = true
					}
				}
			}
			return true
		})
		if !found {
			unknown = true
		}
	}
	trace = func(e ast.Expr) {
		switch e := unparen(e).(type) {
		case *ast.Ident:
			if v, ok := t.info.Uses[e].(*types.Var); ok {
				traceVar(v)
				return
			}
		case *ast.CallExpr:
			if recv, name := t.reflMethod(e); recv != nil && reflNav[name] {
				trace(recv)
				return
			}
			switch name := t.reflFunc(e); {
			case name == "Indirect" && len(e.Args) == 1:
				trace(e.Args[0])
				return
			case name == "ValueOf" && len(e.Args) == 1:
				a := unparen(e.Args[0])
				if u, ok := a.(*ast.UnaryExpr); ok {
					a = unparen(u.X)
				}
				if id, ok := a.(*ast.Ident); ok {
					if v, ok := t.info.Uses[id].(*types.Var); ok {
						if i, ok := params[v]; ok && a == unparen(e.Args[0]) {
							srcs[i] = true
							return
						}
						if v.Parent() != nil && v.Parent() != types.Universe && v.Parent() != v.Pkg().Scope() {
							if local == "" {
								local = "local " + v.Name()
							}
							return
						}
					}
				}
			case reflMakers[name]:
				if local == "" {
					local = "the value reflect." + name + " builds in it"
				}
				return
			}
			if g := t.calleeFunc(e); g != nil && t.funcs[g] != nil && mutable(g) {
				if t.rb.helperState[g] == 1 {
					return // a recursive call: its other returns decide
				}
				if h := t.planReflHelper(g, mutable); h != nil && h.src < len(e.Args) {
					trace(e.Args[h.src])
					return
				}
			}
		}
		if why == nil {
			why = e
		}
		unknown = true
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) == sig.Results().Len() {
				trace(n.Results[ri])
			} else {
				unknown = true
			}
		}
		return true
	})
	switch {
	case local != "":
		what := strings.TrimPrefix(local, "local ")
		if what != local {
			t.errorf(fd.Pos(), "%s returns a reference to local %s: the settable reflect.Value it returns borrows %s, which does not outlive the call (docs/design/0075-reflect-build-then-store.md decision 2)", fn.Name(), what, what)
		} else {
			t.errorf(fd.Pos(), "%s returns a settable reflect.Value of %s: GBC keeps a value reflect builds in a local of the function, which does not outlive the call (docs/design/0075-reflect-build-then-store.md decision 2)", fn.Name(), local)
		}
		return nil
	case unknown && why != nil:
		t.errorf(fd.Pos(), "%s returns a reflect.Value that is set, and the one it returns at line %d (%s) is not reached from one of its parameters by navigation (Elem, Field, Index, reflect.Indirect, reflect.ValueOf of a pointer or interface parameter, or such a function): GBC's settable reflect.MutValue borrows its target (docs/design/0075-reflect-build-then-store.md decision 2)", fn.Name(), t.fset.Position(why.Pos()).Line, t.srcOf(why))
		return nil
	case unknown || len(srcs) == 0:
		return report()
	case len(srcs) > 1:
		var names []string
		var idx []int
		for i := range srcs {
			idx = append(idx, i)
		}
		sort.Ints(idx)
		for _, i := range idx {
			names = append(names, sig.Params().At(i).Name())
		}
		t.errorf(fd.Pos(), "%s returns a settable reflect.Value derived from more than one parameter (%s): GBC's MutValue result borrows one parameter (docs/design/0075-reflect-build-then-store.md decision 2)", fn.Name(), strings.Join(names, " or "))
		return nil
	}
	h := &reflHelper{decl: fd}
	for i := range srcs {
		h.src = i
	}
	p := sig.Params().At(h.src)
	if !isReflectValue(p.Type()) {
		switch p.Type().Underlying().(type) {
		case *types.Pointer, *types.Interface:
		default:
			return report()
		}
	}
	if fd.Recv == nil {
		taken := map[string]bool{}
		for i := 0; i < sig.Params().Len(); i++ {
			taken[sig.Params().At(i).Name()] = true
		}
		for i := 0; i < sig.TypeParams().Len(); i++ {
			taken[sig.TypeParams().At(i).Obj().Name()] = true
		}
		for c := 'a'; c <= 'z'; c++ {
			if !taken[string(c)] {
				h.life = string(c)
				break
			}
		}
	}
	return h
}

// reflHelperParamLife is the lifetime a helper's source parameter v
// names ("" if v is not one).
func (t *translator) reflHelperParamLife(v *types.Var) string {
	for _, h := range t.rb.helpers {
		sig := t.info.Defs[h.decl.Name].(*types.Func).Type().(*types.Signature)
		if h.src < sig.Params().Len() && sig.Params().At(h.src) == v {
			return h.life
		}
	}
	return ""
}

// genReflHelpers declares the lifetimes of file f's helpers and retypes
// their results.
func (t *translator) genReflHelpers(f *ast.File) {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		fn, _ := t.info.Defs[fd.Name].(*types.Func)
		h := t.reflHelperOf(fn)
		if h == nil {
			continue
		}
		if h.life != "" {
			t.insertLifeParams(fd, h.life+" lifetime")
		}
		t.reflHelperRenav(fd, fn, h)
		for _, fl := range fd.Type.Results.List {
			sel, ok := unparen(fl.Type).(*ast.SelectorExpr)
			if !ok || !isReflectValue(t.typeOf(fl.Type)) {
				continue
			}
			ty := "MutValue"
			if h.life != "" {
				ty += "[" + h.life + "]"
			}
			t.replaceNode(sel.Sel, ty)
		}
	}
}

// reflHelperRenav rewrites return x, where x is a local whose one
// assignment is navigation of the source parameter (mapstructure's
// deref := v.Elem(), read before a conditional return), to return the
// navigation itself: x reborrows the parameter, and a reborrow does not
// outlive the call, while the navigation moves the parameter on the
// return. The function sets nothing, and passes no Value to another
// function, so the navigation reaches the place x reflects.
func (t *translator) reflHelperRenav(fd *ast.FuncDecl, fn *types.Func, h *reflHelper) {
	sig := fn.Type().(*types.Signature)
	src := sig.Params().At(h.src)
	if !isReflectValue(src.Type()) {
		return
	}
	pure := true
	assigns := map[*types.Var][]ast.Expr{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if recv, name := t.reflMethod(n); recv != nil && reflSetters[name] {
				pure = false
			}
			if g := t.calleeFunc(n); g != nil && t.funcs[g] != nil {
				for _, a := range n.Args {
					if isReflectValue(t.typeOf(a)) {
						pure = false
					}
				}
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if v := t.reflVarOf(l); v != nil {
					var r ast.Expr
					if len(n.Lhs) == len(n.Rhs) {
						r = n.Rhs[i]
					}
					assigns[v] = append(assigns[v], r)
				}
			}
		case *ast.ValueSpec:
			for i, id := range n.Names {
				if v, ok := t.info.Defs[id].(*types.Var); ok {
					var r ast.Expr
					if len(n.Values) == len(n.Names) {
						r = n.Values[i]
					}
					assigns[v] = append(assigns[v], r)
				}
			}
		case *ast.RangeStmt:
			for _, x := range []ast.Expr{n.Key, n.Value} {
				if v := t.reflVarOf(x); x != nil && v != nil {
					assigns[v] = append(assigns[v], nil)
				}
			}
		}
		return true
	})
	if !pure || len(assigns[src]) > 0 {
		return
	}
	// navOfSrc reports whether e is navigation of the source parameter
	// with constant arguments
	var navOfSrc func(e ast.Expr) bool
	navOfSrc = func(e ast.Expr) bool {
		switch e := unparen(e).(type) {
		case *ast.Ident:
			return t.info.Uses[e] == src
		case *ast.CallExpr:
			if recv, name := t.reflMethod(e); recv != nil && reflNav[name] {
				for _, a := range e.Args {
					if t.info.Types[a].Value == nil {
						return false
					}
				}
				return navOfSrc(recv)
			}
			if t.reflFunc(e) == "Indirect" && len(e.Args) == 1 {
				return navOfSrc(e.Args[0])
			}
		}
		return false
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		r, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, e := range r.Results {
			id, ok := unparen(e).(*ast.Ident)
			if !ok {
				continue
			}
			v, _ := t.info.Uses[id].(*types.Var)
			if v == nil || v == src || len(assigns[v]) != 1 || assigns[v][0] == nil || !navOfSrc(assigns[v][0]) {
				continue
			}
			nav := unparen(assigns[v][0])
			text := t.srcOf(nav)
			if t.reflFunc(nav.(*ast.CallExpr)) == "Indirect" {
				text = strings.Replace(text, "Indirect(", "IndirectMut(", 1)
			}
			t.replaceNode(id, text)
		}
		return true
	})
}
