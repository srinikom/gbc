package ir

import (
	"go/ast"

	"gbc/internal/types"
)

// Synchronization and shared ownership (docs/design/0011-sync.md,
// docs/design/0012-shared-ownership.md).
//
// Builtins:
//   wrap(v)            mutex/rwmutex/cell holding v (moved)
//   rcnew(v), arcnew(v) a new shared handle owning v
//   weak(r)            a weak handle (reads the rc handle r)
//   lock(ref), rlock(ref), cborrow(ref), cborrowmut(ref)
//                      guards: they consume a shared reference to the
//                      mutex/cell, so a guard holds the loan on it
//   unguard(g)         destroys the moved guard g (Unlock/RUnlock/Release)
//   upgrade(w)         (rc, ok) from a weak handle (reads w)
//   once.do(o, f)      runs f at most once (reads the once cell o)
//   onceget(ref)       a reference to a once cell's value
//   oncepeek(ref)      the same, or a static zero value before Do finished
//   oncegetmut(mutref) a mutable reference to a once cell's value
//   atomic.<M>(a, ...) atomic methods (read the atomic place a)

func (b *builder) wrapCtor(e *ast.CallExpr, name string, t *types.Type) Rvalue {
	a := e.Args[0]
	switch name {
	case "weak":
		p := b.placeOrTemp(a)
		at := b.typeOf(a)
		if at.Kind == types.Ref || at.Kind == types.MutRef {
			p = p.WithProj(Proj{Kind: ProjDeref})
			at = at.Elem
		}
		return &Builtin{Name: "weak", Args: []Operand{{Kind: OpRead, Place: p, Type: at}}, Type: t}
	case "rc":
		return &Builtin{Name: "rcnew", Args: []Operand{b.exprTo(a, types.Under(t).Elem)}, Type: t}
	case "arc":
		return &Builtin{Name: "arcnew", Args: []Operand{b.exprTo(a, types.Under(t).Elem)}, Type: t}
	}
	return &Builtin{Name: "wrap", Args: []Operand{b.exprTo(a, types.Under(t).Elem)}, Type: t}
}

func (b *builder) syncCall(e *ast.CallExpr, ci *types.CallInfo) Rvalue {
	t := b.typeOf(e)
	u := ci.ElemTyp
	if u.Kind == types.Guard {
		// g.Unlock() / g.RUnlock() / g.Release(): move the guard out and
		// destroy it
		p := b.place(ci.Recv)
		return &Builtin{Name: "unguard", Args: []Operand{{Kind: OpMove, Place: p, Type: u}}, Type: types.TVoid}
	}
	recv := b.derefAll(b.placeOrTemp(ci.Recv))
	switch ci.Name {
	case "Lock", "LockChecked", "RLock", "Borrow", "BorrowMut":
		name := map[string]string{"Lock": "lock", "LockChecked": "lockchecked", "RLock": "rlock", "Borrow": "cborrow", "BorrowMut": "cborrowmut"}[ci.Name]
		rt := types.NewRef(u)
		tmp := b.temp(rt, e.Pos())
		b.assign(Place{Local: tmp}, &Ref{Place: recv, Pos: e.Pos()}, true, e.Pos())
		return &Builtin{Name: name, Args: []Operand{placeOp(Place{Local: tmp}, rt)}, Type: t}
	case "Get", "Peek":
		// once[T].Get(), Peek(): a reference to the value (Peek: or to
		// a static zero value before Do finished), holding the loan on
		// the once cell (0072 decision 1)
		rt := types.NewRef(u)
		tmp := b.temp(rt, e.Pos())
		b.assign(Place{Local: tmp}, &Ref{Place: recv, Pos: e.Pos()}, true, e.Pos())
		return &Builtin{Name: map[string]string{"Get": "onceget", "Peek": "oncepeek"}[ci.Name], Args: []Operand{placeOp(Place{Local: tmp}, rt)}, Type: t}
	case "GetMut":
		// once[T].GetMut(): a mutable reference to the value through an
		// exclusive loan on the cell (0072 decision 1d)
		rt := types.NewMutRef(u)
		tmp := b.temp(rt, e.Pos())
		b.assign(Place{Local: tmp}, &Ref{Mut: true, Place: recv, Pos: e.Pos()}, true, e.Pos())
		return &Builtin{Name: "oncegetmut", Args: []Operand{placeOp(Place{Local: tmp}, rt)}, Type: t}
	case "Do":
		// once[T].Do(f): a shared read of the cell for the call; f is
		// borrowed for the call
		return &Builtin{Name: "once.do", Args: []Operand{{Kind: OpRead, Place: recv, Type: u}, b.argTo(e.Args[0], ci.Sig)}, Type: types.TVoid}
	case "Upgrade":
		return &Builtin{Name: "upgrade", Args: []Operand{{Kind: OpRead, Place: recv, Type: u}}, Type: t}
	}
	if u.Kind == types.CountWG {
		// Add/Done/Wait of a counting WaitGroup (0060): a shared read of
		// the receiver for the call
		args := []Operand{{Kind: OpRead, Place: recv, Type: u}}
		for _, a := range e.Args {
			args = append(args, b.exprTo(a, types.TInt))
		}
		return &Builtin{Name: "cwg." + ci.Name, Args: args, Type: types.TVoid}
	}
	args := []Operand{{Kind: OpRead, Place: recv, Type: u}}
	for _, a := range e.Args {
		args = append(args, b.exprTo(a, u.Elem))
	}
	if t == nil || t.Kind == types.Invalid {
		t = types.TVoid
	}
	return &Builtin{Name: "atomic." + ci.Name, Args: args, Type: t}
}
