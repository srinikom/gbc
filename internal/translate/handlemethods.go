package translate

import (
	"go/ast"
	"go/types"
)

// Handle methods (M48 T10, with //gbc:shared and //gbc:weak): a method
// of an rc type whose receiver is used as a handle — stored (kid.parent
// = n), returned, passed as a *T or compared with nil — cannot keep a
// borrowed ref[T]/mut[T] receiver, and GBC has no methods on
// rc[cell[T]]. It becomes a function taking the handle, T_M(n
// rc[cell[T]], ...), and its calls x.M(...) become T_M(x, ...) (the
// repair clones x when it is used afterwards). Such a method cannot be
// used as a method value or to satisfy an interface (GBC reports the
// missing method).

// handleRecv: v is the receiver of a method of an rc type that is used
// as a handle.
func (t *translator) handleRecv(v *types.Var) bool {
	p, ok := v.Type().(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := p.Elem().(*types.Named)
	if !ok || !t.rcTypes[n.Obj()] || !t.isReceiver(v) {
		return false
	}
	// a receiver passed to a handle method makes its method one (M80
	// T4); in a cycle of such calls, a method being decided is not one
	// yet (the least fixpoint)
	if t.handleVisiting[v] {
		return false
	}
	if t.handleVisiting == nil {
		t.handleVisiting = map[*types.Var]bool{}
	}
	t.handleVisiting[v] = true
	defer delete(t.handleVisiting, v)
	return t.effects(v)&(effEscape|effNil|effReassign) != 0
}

// handleMethod returns the function name of fn when it is a handle
// method ("" otherwise).
func (t *translator) handleMethod(fn *types.Func) string {
	fd := t.funcs[fn]
	if fd == nil || fd.Recv == nil || len(fd.Recv.List[0].Names) == 0 {
		return ""
	}
	v, _ := t.info.Defs[fd.Recv.List[0].Names[0]].(*types.Var)
	if v == nil || !t.handleRecv(v) {
		return ""
	}
	return t.rcElem(v.Type()).Obj().Name() + "_" + fn.Name()
}

// genHandleMethods rewrites one file's handle methods and their calls.
func (t *translator) genHandleMethods(f *ast.File) {
	if len(t.rcTypes) == 0 {
		return
	}
	ast.Inspect(f, func(nd ast.Node) bool {
		switch e := nd.(type) {
		case *ast.FuncDecl:
			fn, _ := t.info.Defs[e.Name].(*types.Func)
			name := ""
			if fn != nil {
				name = t.handleMethod(fn)
			}
			if name == "" {
				return true
			}
			recv := e.Recv.List[0]
			param := recv.Names[0].Name + " " + t.gbcType(t.typeOf(recv.Type))
			if e.Type.Params.NumFields() > 0 {
				param += ", "
			}
			t.replaceRange(e.Recv.Pos(), e.Name.End(), name)
			t.insertAt(e.Type.Params.Opening+1, param)
		case *ast.CallExpr:
			se, ok := e.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			sel := t.info.Selections[se]
			if sel == nil || sel.Kind() != types.MethodVal {
				return true
			}
			fn, _ := sel.Obj().(*types.Func)
			name := ""
			if fn != nil {
				name = t.handleMethod(fn)
			}
			if name == "" {
				return true
			}
			sep := ""
			if len(e.Args) > 0 {
				sep = ", "
			}
			t.insertAt(se.X.Pos(), name+"(")
			t.replaceRange(se.X.End(), e.Lparen+1, sep)
		case *ast.SelectorExpr:
			// a method value of a handle method
			if sel := t.info.Selections[e]; sel != nil && sel.Kind() == types.MethodVal {
				if c, ok := t.parent[e].(*ast.CallExpr); ok && c.Fun == ast.Expr(e) {
					return true
				}
				if fn, _ := sel.Obj().(*types.Func); fn != nil && t.handleMethod(fn) != "" {
					t.errorf(e.Pos(), "%s keeps its receiver (a //gbc:shared handle), so it cannot be used as a method value", t.srcOf(e))
				}
			}
		}
		return true
	})
}
