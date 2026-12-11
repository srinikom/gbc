package translate

import (
	"go/ast"
	"go/types"
)

// Named function types (docs/design/0063-translator-corpus-gaps-2.md
// decision 7): a Go defined function type of a translated package,
// type F func(...), becomes the owning closure type type F *func(...)
// (owningFuncType), so a function literal whose context is F becomes an
// owning closure &func(...) {...} (escapingLit). Named functions,
// conversions F(f) and nil are accepted by GBC's checker as they are.
// Methods on such a type take a mut[F] receiver when they call the
// closure and ref[F] otherwise (0066 decision 6, modes.go modeFor).

// namedFuncType reports whether ty is a defined function type of a
// translated package.
func (t *translator) namedFuncType(ty types.Type) bool {
	n, ok := ty.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || !t.local(n.Obj().Pkg()) {
		return false
	}
	_, ok = n.Underlying().(*types.Signature)
	return ok
}

// stdOwnFnTypes are the library's defined function types that GBC
// declares as owning closures: a function literal converted to one, or
// passed for a parameter of one, is an owning closure &func(...) {...}
// (http.HandlerFunc: a thread-safe owning closure *func(sync, ...),
// docs/design/0078-os-net-http-slog-coverage.md decision 3 (C)); its
// parameter modes are namedSpec's and callbacks.go's stdOwnFnParams.
var stdOwnFnTypes = map[string]bool{"net/http.HandlerFunc": true}

// stdOwnFnType reports whether ty is one of stdOwnFnTypes.
func stdOwnFnType(ty types.Type) bool {
	n, ok := ty.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	return stdOwnFnTypes[n.Obj().Pkg().Path()+"."+n.Obj().Name()]
}

// contextType is the type Go converts expression e to where it is used:
// the variable, field, element, parameter or result it is assigned to,
// or the type of a conversion; nil where there is none.
func (t *translator) contextType(e ast.Expr) types.Type {
	switch p := t.parent[e].(type) {
	case *ast.ParenExpr:
		return t.contextType(p)
	case *ast.ReturnStmt:
		sig := t.enclosingSig(p)
		if sig == nil {
			return nil
		}
		for i, r := range p.Results {
			if r == e && i < sig.Results().Len() && len(p.Results) == sig.Results().Len() {
				return sig.Results().At(i).Type()
			}
		}
	case *ast.CallExpr:
		if tv, ok := t.info.Types[p.Fun]; ok && tv.IsType() {
			return tv.Type // F(e)
		}
		sig, _ := t.typeOf(p.Fun).Underlying().(*types.Signature)
		if sig == nil {
			return nil
		}
		i := argIndex(p, e)
		if i < 0 {
			return nil
		}
		n := sig.Params().Len()
		if sig.Variadic() && i >= n-1 {
			if p.Ellipsis.IsValid() {
				return sig.Params().At(n - 1).Type()
			}
			if s, ok := sig.Params().At(n - 1).Type().(*types.Slice); ok {
				return s.Elem()
			}
			return nil
		}
		if i < n {
			return sig.Params().At(i).Type()
		}
	case *ast.AssignStmt:
		if len(p.Lhs) != len(p.Rhs) {
			return nil
		}
		for i, r := range p.Rhs {
			if r == e {
				return t.typeOf(p.Lhs[i])
			}
		}
	case *ast.ValueSpec:
		for i, r := range p.Values {
			if r == e && i < len(p.Names) {
				if v, ok := t.info.Defs[p.Names[i]].(*types.Var); ok {
					return v.Type()
				}
			}
		}
	case *ast.KeyValueExpr:
		if p.Value != e {
			return nil
		}
		lit, ok := t.parent[p].(*ast.CompositeLit)
		if !ok {
			return nil
		}
		switch u := t.typeOf(lit).Underlying().(type) {
		case *types.Struct:
			if k, ok := p.Key.(*ast.Ident); ok {
				for i := 0; i < u.NumFields(); i++ {
					if u.Field(i).Name() == k.Name {
						return u.Field(i).Type()
					}
				}
			}
		case *types.Map:
			return u.Elem()
		case *types.Slice:
			return u.Elem()
		case *types.Array:
			return u.Elem()
		}
	case *ast.CompositeLit:
		switch u := t.typeOf(p).Underlying().(type) {
		case *types.Struct:
			for i, el := range p.Elts {
				if el == e && i < u.NumFields() {
					return u.Field(i).Type()
				}
			}
		case *types.Slice:
			return u.Elem()
		case *types.Array:
			return u.Elem()
		}
	case *ast.SendStmt:
		if p.Value == e {
			if c, ok := t.typeOf(p.Chan).Underlying().(*types.Chan); ok {
				return c.Elem()
			}
		}
	}
	return nil
}

// ownsCaptureOf reports whether function literal fl, whose context is a
// defined function type, captures the variable id uses (declared
// outside fl): the owning closure takes it, so a parameter captured
// there is owned, not borrowed.
func (t *translator) ownsCaptureOf(fl *ast.FuncLit, id *ast.Ident) bool {
	v, _ := t.info.Uses[id].(*types.Var)
	if v == nil || v.IsField() || t.global(v) || (fl.Pos() <= v.Pos() && v.Pos() < fl.End()) {
		return false
	}
	var n ast.Node = fl
	for {
		if p, ok := t.parent[n].(*ast.ParenExpr); ok {
			n = p
			continue
		}
		break
	}
	ct := t.contextType(n.(ast.Expr))
	return t.namedFuncType(ct) || stdOwnFnType(ct)
}

// namedSpec is the func spec of a defined function type of a translated
// package (0063 decision 7): its pointer parameters are lent mutably
// (mut[T]) and its interface parameters shared (ref[I]), as Go's callee
// works on the caller's value; other parameters keep Go's modes. nil
// for other types, and when every parameter keeps its mode.
func (t *translator) namedSpec(ty types.Type) *fnSpec {
	if stdOwnFnType(ty) {
		// a library owning closure type: http.HandlerFunc lends the
		// writer and the request mutably (0078 decision 3)
		return &fnSpec{params: []mode{mMut, mMut}}
	}
	if !t.namedFuncType(ty) {
		return nil
	}
	tn := ty.(*types.Named).Obj()
	if sp, ok := t.namedSpecs[tn]; ok {
		return sp
	}
	sig := ty.Underlying().(*types.Signature)
	sp := &fnSpec{params: make([]mode, sig.Params().Len())}
	any := false
	for i := range sp.params {
		sp.params[i] = mOwned
		if sig.Variadic() && i == len(sp.params)-1 {
			continue
		}
		switch pt := sig.Params().At(i).Type(); {
		case isIfaceType(pt):
			sp.params[i], any = mRef, true
		case t.isBox(pt):
			sp.params[i], any = mMut, true
		}
	}
	if !any {
		sp = nil
	}
	if t.namedSpecs == nil {
		t.namedSpecs = map[*types.TypeName]*fnSpec{}
	}
	t.namedSpecs[tn] = sp
	return sp
}

// planNamedFuncLits gives the parameters of a function literal whose
// context is a defined function type the modes of the type's spec.
func (t *translator) planNamedFuncLits() {
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.FuncLit)
			if !ok {
				return true
			}
			var e ast.Node = lit
			for {
				if p, ok := t.parent[e].(*ast.ParenExpr); ok {
					e = p
					continue
				}
				break
			}
			sp := t.namedSpec(t.contextType(e.(ast.Expr)))
			if sp == nil {
				return true
			}
			i := 0
			for _, fl := range lit.Type.Params.List {
				for _, nm := range fl.Names {
					if v, ok := t.info.Defs[nm].(*types.Var); ok && i < len(sp.params) && sp.params[i] != mOwned {
						if t.litModes == nil {
							t.litModes = map[*types.Var]mode{}
						}
						t.litModes[v] = sp.params[i]
					}
					i++
				}
				if len(fl.Names) == 0 {
					i++
				}
			}
			return true
		})
	}
}

// planNamedTypeFuncs finds the named functions used as values only
// where Go converts them to one defined function type F of the program
// (semver's map[string]cfunc{"=": constraintEqual, ...}; 0072 decision
// 7f). Their parameters are inferred from their bodies (other function
// values keep Go's modes, 0029), and refineNamedSpecs then lends F's
// pointer parameters shared (ref[T]) when none of them writes or keeps
// it.
func (t *translator) planNamedTypeFuncs() {
	t.namedTypeFuncs = map[*types.Func]*types.TypeName{}
	t.namedTypeLits = map[*types.TypeName]bool{}
	bad := map[*types.Func]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok {
				// a literal of the type takes its spec's modes
				// (planNamedFuncLits): the spec stays as it is
				var e ast.Node = lit
				for {
					if p, ok := t.parent[e].(*ast.ParenExpr); ok {
						e = p
						continue
					}
					break
				}
				if nt, ok := t.contextType(e.(ast.Expr)).(*types.Named); ok && t.namedFuncType(nt) {
					t.namedTypeLits[nt.Obj()] = true
				}
				return true
			}
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			fn, ok := t.info.Uses[id].(*types.Func)
			if !ok || t.calledName(id) || t.funcs[fn] == nil || fn.Type().(*types.Signature).Recv() != nil {
				return true
			}
			var e ast.Expr = id
			if sel, ok := t.parent[id].(*ast.SelectorExpr); ok && sel.Sel == id {
				e = sel
			}
			ctx := t.contextType(e)
			nt, isNamed := ctx.(*types.Named)
			if ctx == nil || !isNamed || !t.namedFuncType(ctx) || nt.TypeArgs().Len() > 0 {
				bad[fn] = true
				return true
			}
			if prev := t.namedTypeFuncs[fn]; prev != nil && prev != nt.Obj() {
				bad[fn] = true
			}
			t.namedTypeFuncs[fn] = nt.Obj()
			return true
		})
	}
	for fn := range bad {
		delete(t.namedTypeFuncs, fn)
	}
}

// refineNamedSpecs lends a pointer parameter of a defined function type
// shared (ref[T], instead of namedSpec's mut[T]) when every named
// function converted to the type (planNamedTypeFuncs) reads it only.
// A function that writes it keeps its mut[T] and matches; one that
// differs otherwise is rejected by the checker as before.
func (t *translator) refineNamedSpecs() {
	byType := map[*types.TypeName][]*types.Func{}
	var order []*types.TypeName
	for _, fn := range t.funcList {
		tn := t.namedTypeFuncs[fn]
		if tn == nil {
			continue
		}
		if byType[tn] == nil {
			order = append(order, tn)
		}
		byType[tn] = append(byType[tn], fn)
	}
	for _, tn := range order {
		sp := t.namedSpec(tn.Type())
		if sp == nil || t.namedTypeLits[tn] {
			continue
		}
		for i := range sp.params {
			if sp.params[i] != mMut {
				continue
			}
			all := true
			for _, fn := range byType[tn] {
				pv := fn.Type().(*types.Signature).Params().At(i)
				if m, ok := t.modes[pv]; !ok || m != mRef {
					all = false
				}
			}
			if all {
				sp.params[i] = mRef
			}
		}
	}
}
