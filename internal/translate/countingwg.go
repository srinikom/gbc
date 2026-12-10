package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Counting WaitGroups (docs/design/0060-shared-waitgroup.md, M63). A
// sync.WaitGroup that is not a plain local (a struct field, a
// package-level variable, a *sync.WaitGroup, a local whose address is
// taken) becomes a sync.CountingWaitGroup, which has Add/Done/Wait and
// holds no loans; the goroutines it counts are ordinary go statements.
// *sync.WaitGroup and *T for a struct T holding a WaitGroup are shared
// through arc[...] without a lock: they join the rc machinery (rc.go) as
// arc types, so pointer types, &T{...}, new(T) and copies become handles,
// and accesses go through the handle without a guard.

const countingWG = "sync.CountingWaitGroup"

// isWGNamed reports whether ty is the named type sync.WaitGroup.
func isWGNamed(ty types.Type) bool {
	n, ok := ty.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sync" && n.Obj().Name() == "WaitGroup"
}

// wgStruct reports whether n is a struct type with a sync.WaitGroup
// field (decision 5).
func wgStruct(n *types.Named) bool {
	st, ok := n.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		if isWGNamed(st.Field(i).Type()) {
			return true
		}
	}
	return false
}

// planArcTypes marks sync.WaitGroup and every struct type holding one,
// wherever the program uses them, as arc types; and the local
// WaitGroups whose address is taken as arc handles.
func (t *translator) planArcTypes() {
	t.arcTypes = map[*types.TypeName]bool{}
	t.arcLocals = map[*types.Var]bool{}
	seen := map[types.Type]bool{}
	var walk func(ty types.Type)
	walk = func(ty types.Type) {
		if ty == nil || seen[ty] {
			return
		}
		seen[ty] = true
		switch u := ty.(type) {
		case *types.Named:
			if isWGNamed(u) || wgStruct(u) || t.stdSharedArc(u) {
				t.arcTypes[u.Obj()] = true
				t.rcTypes[u.Obj()] = true
			}
		case *types.Pointer:
			walk(u.Elem())
		case *types.Slice:
			walk(u.Elem())
		case *types.Array:
			walk(u.Elem())
		case *types.Map:
			walk(u.Key())
			walk(u.Elem())
		case *types.Chan:
			walk(u.Elem())
		}
	}
	// only booleans are set, so the order of the maps does not matter
	for _, tv := range t.info.Types {
		walk(tv.Type)
	}
	for _, o := range t.info.Defs {
		if o != nil {
			walk(o.Type())
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			u, ok := n.(*ast.UnaryExpr)
			if !ok || u.Op != token.AND {
				return true
			}
			id, ok := unparen(u.X).(*ast.Ident)
			if !ok {
				return true
			}
			if v, _ := t.info.Uses[id].(*types.Var); v != nil && !t.global(v) && isWGNamed(v.Type()) {
				t.arcLocals[v] = true
			}
			return true
		})
	}
}

// arcElem reports whether ty is *T for an arc type T (a handle).
func (t *translator) arcElem(ty types.Type) bool {
	n := t.rcElem(ty)
	return n != nil && t.arcTypes[n.Obj()]
}

// countingWGExpr reports whether x, of type sync.WaitGroup or
// *sync.WaitGroup, is a counting WaitGroup: a pointer, a field, a
// package-level variable or a local whose address is taken.
func (t *translator) countingWGExpr(x ast.Expr) bool {
	if isPointer(t.typeOf(x)) {
		return true
	}
	switch e := unparen(x).(type) {
	case *ast.SelectorExpr:
		if sel := t.info.Selections[e]; sel != nil {
			return sel.Kind() == types.FieldVal
		}
		v, _ := t.info.Uses[e.Sel].(*types.Var) // pkg.Var
		return v != nil && t.global(v)
	case *ast.Ident:
		v, _ := t.info.Uses[e].(*types.Var)
		return v != nil && (t.global(v) || t.arcLocals[v])
	}
	return false
}

// genCountingWG rewrites the WaitGroup types and declarations of one
// file (decision 4) and go statements calling a method through an arc
// handle (decision 6).
func (t *translator) genCountingWG(f *ast.File) {
	if len(t.arcTypes) == 0 {
		return
	}
	isWGType := func(e ast.Expr) bool {
		tv, ok := t.info.Types[e]
		return ok && tv.IsType() && isWGNamed(tv.Type)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.StructType:
			for _, fld := range e.Fields.List {
				if !isWGType(fld.Type) {
					continue
				}
				if len(fld.Names) == 0 {
					t.errorf(fld.Pos(), "an embedded sync.WaitGroup is not supported: name the field (wg sync.WaitGroup) and call its methods through it (docs/design/0060-shared-waitgroup.md)")
					continue
				}
				t.replaceNode(fld.Type, countingWG)
			}
		case *ast.GenDecl:
			if _, top := t.parent[e].(*ast.File); !top || e.Tok != token.VAR {
				return true
			}
			for _, sp := range e.Specs {
				if vs, ok := sp.(*ast.ValueSpec); ok && vs.Type != nil && isWGType(vs.Type) {
					t.replaceNode(vs.Type, countingWG)
				}
			}
		case *ast.CompositeLit:
			if e.Type != nil && isWGType(e.Type) {
				t.replaceNode(e.Type, countingWG)
			}
		case *ast.DeclStmt:
			gd, ok := e.Decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				return true
			}
			for _, sp := range gd.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, nm := range vs.Names {
					v, _ := t.info.Defs[nm].(*types.Var)
					if v == nil || !t.arcLocals[v] {
						continue
					}
					if len(gd.Specs) != 1 || len(vs.Names) != 1 || len(vs.Values) != 0 {
						t.errorf(nm.Pos(), "the address of WaitGroup %s is taken, so it is shared through an arc handle: declare it alone (var %s sync.WaitGroup) (docs/design/0060-shared-waitgroup.md)", nm.Name, nm.Name)
						continue
					}
					t.replaceNode(e, nm.Name+" := arc("+countingWG+"{})")
					return false
				}
			}
		case *ast.AssignStmt:
			if e.Tok != token.DEFINE || len(e.Lhs) != 1 || len(e.Rhs) != 1 {
				return true
			}
			id, ok := e.Lhs[0].(*ast.Ident)
			if !ok {
				return true
			}
			if v, _ := t.info.Defs[id].(*types.Var); v != nil && t.arcLocals[v] {
				t.replaceNode(e.Rhs[0], "arc("+countingWG+"{})")
				return false
			}
		case *ast.GoStmt:
			t.genGoHandleMethod(e)
		}
		return true
	})
}

// genGoHandleMethod rewrites go h.M(args), M a pointer-receiver method of
// an arc type called through the handle h, to
// go func(_h arc[T], _a1 A1, ...) { _h.M(_a1, ...) }(h, args...): GBC's
// method borrows its receiver, so the goroutine's literal takes the
// handle (cloned by the repair when h is used afterwards) and the
// arguments as parameters, evaluated when the go statement runs, as Go
// does (decision 6). The receiver and arguments must be constants,
// variables or field selections.
func (t *translator) genGoHandleMethod(g *ast.GoStmt) {
	se, ok := unparen(g.Call.Fun).(*ast.SelectorExpr)
	if !ok || !t.goHandleMethod(se) || !simpleArg(se.X) || g.Call.Ellipsis.IsValid() {
		return
	}
	for _, a := range g.Call.Args {
		if !simpleArg(a) {
			return
		}
	}
	sig := t.info.Selections[se].Obj().(*types.Func).Type().(*types.Signature)
	if sig.Variadic() {
		return
	}
	h := t.freshName(g, "gh")
	params := []string{h + " " + t.gbcType(t.typeOf(se.X))}
	var names []string
	for i := 0; i < sig.Params().Len(); i++ {
		a := t.freshName(g, fmt.Sprintf("ga%d_", i+1))
		params = append(params, a+" "+t.gbcType(sig.Params().At(i).Type()))
		names = append(names, a)
	}
	pre := "func(" + strings.Join(params, ", ") + ") { " + h + "." + se.Sel.Name + "(" + strings.Join(names, ", ") + ") }("
	t.insertAt(g.Call.Pos(), pre)
	sep := ""
	if len(g.Call.Args) > 0 {
		sep = ", "
	}
	t.replaceRange(se.X.End(), g.Call.Lparen+1, sep)
}

// goHandleMethod: se is h.M in go h.M(...) with h an arc handle and M a
// pointer-receiver method.
func (t *translator) goHandleMethod(se *ast.SelectorExpr) bool {
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.MethodVal || !t.arcElem(t.typeOf(se.X)) {
		return false
	}
	fn, _ := sel.Obj().(*types.Func)
	if fn == nil || t.funcs[fn] == nil || t.handleMethod(fn) != "" {
		return false // a handle method takes the handle itself: go T_M(h, ...) (M80 T4)
	}
	_, ptr := fn.Type().(*types.Signature).Recv().Type().(*types.Pointer)
	return ptr
}

// simpleArg: e is a constant, a variable or a field selection of one.
func simpleArg(e ast.Expr) bool {
	switch x := unparen(e).(type) {
	case *ast.BasicLit, *ast.Ident:
		return true
	case *ast.SelectorExpr:
		return simpleArg(x.X)
	}
	return false
}

// stdSharedArc reports whether n is a standard-library type marked
// //gbc:shared arc (its package summary's Shared "arc", 0076 decision
// 8): *T is an arc[T] handle in every importer. A package being
// translated decides it from its own directive (sharedarc.go).
func (t *translator) stdSharedArc(n *types.Named) bool {
	p := n.Obj().Pkg()
	if p == nil || t.localPkgs[p] {
		return false
	}
	s := StdSummaries()[p.Path()]
	if s == nil {
		return false
	}
	for _, ts := range s.Types {
		if ts.Name == n.Obj().Name() {
			return ts.Shared == "arc"
		}
	}
	return false
}
