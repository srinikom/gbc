package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Registries (docs/design/0059-package-init-order.md decision 6). A
// package-level map or slice variable whose every write is a
// registration statement (r[k] = v, r = append(r, ...)) in a
// package-level function of its package (no receiver, no type
// parameters; init included), and which those functions use otherwise
// only as len(r) and _, ok := r[k], becomes a GBC //gbc:registry: the
// directive is written above its declaration and the writes pass
// through. GBC checks the rest on the whole program: rule W (the
// registration functions run only during package initialization) and
// rule R (every read runs after main starts). Inferred for unexported
// variables declared alone, written neither by an init function (0043
// and 0055 handle those) nor by a once function; //gbc:registry in Go
// source pins it (also for an exported variable, or one an init
// writes): a pinned variable without the shape is an error naming the
// write.

// planRegistries returns the variables of order that can be registries
// and those //gbc:registry pins, with writes (by variable) the write
// sites planGlobals found. It reports pinned variables without the
// shape.
func (t *translator) planRegistries(order []*types.Var, writes map[*types.Var][]*ast.Ident) (map[*types.Var]bool, map[*types.Var]bool) {
	pinned := map[*types.Var]int{} // directive index
	for i, d := range t.directives {
		if d.Name != "registry" {
			continue
		}
		vs, ok := d.Node.(*ast.ValueSpec)
		if !ok {
			continue
		}
		t.dirUsed[i] = true
		if len(vs.Names) != 1 {
			t.dirErrorf(d, "declare the registry on its own (one variable per declaration)")
			continue
		}
		if v, ok := t.info.Defs[vs.Names[0]].(*types.Var); ok && t.global(v) {
			pinned[v] = i
		} else {
			t.dirErrorf(d, "applies to a package-level variable")
		}
	}
	out := map[*types.Var]bool{}
	for _, v := range order {
		i, pin := pinned[v]
		why := t.registryShape(v, writes[v], pin)
		switch {
		case why == "":
			out[v] = true
		case pin:
			t.dirErrorf(t.directives[i], "%s cannot be a registry: %s", v.Name(), why)
			out[v] = true // reported: no second error
		}
	}
	// a pinned variable nothing writes is a registry too (it stays empty)
	var rest []*types.Var
	for v := range pinned {
		if len(writes[v]) == 0 {
			rest = append(rest, v)
		}
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Pos() < rest[j].Pos() })
	for _, v := range rest {
		if why := t.registryShape(v, nil, true); why != "" {
			t.dirErrorf(t.directives[pinned[v]], "%s cannot be a registry: %s", v.Name(), why)
		}
		out[v] = true
	}
	pins := map[*types.Var]bool{}
	for v := range pinned {
		pins[v] = true
	}
	return out, pins
}

// registryShape returns why v is not a registry, or "".
func (t *translator) registryShape(v *types.Var, writes []*ast.Ident, pinned bool) string {
	switch v.Type().Underlying().(type) {
	case *types.Map, *types.Slice:
	default:
		return "it is not a map or slice"
	}
	if !pinned && v.Exported() {
		return "it is exported"
	}
	if !pinned && t.onceReasons[v] != "" {
		return "a once function writes it" // 0055's rejection names why
	}
	node, _, _ := t.declOf(v)
	if spec, ok := node.(*ast.ValueSpec); !ok || len(spec.Names) != 1 {
		return "it is not declared on its own"
	}
	if !pinned && len(writes) == 0 {
		return "nothing writes it"
	}
	// the registration functions: those writing v
	funcs := map[*ast.FuncDecl]bool{}
	for _, id := range writes {
		fd := t.enclosingFunc(id)
		if fd == nil || t.insideFuncLit(id, fd) {
			return "it is written at " + t.origAt(id.Pos()) + " outside a package-level function"
		}
		if fd.Recv != nil || fd.Type.TypeParams != nil && len(fd.Type.TypeParams.List) > 0 {
			return "it is written at " + t.origAt(id.Pos()) + " by a method or generic function"
		}
		if fn, ok := t.info.Defs[fd.Name].(*types.Func); !ok || fn.Pkg() != v.Pkg() {
			return "it is written at " + t.origAt(id.Pos()) + " outside its package"
		}
		// an init writing it is 0043/0055's case (the init becomes the
		// initializer, or the rejection names why it cannot); pinned,
		// an init may register
		if fd.Name.Name == "init" && !pinned {
			return "it is written by an init function"
		}
		funcs[fd] = true
	}
	// every use of v in them is a registration statement, len(v) or a
	// membership test
	for _, id := range t.uses[v] {
		fd := t.enclosingFunc(id)
		if fd == nil || !funcs[fd] || t.insideFuncLit(id, fd) {
			continue
		}
		if !t.registryForm(id, v) {
			return "it is used at " + t.origAt(id.Pos()) + " other than by r[k] = v, r = append(r, ...), len(r) or _, ok := r[k]"
		}
	}
	return ""
}

// registryForm reports whether the use id of v is part of a
// registration statement, len(v) or _, ok := v[k].
func (t *translator) registryForm(id *ast.Ident, v *types.Var) bool {
	isV := func(e ast.Expr) bool {
		x, ok := unparen(e).(*ast.Ident)
		return ok && t.info.Uses[x] == types.Object(v)
	}
	var n ast.Node = id
	for {
		p, ok := t.parent[n].(*ast.ParenExpr)
		if !ok {
			break
		}
		n = p
	}
	switch p := t.parent[n].(type) {
	case *ast.IndexExpr:
		if p.X != n {
			return false
		}
		switch s := t.parent[p].(type) {
		case *ast.AssignStmt:
			// v[k] = x
			if s.Tok == token.ASSIGN && len(s.Lhs) == 1 && len(s.Rhs) == 1 && s.Lhs[0] == ast.Expr(p) {
				return true
			}
			// _, ok := v[k]
			if len(s.Lhs) == 2 && len(s.Rhs) == 1 && s.Rhs[0] == ast.Expr(p) {
				if b, ok := s.Lhs[0].(*ast.Ident); ok && b.Name == "_" {
					_, isMap := v.Type().Underlying().(*types.Map)
					return isMap
				}
			}
		}
	case *ast.AssignStmt:
		// v = append(v, ...)
		if p.Tok == token.ASSIGN && len(p.Lhs) == 1 && len(p.Rhs) == 1 && p.Lhs[0] == n {
			call, ok := unparen(p.Rhs[0]).(*ast.CallExpr)
			return ok && t.isBuiltinCall(call, "append") && len(call.Args) >= 1 && isV(call.Args[0]) && !call.Ellipsis.IsValid()
		}
	case *ast.CallExpr:
		if t.isBuiltinCall(p, "len") && len(p.Args) == 1 && p.Args[0] == n {
			return true
		}
		// the first argument of v = append(v, ...)
		if t.isBuiltinCall(p, "append") && len(p.Args) >= 1 && p.Args[0] == n {
			if s, ok := t.parent[p].(*ast.AssignStmt); ok && s.Tok == token.ASSIGN && len(s.Lhs) == 1 && len(s.Rhs) == 1 && s.Rhs[0] == ast.Expr(p) && isV(s.Lhs[0]) && !p.Ellipsis.IsValid() {
				return true
			}
		}
	}
	return false
}

// isBuiltinCall reports whether call calls the builtin name.
func (t *translator) isBuiltinCall(call *ast.CallExpr, name string) bool {
	id, ok := unparen(call.Fun).(*ast.Ident)
	if !ok || id.Name != name {
		return false
	}
	_, ok = t.info.Uses[id].(*types.Builtin)
	return ok
}

// genRegistries writes //gbc:registry above the registries declared in
// file f that have no directive yet.
func (t *translator) genRegistries(f *ast.File) {
	var vs []*types.Var
	for v := range t.registries {
		vs = append(vs, v)
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Pos() < vs[j].Pos() })
	for _, v := range vs {
		node, _, _ := t.declOf(v)
		spec, ok := node.(*ast.ValueSpec)
		if !ok || t.fileIndex(spec.Pos()) != t.fileIndex(f.Pos()) || t.registryPinned(spec) {
			continue
		}
		if gd, ok := t.parent[spec].(*ast.GenDecl); ok && !gd.Lparen.IsValid() {
			t.insertAt(gd.Pos(), "//gbc:registry\n")
		} else {
			t.insertAt(spec.Pos(), "//gbc:registry\n\t")
		}
	}
}

func (t *translator) registryPinned(spec *ast.ValueSpec) bool {
	for _, d := range t.directives {
		if d.Name == "registry" && d.Node == ast.Node(spec) {
			return true
		}
	}
	return false
}
