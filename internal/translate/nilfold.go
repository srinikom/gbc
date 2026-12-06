package translate

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Nil comparisons of references (docs/design/0043-translator-corpus-gaps.md
// decision 4): a pointer field of a borrowing struct is ref[T] / mut[T],
// never nil, and the translator accepts only &x, &x.f and &x[i] stored in
// it (a nil or any other pointer stored, a field left unset, a zero value
// are rejected, lifetimes.go), so comparing it with nil is a constant:
// p.f == nil is false and p.f != nil is true. Views (slices) keep their
// rejection: Go tells a nil slice from an empty one. A pointer receiver
// compared with nil stays rejected: Go calls a method on a nil pointer,
// GBC panics when it borrows the receiver, so the comparison is not
// constant in Go (decision needed, progress Blockers). A pointer
// parameter of an unexported function that every call passes a pointer
// that cannot be nil is a reference too, and folds the same way.

// nilFoldOperand reports whether e, compared with nil, is a reference
// that cannot be nil.
func (t *translator) nilFoldOperand(e ast.Expr) bool {
	e = unparen(e)
	if _, ptr := t.typeOf(e).Underlying().(*types.Pointer); !ptr {
		return false
	}
	if x, ok := e.(*ast.SelectorExpr); ok {
		bs, fi := t.borrowField(x)
		return bs != nil && (bs.fields[fi] == mRef || bs.fields[fi] == mMut)
	}
	if id, ok := e.(*ast.Ident); ok {
		v, _ := t.info.Uses[id].(*types.Var)
		m, ok := t.borrowMode(v)
		return ok && (m == mRef || m == mMut) && !t.isReceiver(v) && t.neverNilParam(v)
	}
	return false
}

// neverNilParam reports whether v is a pointer parameter of a package
// function that every call passes a pointer that cannot be nil (&x,
// &T{...}, new(T), or a reference that cannot be nil), the function being
// used only by calls. Its comparisons with nil are constants (0043
// decision 4): in GBC it is a reference.
func (t *translator) neverNilParam(v *types.Var) bool {
	if v == nil {
		return false
	}
	if r, ok := t.neverNil[v]; ok {
		return r
	}
	t.neverNil[v] = false // a recursive call passing the parameter on
	r := t.neverNilParamUncached(v)
	t.neverNil[v] = r
	return r
}

func (t *translator) neverNilParamUncached(v *types.Var) bool {
	if _, ptr := v.Type().Underlying().(*types.Pointer); !ptr {
		return false
	}
	var fn *types.Func
	idx := -1
	for _, f := range t.funcList {
		sig := f.Type().(*types.Signature)
		for i := 0; i < sig.Params().Len(); i++ {
			if sig.Params().At(i) == v {
				fn, idx = f, i
			}
		}
	}
	if fn == nil || fn.Exported() || fn.Type().(*types.Signature).Variadic() && idx == fn.Type().(*types.Signature).Params().Len()-1 {
		return false
	}
	calls := 0
	for id, o := range t.info.Uses {
		if o != fn {
			continue
		}
		var callee ast.Node = id
		if sel, ok := t.parent[id].(*ast.SelectorExpr); ok && sel.Sel == id {
			callee = sel
		}
		call, ok := t.parent[callee].(*ast.CallExpr)
		if !ok || call.Fun != callee || call.Ellipsis.IsValid() || idx >= len(call.Args) {
			return false
		}
		if !t.neverNilArg(call.Args[idx]) {
			return false
		}
		calls++
	}
	return calls > 0
}

// neverNilArg reports whether a pointer argument cannot be nil.
func (t *translator) neverNilArg(a ast.Expr) bool {
	a = unparen(a)
	switch x := a.(type) {
	case *ast.UnaryExpr:
		return x.Op == token.AND
	case *ast.CallExpr:
		if id, ok := unparen(x.Fun).(*ast.Ident); ok {
			_, builtin := t.info.Uses[id].(*types.Builtin)
			return builtin && id.Name == "new"
		}
		return false
	}
	return t.nilFoldOperand(a)
}

// genNilFolds replaces the comparisons with nil of references that cannot
// be nil by their constant value.
func (t *translator) genNilFolds(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		b, ok := n.(*ast.BinaryExpr)
		if !ok || b.Op != token.EQL && b.Op != token.NEQ {
			return true
		}
		var other ast.Expr
		switch {
		case isNilExpr(t, b.Y):
			other = b.X
		case isNilExpr(t, b.X):
			other = b.Y
		default:
			return true
		}
		if !t.nilFoldOperand(other) {
			if id, ok := unparen(other).(*ast.Ident); ok {
				if v, _ := t.info.Uses[id].(*types.Var); v != nil && t.isReceiver(v) && !t.nilable[v] {
					if m, ok := t.borrowMode(v); ok && (m == mRef || m == mMut) {
						t.errorf(b.Pos(), "the receiver %s is compared with nil: GBC borrows a method's receiver, which is never nil, and calling a method on a nil pointer panics in GBC where Go calls it", id.Name)
					}
				}
			}
			return true
		}
		val := "false"
		if b.Op == token.NEQ {
			val = "true"
		}
		t.markHandled(b)
		t.replaceNode(b, val)
		return false
	})
}
