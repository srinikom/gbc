package translate

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

// //gbc:weak on a field (docs/design/0040-go-source-mode.md decision 4,
// M48 T10): a back pointer (parent, prev) of type *T becomes
// weak[cell[T]], so a parent and child (or neighbours in a list) do not
// keep each other alive. T is shared (rc[cell[T]], as with //gbc:shared,
// implied when not marked). Reading the field upgrades it: a new strong
// handle, or nil once no strong handle is left (where Go's pointer would
// keep the object alive: a class 2 difference only for programs that
// drop every other reference to the parent). Writing it stores weak(p),
// and nil the zero weak handle.

// planWeak records the weak fields and makes their element types shared.
func (t *translator) planWeak() {
	t.weakFields = map[*types.Var]*types.Named{}
	t.weakTypes = map[ast.Expr]bool{}
	for i, d := range t.directives {
		f, ok := d.Node.(*ast.Field)
		if !ok || d.Name != "weak" || len(f.Names) == 0 {
			continue
		}
		v, _ := t.info.Defs[f.Names[0]].(*types.Var)
		if v == nil {
			continue
		}
		p, _ := v.Type().(*types.Pointer)
		n, _ := p.Elem().(*types.Named)
		if n == nil || !t.local(n.Obj().Pkg()) {
			t.dirErrorf(d, "%s must point to a struct type of this module", f.Names[0].Name)
			continue
		}
		if _, ok := n.Underlying().(*types.Struct); !ok {
			t.dirErrorf(d, "%s must point to a struct type", f.Names[0].Name)
			continue
		}
		if len(f.Names) > 1 {
			t.dirErrorf(d, "declare %s on a line of its own", f.Names[0].Name)
			continue
		}
		if t.syncTypes[n.Obj()] {
			t.dirErrorf(d, "%s is //gbc:shared sync: GBC has no weak handles for arc", n.Obj().Name())
			continue
		}
		t.rcTypes[n.Obj()] = true
		t.weakFields[v] = n
		t.weakTypes[f.Type] = true
		t.dirUsed[i] = true
	}
}

// weakField returns the element type when e selects a weak field.
func (t *translator) weakField(e ast.Expr) *types.Named {
	se, ok := unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.FieldVal {
		return nil
	}
	v, _ := sel.Obj().(*types.Var)
	return t.weakFields[v]
}

// genWeak rewrites one file's weak fields: types, stores and reads.
func (t *translator) genWeak(f *ast.File) {
	if len(t.weakFields) == 0 {
		return
	}
	stored := map[ast.Expr]bool{} // selectors written (not read)
	store := func(n *types.Named, val ast.Expr) {
		if id, ok := unparen(val).(*ast.Ident); ok && id.Name == "nil" {
			t.replaceNode(val, t.weakZeroHelper(n)+"()")
			return
		}
		t.wrapNode(val, "weak(", ")", lvClone+2)
	}
	ast.Inspect(f, func(nd ast.Node) bool {
		switch e := nd.(type) {
		case *ast.Field:
			if t.weakTypes[e.Type] {
				n := t.weakFields[t.info.Defs[e.Names[0]].(*types.Var)]
				t.replaceNode(e.Type, "weak[cell["+t.gbcType(n)+"]]")
			}
		case *ast.AssignStmt:
			if len(e.Lhs) != len(e.Rhs) {
				return true
			}
			for i, l := range e.Lhs {
				if n := t.weakField(l); n != nil {
					if e.Tok != token.ASSIGN {
						t.errorf(l.Pos(), "%s is //gbc:weak: assign it with =", t.srcOf(l))
						continue
					}
					stored[unparen(l)] = true
					store(n, e.Rhs[i])
				}
			}
		case *ast.CompositeLit:
			for _, el := range e.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				v, _ := t.info.Uses[key].(*types.Var)
				if n := t.weakFields[v]; n != nil {
					store(n, kv.Value)
				}
			}
		}
		return true
	})
	ast.Inspect(f, func(nd ast.Node) bool {
		se, ok := nd.(*ast.SelectorExpr)
		if !ok || stored[se] {
			return true
		}
		n := t.weakField(se)
		if n == nil || t.weakStep(se) {
			return true
		}
		if u, ok := t.parent[se].(*ast.UnaryExpr); ok && u.Op == token.AND {
			t.errorf(u.Pos(), "%s is //gbc:weak: its address cannot be taken", t.srcOf(se))
			return true
		}
		// a read: a new strong handle, or nil (lvDeref: inside the
		// .Borrow() the rc rewrite adds to a selector on the result)
		t.wrapNode(se, t.weakUpHelper(n)+"(&", ")", lvDeref)
		return true
	})
}

// weakStep: se is the step p.f of "for ...; p = p.f", which the rc
// rewrite replaces with a helper (rcStepHelper; it upgrades weak fields).
func (t *translator) weakStep(se *ast.SelectorExpr) bool {
	as, ok := t.parent[se].(*ast.AssignStmt)
	if !ok || len(as.Rhs) != 1 || unparen(as.Rhs[0]) != ast.Expr(se) {
		return false
	}
	fs, ok := t.parent[as].(*ast.ForStmt)
	return ok && fs.Post == ast.Stmt(as) && t.srcOf(se.X) == t.srcOf(as.Lhs[0])
}

// weakUpHelper generates "func _weak_T(w ref[weak[cell[T]]])
// rc[cell[T]] { p, _ := w.Upgrade(); return p }".
func (t *translator) weakUpHelper(n *types.Named) string {
	name := "_weak_" + n.Obj().Name()
	ct := "cell[" + t.gbcType(n) + "]"
	t.addHelper(name, fmt.Sprintf("func %s(w ref[weak[%s]]) rc[%s] {\n\tp, _ := w.Upgrade()\n\treturn p\n}\n", name, ct, ct))
	return name
}

// weakZeroHelper generates "func _noweak_T() weak[cell[T]]" (nil is not
// a weak value in GBC).
func (t *translator) weakZeroHelper(n *types.Named) string {
	name := "_noweak_" + n.Obj().Name()
	ct := "cell[" + t.gbcType(n) + "]"
	t.addHelper(name, fmt.Sprintf("func %s() weak[%s] {\n\tvar w weak[%s]\n\treturn w\n}\n", name, ct, ct))
	return name
}

// keepWeakTargets: a local (or parameter) holding a handle to an object
// of a //gbc:weak target type keeps it until the end of its scope (the
// human's decision, 2026-12-06; docs/design/0040-go-source-mode.md T10
// amendment). A call that takes the handle (a handle method's receiver,
// an owned *T parameter of a function of the program) gets a clone of
// it instead of the moved handle, so the object outlives the call even
// at the variable's last use and weak links to it still read it, as
// Go's pointers do. Calls that borrow the value need nothing.
func (t *translator) keepWeakTargets() {
	if len(t.weakFields) == 0 {
		return
	}
	targets := map[*types.TypeName]bool{}
	for _, n := range t.weakFields {
		targets[n.Obj()] = true
	}
	keep := func(e ast.Expr) {
		e = unparen(e)
		v := t.varOf(e)
		if v == nil || t.global(v) || t.clones[e] {
			return
		}
		if n := t.rcElem(v.Type()); n == nil || !targets[n.Obj()] {
			return
		}
		if _, borrowed := t.borrowMode(v); borrowed {
			return
		}
		t.clones[e] = true
	}
	for _, f := range t.files {
		ast.Inspect(f, func(nd ast.Node) bool {
			call, ok := nd.(*ast.CallExpr)
			if !ok {
				return true
			}
			if se, ok := unparen(call.Fun).(*ast.SelectorExpr); ok {
				if sel := t.info.Selections[se]; sel != nil && sel.Kind() == types.MethodVal {
					if fn, _ := sel.Obj().(*types.Func); fn != nil && t.handleMethod(fn) != "" {
						keep(se.X)
					}
				}
			}
			fn := t.funcOf(call.Fun)
			if fn == nil || call.Ellipsis.IsValid() {
				return true
			}
			fd := t.funcs[fn.Origin()]
			if fd == nil {
				return true
			}
			ps := t.paramVars(fd)
			for i, a := range call.Args {
				if i >= len(ps) || ps[i] == nil {
					break
				}
				if _, borrowed := t.borrowMode(ps[i]); !borrowed && t.rcElem(ps[i].Type()) != nil {
					keep(a)
				}
			}
			return true
		})
	}
}
