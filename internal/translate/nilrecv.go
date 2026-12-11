package translate

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Nil-able receivers and parameters (docs/design/0058-nilable-receivers.md
// decisions 2 and 4): a pointer receiver compared with nil in its
// method's body, and a pointer parameter compared with nil that 0043
// decision 4 does not fold (M37's ref[*T]/mut[*T]), become nil-able
// references ref[T, nil] / mut[T, nil]. GBC's nil-test analysis
// (internal/borrow/nilable.go) then checks that every use through them
// is dominated by a test, as Go's code does when it relies on a nil
// receiver; callers pass nil boxes, &x, references and nil.

// planNilable marks the nil-able receivers and parameters once modes are
// final. A parameter keeps M37's box form when it is not a pointer to a
// struct (GBC's nil-able references refer to structs) or borrows with a
// named lifetime.
func (t *translator) planNilable() {
	t.nilable = map[*types.Var]bool{}
	// functions used other than by a call of their name (function
	// values, also those a library call takes as handlers)
	notCalled := map[*types.Func]bool{}
	for id, obj := range t.info.Uses {
		if fn, ok := obj.(*types.Func); ok && !t.calledName(id) {
			notCalled[fn.Origin()] = true
		}
	}
	for _, fn := range t.funcList {
		fd := t.funcs[fn]
		if fd.Recv != nil {
			for _, fl := range fd.Recv.List {
				for _, n := range fl.Names {
					v, _ := t.info.Defs[n].(*types.Var)
					if v == nil || !t.nilableTarget(v) {
						continue
					}
					if m, ok := t.modes[v]; ok && (m == mRef || m == mMut) && t.comparedWithNil(v) {
						t.nilable[v] = true
					}
				}
			}
		}
		// A parameter the body never uses is nil-able too (maintenance
		// fix of 2026-12-11): Go passes a nil pointer to it without a
		// dereference, so GBC lends the box (&p, nil when p is) rather
		// than its pointee (&*p, which panics on nil). Only for functions
		// called by name: a method may implement an interface and a
		// function value must match its func type, whose parameters are
		// not nil-able. Not when lowering the standard library, whose
		// !gbc twins (stub bodies with unused parameters) must keep the
		// modes their gbc files declare.
		unusedOK := t.opts.StdPath == "" && fd.Recv == nil && !t.valueFuncs[fn] && !notCalled[fn]
		for _, fl := range fd.Type.Params.List {
			for _, n := range fl.Names {
				v, _ := t.info.Defs[n].(*types.Var)
				if v == nil || !t.nilableTarget(v) {
					continue
				}
				unused := unusedOK && len(t.uses[v]) == 0
				if _, life := t.lifeParams[v]; life || !t.comparedWithNil(v) && !unused {
					continue // M37's box form: only a field of it is compared
				}
				switch t.modes[v] {
				case mRefBox:
					t.modes[v], t.nilable[v] = mRef, true
				case mMutBox:
					t.modes[v], t.nilable[v] = mMut, true
				case mRef, mMut:
					if unused {
						t.nilable[v] = true
					}
				}
			}
		}
	}
}

// comparedWithNil reports whether v itself (not a field reached through
// it) is compared with nil somewhere.
func (t *translator) comparedWithNil(v *types.Var) bool {
	for _, id := range t.uses[v] {
		var n ast.Node = id
		for {
			p, ok := t.parent[n].(*ast.ParenExpr)
			if !ok {
				break
			}
			n = p
		}
		b, ok := t.parent[n].(*ast.BinaryExpr)
		if ok && (b.Op == token.EQL || b.Op == token.NEQ) && (isNilExpr(t, b.X) || isNilExpr(t, b.Y)) {
			return true
		}
	}
	return false
}

// nilableTarget reports whether v is a Go *T, T a struct type, that
// GBC lowers to a box (not an rc handle or a library pointer).
func (t *translator) nilableTarget(v *types.Var) bool {
	p, ok := v.Type().(*types.Pointer)
	if !ok || !t.isBox(v.Type()) || t.rcElem(v.Type()) != nil {
		return false
	}
	_, st := p.Elem().Underlying().(*types.Struct)
	return st
}

// nilableType appends GBC's nil marker to a rendered ref[T]/mut[T].
func nilableType(pt string) string {
	if !strings.HasSuffix(pt, "]") || !(strings.HasPrefix(pt, "ref[") || strings.HasPrefix(pt, "mut[")) {
		return pt
	}
	return strings.TrimSuffix(pt, "]") + ", nil]"
}

// nilableParam reports whether argument i of call is passed for a
// nil-able parameter of a function of this package or of the standard
// library (gif.Encode's o, M82 T5).
func (t *translator) nilableParam(call *ast.CallExpr, i int) bool {
	fn := t.calleeFunc(call)
	if fn != nil && t.funcs[fn] == nil && t.libraryCall(call) {
		if s := stdSigFor(qualifiedName(fn)); s != nil {
			return i < len(s.nilParam) && s.nilParam[i]
		}
		return false
	}
	if fn == nil || t.funcs[fn] == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || i >= sig.Params().Len() || sig.Variadic() && i >= sig.Params().Len()-1 {
		return false
	}
	return t.nilable[sig.Params().At(i)]
}

// adaptNilArg makes argument a fit a nil-able parameter of mode m (mRef
// or mMut): nil, &x, mut(x) and references pass as they are (GBC
// converts them); a box is lent as a borrow of the box variable (&p,
// mut(p)), whose pointee GBC passes, nil when p is nil.
func (t *translator) adaptNilArg(a ast.Expr, m mode) bool {
	ty := t.typeOf(a)
	x := unparen(a)
	if isNilExpr(t, x) {
		return true
	}
	if !t.isBox(ty) {
		return false
	}
	pre, post := "&", ""
	if m == mMut {
		pre, post = "mut(", ")"
	}
	if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
		if _, lit := unparen(u.X).(*ast.CompositeLit); !lit {
			if v := t.varOf(u.X); v != nil {
				if _, b := t.borrowMode(v); b {
					t.replaceNode(a, t.srcOf(u.X)) // &x of a reference: the reference
					t.markHandled(u.X)
					return true
				}
			}
			if m == mMut {
				t.replaceRange(u.Pos(), u.X.Pos(), "mut(")
				t.insertAt(u.End(), ")")
			}
			return true
		}
	}
	av := t.varOf(x)
	if _, b := t.borrowMode(av); b {
		return true // a reference (ref[T], ref[*T], nil-able): converted
	}
	if av != nil && t.valueVars[av] != nil {
		t.wrapNode(a, pre, post, lvAdapt) // a value in GBC (0052 decision 3)
		return true
	}
	if t.addressable(x) {
		t.wrapNode(a, pre, post, lvAdapt)
	} else if t.hoist(a) != "" {
		t.wrapNode(a, pre, post, lvAdapt)
	}
	return true
}

// genNilAssigns lends a box assigned to a nil-able receiver: Go's
// t = o and t = t.next copy a pointer; GBC borrows the box variable
// (t = &o, t = &t.next), whose pointee, nil when the box is, the
// receiver then refers to. Only places can be lent this way: a box
// computed by the statement would die with it.
func (t *translator) genNilAssigns(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || as.Tok != token.ASSIGN || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, l := range as.Lhs {
			v := t.varOf(unparen(l))
			if v == nil || !t.nilable[v] {
				continue
			}
			r := as.Rhs[i]
			x := unparen(r)
			if isNilExpr(t, x) || !t.isBox(t.typeOf(r)) {
				continue
			}
			if _, b := t.borrowMode(t.varOf(x)); b {
				continue // another reference: converted
			}
			if u, ok := x.(*ast.UnaryExpr); ok && u.Op == token.AND {
				continue // &x: a ref[T]
			}
			if !t.addressable(x) {
				continue // left to GBC's type check
			}
			if t.modes[v] == mMut {
				t.wrapNode(r, "mut(", ")", lvAdapt)
			} else {
				t.wrapNode(r, "&", "", lvAdapt)
			}
		}
		return true
	})
}
