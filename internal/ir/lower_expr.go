package ir

import (
	"go/ast"
	"go/constant"
	"go/token"
	"strings"

	"gbc/internal/types"
)

func (b *builder) isNil(e ast.Expr) bool {
	id, ok := types.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	k, ok := b.info.Uses[id].(*types.Const)
	return ok && k.Name == "nil" && k.Val == nil
}

// expr lowers e to an operand that consumes the value: places of non-Copy
// type are moved.
func (b *builder) expr(e ast.Expr) Operand {
	tv := b.tv(e)
	if tv.Mode == types.Constant {
		return constOp(tv.Val, tv.Type)
	}
	if b.isNil(e) {
		return zeroOp(tv.Type)
	}
	if tv.Mode == types.Variable {
		if v := b.sentinel(e); v != nil {
			t := b.temp(tv.Type, e.Pos())
			b.assign(Place{Local: t}, b.sentinelCopy(e, v), true, e.Pos())
			return placeOp(Place{Local: t}, tv.Type)
		}
		return placeOp(b.place(e), tv.Type)
	}
	rv := b.rvalue(e)
	if u, ok := rv.(*Use); ok {
		return u.Op
	}
	t := b.temp(tv.Type, e.Pos())
	b.assign(Place{Local: t}, rv, true, e.Pos())
	return placeOp(Place{Local: t}, tv.Type)
}

// exprRead lowers e to a non-consuming operand (for printing, comparison,
// len, concatenation).
func (b *builder) exprRead(e ast.Expr) Operand {
	tv := b.tv(e)
	if tv.Mode == types.Variable {
		p := b.place(e)
		if types.IsCopy(tv.Type) {
			return Operand{Kind: OpCopy, Place: p, Type: tv.Type}
		}
		return Operand{Kind: OpRead, Place: p, Type: tv.Type}
	}
	op := b.expr(e)
	if op.Kind == OpMove {
		op.Kind = OpRead // temporary; destroyed at end of statement
	}
	return op
}

// exprTo lowers e for storage into a location of type t, applying the
// mut[T] -> ref[T] coercion.
func (b *builder) exprTo(e ast.Expr, t *types.Type) Operand {
	et := b.typeOf(e)
	if t != nil && types.IsIface(t) && !types.Identical(et, t) && !types.IsUntyped(et) && !b.isNil(e) {
		// box or other interface -> owned interface (moves)
		op := b.expr(e)
		name := "iface"
		if et.Kind != types.Box && !types.IsIface(et) {
			// a value is boxed first (0019, 0043 decision 2); the
			// interface value records that Go stored a T, not a *T
			bt := types.NewBox(et)
			bx := b.temp(bt, e.Pos())
			b.assign(Place{Local: bx}, &Builtin{Name: "newbox", Args: []Operand{op}, Type: bt}, true, e.Pos())
			op = placeOp(Place{Local: bx}, bt)
			if !types.IsBoxable(et) {
				name = "ifacev"
			}
		}
		tmp := b.temp(t, e.Pos())
		b.assign(Place{Local: tmp}, &Builtin{Name: name, Args: []Operand{op}, Type: t}, true, e.Pos())
		return placeOp(Place{Local: tmp}, t)
	}
	if t != nil && types.IsIfaceRef(t) && !types.Identical(et, t) {
		// ref/mut of T or of another interface -> borrowed interface
		p := b.refSource(e)
		tmp := b.temp(t, e.Pos())
		u, _ := types.Unparen(e).(*ast.UnaryExpr)
		value := u != nil && b.info.ValueBorrows[u]
		b.assign(Place{Local: tmp}, &Ref{Mut: t.Kind == types.MutRef, Place: p, Pos: e.Pos(), Conv: &RefConv{Kind: ConvIface, Type: t.Elem, Value: value}}, true, e.Pos())
		return placeOp(Place{Local: tmp}, t)
	}
	if t != nil && et != nil && types.IsStaticFn(t) && types.IsFunc(et) && !types.IsStaticFn(et) && !b.isNil(e) {
		// a static function value (docs/design/0081-image.md, "Amends
		// 0013 and 0048"): a named function or a function literal that
		// captures nothing, checked by the type checker; a code pointer
		// without an environment
		var rv Rvalue
		if f := b.info.FuncValue(e); f != nil {
			rv = &FuncValue{Func: f, Type: t}
		} else if fl, ok := types.Unparen(e).(*ast.FuncLit); ok {
			rv = b.makeClosure(fl, false, t)
		}
		if rv != nil {
			tmp := b.temp(t, e.Pos())
			b.assign(Place{Local: tmp}, rv, true, e.Pos())
			return placeOp(Place{Local: tmp}, t)
		}
	}
	if t != nil && et != nil && types.IsStaticFn(et) && types.IsFunc(t) && !types.IsStaticFn(t) {
		// a static value lent as a func or owned as a *func: the code
		// pointer is copied (no environment to borrow or drop)
		op := b.expr(e)
		tmp := b.temp(t, e.Pos())
		b.assign(Place{Local: tmp}, &Use{Op: op}, true, e.Pos())
		return placeOp(Place{Local: tmp}, t)
	}
	if t != nil && t.Kind == types.Fn && et.Kind == types.Fn && t.SyncMark && !et.SyncMark {
		b.syncCheck(e)
	}
	if t != nil && t.Kind == types.Fn && (et.Kind == types.OwnFn || et.Kind == types.Named && types.Under(et).Kind == types.OwnFn) {
		// borrow an owning closure as a func value; a thread-safe one
		// only ever reads its environment, so the borrow is shared
		// (0078 decision 3)
		tmp := b.temp(t, e.Pos())
		b.assign(Place{Local: tmp}, &FnBorrow{Place: b.placeOrTemp(e), Pos: e.Pos(), Shared: types.Under(et).SyncMark}, true, e.Pos())
		return placeOp(Place{Local: tmp}, t)
	}
	if t != nil && t.Kind == types.OwnFn && et.Kind == types.Fn {
		// a named function as an owning closure (no environment)
		tmp := b.temp(t, e.Pos())
		b.assign(Place{Local: tmp}, &FuncValue{Func: b.info.FuncValue(e), Type: t}, true, e.Pos())
		return placeOp(Place{Local: tmp}, t)
	}
	if t != nil && types.IsMaybe(t) && (et.Kind == types.Slice || types.IsView(et)) {
		// an owned slice (moved in) or a borrowed view becomes a maybe
		// field's value (0052 decision 4b)
		op := b.expr(e)
		tmp := b.temp(t, e.Pos())
		b.assign(Place{Local: tmp}, &Builtin{Name: "maybe", Args: []Operand{op}, Type: t}, true, e.Pos())
		return placeOp(Place{Local: tmp}, t)
	}
	if t != nil && types.IsView(t) && !types.Identical(et, t) && types.Coercible(et, t) {
		// mutview -> view, ref/mut of []T -> view/mutview: reborrow the target.
		return b.viewTemp(&SliceRef{Mut: t.Kind == types.MutView, Place: b.derefAll(b.placeOrTemp(e)), Pos: e.Pos()}, t, e.Pos())
	}
	if t != nil && et != nil && !types.Identical(et, t) && types.NilableConv(et, t) {
		return b.nilableConv(e, et, t)
	}
	if t != nil && t.Kind == types.Ref && et.Kind == types.MutRef {
		p := b.placeOrTemp(e).WithProj(Proj{Kind: ProjDeref})
		r := b.temp(t, e.Pos())
		b.assign(Place{Local: r}, &Ref{Place: p, Pos: e.Pos()}, true, e.Pos())
		return Operand{Kind: OpCopy, Place: Place{Local: r}, Type: t}
	}
	return b.expr(e)
}

// argTo lowers a call argument: like exprTo, plus implicit reborrowing of
// mut[T] places so the caller keeps its reference.
func (b *builder) argTo(e ast.Expr, t *types.Type) Operand {
	if op, ok := b.slotArg(e, t); ok {
		return op
	}
	et := b.typeOf(e)
	if (types.IsIface(t) || types.IsIfaceRef(t)) && !types.Identical(et, t) {
		return b.exprTo(e, t)
	}
	if et.Kind == types.Fn && t.Kind == types.Fn && b.tv(e).Mode == types.Variable {
		if t.SyncMark && !et.SyncMark {
			b.syncCheck(e)
		}
		tmp := b.temp(t, e.Pos())
		b.assign(Place{Local: tmp}, &FnBorrow{Place: b.place(e), Pos: e.Pos(), Shared: et.SyncMark}, true, e.Pos())
		return placeOp(Place{Local: tmp}, t)
	}
	if et.Kind == types.MutView && t.Kind == types.MutView && b.tv(e).Mode == types.Variable {
		p := b.place(e).WithProj(Proj{Kind: ProjDeref})
		return b.viewTemp(&SliceRef{Mut: true, Place: p, Pos: e.Pos()}, t, e.Pos())
	}
	if et.Kind == types.MutRef && t.Kind == types.MutRef && b.tv(e).Mode == types.Variable && types.Identical(et, t) {
		p := b.place(e).WithProj(Proj{Kind: ProjDeref})
		r := b.temp(t, e.Pos())
		b.assign(Place{Local: r}, &Ref{Mut: true, Place: p, Pos: e.Pos(), NilOK: types.IsNilable(t)}, true, e.Pos())
		return Operand{Kind: OpMove, Place: Place{Local: r}, Type: t}
	}
	return b.exprTo(e, t)
}

// slotArg lowers mut(v) of an any variable v passed as a mut[any]
// argument (a mut[any] parameter or an element of a ...mut[any] list):
// the variable itself is lent, so the callee can store a new value into
// it (docs/design/0076-database-sql.md decision 1 (A), "lend the slot";
// Go's *any). Elsewhere mut(v) lends v's dynamic value.
func (b *builder) slotArg(e ast.Expr, t *types.Type) (Operand, bool) {
	if t == nil || t.Kind != types.MutRef || t.Raw || !types.IsSlotAny(t.Elem) {
		return Operand{}, false
	}
	call, ok := types.Unparen(e).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return Operand{}, false
	}
	if ci := b.info.Calls[call]; ci == nil || ci.Kind != types.CallBuiltin || ci.Name != "mut" {
		return Operand{}, false
	}
	x := call.Args[0]
	if !types.IsSlotAny(b.typeOf(x)) || b.tv(x).Mode != types.Variable {
		return Operand{}, false
	}
	p := b.mutPlace(x)
	if !types.IsSlotAny(b.fn.PlaceType(p)) {
		return Operand{}, false
	}
	r := b.temp(t, e.Pos())
	b.assign(Place{Local: r}, &Ref{Mut: true, Place: p, Pos: e.Pos(), Conv: &RefConv{Kind: ConvLendSlot, Type: t.Elem}}, true, e.Pos())
	return Operand{Kind: OpMove, Place: Place{Local: r}, Type: t}, true
}

// slotVarPlace lowers *d of a case *any binding d (types.Type.AnySlot):
// the any variable d borrows, through a raw pointer reborrowing d.
func (b *builder) slotVarPlace(e *ast.StarExpr, m placeMode) Place {
	d := b.placeOrTempM(e.X, m).WithProj(Proj{Kind: ProjDeref})
	xt := b.typeOf(e.X)
	mut := m != pmRead
	r := b.temp(types.NewRawRef(xt.Elem, mut), e.Pos())
	b.fn.Locals[r].Slot = types.ExprString(e)
	b.assign(Place{Local: r}, &Ref{Mut: mut, Place: d, Pos: e.Pos(), Conv: &RefConv{Kind: ConvSlotVar, Type: xt.Elem}}, true, e.Pos())
	return Place{Local: r}.WithProj(Proj{Kind: ProjDeref})
}

// endsDeref reports whether p's last projection is a dereference.
func endsDeref(p Place) bool {
	return len(p.Proj) > 0 && p.Proj[len(p.Proj)-1].Kind == ProjDeref
}

// nilableConv lowers the implicit conversions of nil-able references
// (0058 decision 1) as borrows: into ref[T, nil] a reborrow of *e (of
// **e for a borrow of a box) that passes nil through; out of one a
// reborrow of *e, which the nil-test analysis (borrow/nilable.go)
// requires to be dominated by a test.
func (b *builder) nilableConv(e ast.Expr, et, t *types.Type) Operand {
	p := b.placeOrTemp(e).WithProj(Proj{Kind: ProjDeref})
	if t.Nilable && !et.Nilable {
		p = p.WithProj(Proj{Kind: ProjDeref}) // ref[*T]: the box's pointee
		if et.Elem.Kind != types.Box {
			p.Proj = p.Proj[:len(p.Proj)-1]
		}
	}
	r := b.temp(t, e.Pos())
	b.assign(Place{Local: r}, &Ref{Mut: t.Kind == types.MutRef, Place: p, Pos: e.Pos(), NilOK: t.Nilable}, true, e.Pos())
	kind := OpCopy
	if t.Kind == types.MutRef {
		kind = OpMove
	}
	return Operand{Kind: kind, Place: Place{Local: r}, Type: t}
}

// refSource returns the place a reference expression designates, with
// boxes stripped (the dynamic value of a borrowed interface): x for &x and
// mut(x), else *e.
func (b *builder) refSource(e ast.Expr) Place {
	switch x := types.Unparen(e).(type) {
	case *ast.UnaryExpr:
		if t := b.info.BorrowTemps[x]; t != nil {
			return b.borrowTemp(x, t)
		}
		if x.Op == token.AND && b.tv(x.X).Mode == types.Constant {
			return b.constPlace(x.X)
		}
		if x.Op == token.AND {
			switch types.Unparen(x.X).(type) {
			case *ast.CompositeLit, *ast.FuncLit:
			default:
				return b.derefBoxes(b.place(x.X))
			}
		}
	case *ast.CallExpr:
		if ci := b.info.Calls[x]; ci != nil && ci.Kind == types.CallBuiltin && ci.Name == "mut" {
			if _, ok := types.Unparen(x.Args[0]).(*ast.SliceExpr); !ok {
				return b.derefBoxes(b.mutPlace(x.Args[0]))
			}
		}
	}
	return b.derefAll(b.placeOrTemp(e))
}

func (b *builder) derefBoxes(p Place) Place {
	for b.fn.PlaceType(p).Kind == types.Box {
		p = p.WithProj(Proj{Kind: ProjDeref})
	}
	return p
}

// ifacePlace returns the interface-typed place of an owned interface or
// borrowed interface expression.
func (b *builder) ifacePlace(e ast.Expr) Place {
	return b.derefAll(b.placeOrTemp(e))
}

// viewTemp stores a view borrow in a fresh temporary of type t and returns
// an operand consuming it.
func (b *builder) viewTemp(r *SliceRef, t *types.Type, pos token.Pos) Operand {
	tmp := b.temp(t, pos)
	b.assign(Place{Local: tmp}, r, true, pos)
	return placeOp(Place{Local: tmp}, t)
}

// sliceRef lowers s[a:b] (non-string) to a view borrow of s's elements.
func (b *builder) sliceRef(e *ast.SliceExpr, mut bool) *SliceRef {
	m := pmRead
	if mut {
		m = pmMut
	}
	p := b.derefAll(b.placeOrTempM(e.X, m))
	r := &SliceRef{Mut: mut, Place: p, Pos: e.Pos()}
	if e.Low != nil {
		lo := b.expr(e.Low)
		r.Lo = &lo
	}
	if e.High != nil {
		hi := b.expr(e.High)
		r.Hi = &hi
	}
	return r
}

// viewOf lowers a copy() argument to a view operand: slice expressions are
// borrowed with the requested mutability, views are reborrowed, and slice
// or array places are borrowed whole.
func (b *builder) viewOf(e ast.Expr, mut bool) Operand {
	var elem *types.Type
	var r *SliceRef
	if se, ok := types.Unparen(e).(*ast.SliceExpr); ok {
		elem = b.typeOf(se).Elem
		r = b.sliceRef(se, mut)
	} else {
		m := pmRead
		if mut {
			m = pmMut
		}
		p := b.derefAll(b.placeOrTempM(e, m))
		elem = types.Under(b.fn.PlaceType(p)).Elem
		r = &SliceRef{Mut: mut, Place: p, Pos: e.Pos()}
	}
	t := types.NewView(elem)
	if mut {
		t = types.NewMutView(elem)
	}
	return b.viewTemp(r, t, e.Pos())
}

// placeOrTemp returns the place of e, materializing rvalues in a temporary.
func (b *builder) placeOrTemp(e ast.Expr) Place {
	if b.tv(e).Mode == types.Variable {
		return b.place(e)
	}
	op := b.expr(e)
	if (op.Kind == OpMove || op.Kind == OpCopy) && b.fn.Locals[op.Place.Local].Kind == LocalTemp && op.Place.IsLocal() {
		return op.Place
	}
	t := b.temp(op.Type, e.Pos())
	b.assign(Place{Local: t}, &Use{Op: op}, true, e.Pos())
	return Place{Local: t}
}

// derefTo adds deref projections until the place has a non-pointer type
// (auto-dereference for selectors, indexing and receivers).
func (b *builder) derefAll(p Place) Place {
	t := b.fn.PlaceType(p)
	for types.AutoDeref(t) {
		p = p.WithProj(Proj{Kind: ProjDeref})
		t = t.Elem
	}
	if types.IsView(t) {
		p = p.WithProj(Proj{Kind: ProjDeref})
	}
	return p
}

// place lowers an addressable expression to a Place. Non-addressable
// operands of selectors/indexing are materialized in temporaries.
func (b *builder) place(e ast.Expr) Place { return b.placeM(e, pmRead) }

// placeM lowers a place for the given use; the mode matters only for map
// entries, which are looked up with a shared or exclusive MapRef.
func (b *builder) placeM(e ast.Expr, m placeMode) Place {
	inner := m
	if inner == pmInsert {
		inner = pmMut
	}
	switch e := b.unq(e).(type) {
	case *ast.Ident:
		return b.varPlace(e)
	case *ast.SelectorExpr:
		base := b.derefAll(b.placeOrTempM(e.X, inner))
		return base.WithProj(Proj{Kind: ProjField, Field: b.info.Fields[e]})
	case *ast.StarExpr:
		if xt := b.typeOf(e.X); xt != nil && xt.AnySlot {
			return b.slotVarPlace(e, m)
		}
		return b.placeOrTempM(e.X, inner).WithProj(Proj{Kind: ProjDeref})
	case *ast.IndexExpr:
		if mi := b.info.MapIndex[e]; mi != nil {
			return b.mapEntryPlace(e, mi, m)
		}
		base := b.derefAll(b.placeOrTempM(e.X, inner))
		idx := b.indexLocal(e.Index)
		return base.WithProj(Proj{Kind: ProjIndex, Index: idx})
	}
	return b.placeOrTemp(e)
}

func (b *builder) indexLocal(e ast.Expr) LocalID {
	op := b.expr(e)
	if op.Kind == OpCopy && op.Place.IsLocal() && b.fn.Locals[op.Place.Local].Kind == LocalTemp {
		return op.Place.Local
	}
	t := b.temp(op.Type, e.Pos())
	b.assign(Place{Local: t}, &Use{Op: op}, true, e.Pos())
	return t
}

// readPlaceDeref returns a Read operand of e's referent after auto-deref
// (len(r), clone(r)).
func (b *builder) readDeref(e ast.Expr) Operand {
	p := b.derefAll(b.placeOrTemp(e))
	t := b.fn.PlaceType(p)
	k := OpRead
	if types.IsCopy(t) {
		k = OpCopy
	}
	return Operand{Kind: k, Place: p, Type: t}
}

// rvalue lowers a value (non-place) expression.
func (b *builder) rvalue(e ast.Expr) Rvalue {
	tv := b.tv(e)
	if tv.Mode == types.Constant {
		return &Use{Op: constOp(tv.Val, tv.Type)}
	}
	if b.isNil(e) {
		return &Use{Op: zeroOp(tv.Type)}
	}
	if tv.Mode == types.Variable {
		if v := b.sentinel(e); v != nil {
			return b.sentinelCopy(e, v)
		}
		return &Use{Op: placeOp(b.place(e), tv.Type)}
	}
	if f := b.info.FuncValue(e); f != nil {
		return &FuncValue{Func: f, Type: tv.Type} // F, pkg.F, F[A...] (0029)
	}
	switch e := b.unq(e).(type) {
	case *ast.FuncLit:
		return b.makeClosure(e, false, tv.Type)
	case *ast.BinaryExpr:
		return b.binary(e, tv.Type)
	case *ast.UnaryExpr:
		switch e.Op {
		case token.AND:
			if t := b.info.BorrowTemps[e]; t != nil {
				return &Ref{Place: b.borrowTemp(e, t), Pos: e.Pos()}
			}
			if fl, ok := types.Unparen(e.X).(*ast.FuncLit); ok {
				return b.makeClosure(fl, true, tv.Type)
			}
			if sel, ok := types.Unparen(e.X).(*ast.SelectorExpr); ok {
				if mv := b.info.MethodVals[sel]; mv != nil {
					return b.methodValue(sel, mv, tv.Type)
				}
			}
			if cl, ok := types.Unparen(e.X).(*ast.CompositeLit); ok {
				inner := b.typeOf(cl)
				t := b.temp(inner, cl.Pos())
				b.assign(Place{Local: t}, b.litValue(cl, inner), true, cl.Pos())
				return &Builtin{Name: "newbox", Args: []Operand{placeOp(Place{Local: t}, inner)}, Type: tv.Type}
			}
			if b.tv(e.X).Mode == types.Constant {
				return &Ref{Place: b.constPlace(e.X), Pos: e.Pos()}
			}
			return &Ref{Place: b.place(e.X), Pos: e.Pos()}
		case token.ADD:
			return &Use{Op: b.expr(e.X)}
		case token.ARROW:
			return b.recvRvalue(e)
		}
		return &UnOp{Op: e.Op, X: b.expr(e.X), Type: tv.Type}
	case *ast.CallExpr:
		return b.call(e)
	case *ast.CompositeLit:
		if tv.Type.Kind == types.Box {
			inner := tv.Type.Elem
			t := b.temp(inner, e.Pos())
			b.assign(Place{Local: t}, b.litValue(e, inner), true, e.Pos())
			return &Builtin{Name: "newbox", Args: []Operand{placeOp(Place{Local: t}, inner)}, Type: tv.Type}
		}
		if types.IsMap(tv.Type) {
			return b.mapLit(e, tv.Type)
		}
		return b.compositeLit(e, tv.Type)
	case *ast.IndexExpr:
		// string indexing (value mode)
		if types.IsString(b.typeOf(e.X)) {
			s := b.exprRead(e.X)
			i := b.expr(e.Index)
			return &Builtin{Name: "strindex", Args: []Operand{s, i}, Type: types.TUint8}
		}
		return &Use{Op: placeOp(b.place(e), tv.Type)}
	case *ast.SelectorExpr:
		if mv := b.info.MethodVals[e]; mv != nil {
			return b.methodValue(e, mv, tv.Type)
		}
		return &Use{Op: placeOp(b.place(e), tv.Type)}
	case *ast.StarExpr:
		return &Use{Op: placeOp(b.place(e), tv.Type)}
	case *ast.TypeAssertExpr:
		ai := b.info.Asserts[e]
		p := b.ifacePlace(e.X)
		_, star := types.Unparen(e.Type).(*ast.StarExpr)
		return &Ref{Mut: ai.Mut, Place: p, Pos: e.Pos(), Conv: &RefConv{Kind: ConvAssert, Type: ai.Target, Iface: ai.Iface, Mode: AssertPanic, Plain: !star}}
	case *ast.SliceExpr:
		if !types.IsString(b.typeOf(e.X)) {
			return b.sliceRef(e, false)
		}
		s := b.exprRead(e.X)
		lo, hi := constOp(constant.MakeInt64(0), types.TInt), constOp(constant.MakeInt64(-1), types.TInt)
		if e.Low != nil {
			lo = b.expr(e.Low)
		}
		if e.High != nil {
			hi = b.expr(e.High)
		}
		return &Builtin{Name: "substr", Args: []Operand{s, lo, hi}, Type: types.TString}
	}
	panic("ir: unexpected value expression " + types.ExprString(e))
}

func (b *builder) binary(e *ast.BinaryExpr, t *types.Type) Rvalue {
	switch e.Op {
	case token.LAND, token.LOR:
		res := b.temp(types.TBool, e.Pos())
		x := b.expr(e.X)
		evalY, short, join := b.newBlock(), b.newBlock(), b.newBlock()
		if e.Op == token.LAND {
			b.terminate(&If{Cond: x, Then: evalY.ID, Else: short.ID})
		} else {
			b.terminate(&If{Cond: x, Then: short.ID, Else: evalY.ID})
		}
		b.cur = evalY
		b.assign(Place{Local: res}, &Use{Op: b.expr(e.Y)}, true, e.Y.Pos())
		b.gotoBlock(join)
		b.cur = short
		b.assign(Place{Local: res}, &Use{Op: constOp(constant.MakeBool(e.Op == token.LOR), types.TBool)}, true, e.Pos())
		b.gotoBlock(join)
		b.cur = join
		return &Use{Op: Operand{Kind: OpCopy, Place: Place{Local: res}, Type: types.TBool}}
	}
	if b.isNil(e.X) || b.isNil(e.Y) {
		other := e.X
		if b.isNil(e.X) {
			other = e.Y
		}
		var op Operand
		if s, ok := types.Unparen(other).(*ast.StarExpr); ok && types.IsIfaceRef(b.typeOf(s.X)) {
			op = b.exprRead(s.X) // *r == nil: the interface r designates (0028)
		} else {
			op = b.exprRead(other)
		}
		var rv Rvalue = &Builtin{Name: "isnil", Args: []Operand{op}, Type: types.TBool}
		if e.Op == token.NEQ {
			t := b.temp(types.TBool, e.Pos())
			b.assign(Place{Local: t}, rv, true, e.Pos())
			rv = &UnOp{Op: token.NOT, X: Operand{Kind: OpCopy, Place: Place{Local: t}, Type: types.TBool}, Type: types.TBool}
		}
		return rv
	}
	var x, y Operand
	if types.IsString(b.typeOf(e.X)) || types.IsErrorish(b.typeOf(e.X)) || types.IsAggregate(b.typeOf(e.X)) || types.IsShared(b.typeOf(e.X)) {
		// strings, errors, and arrays and structs compared element by
		// element (0063 decision 6), and rc/arc handles compared by
		// identity (0073 decision 5): read in place
		x, y = b.exprRead(e.X), b.exprRead(e.Y)
	} else {
		x, y = b.expr(e.X), b.expr(e.Y)
	}
	return &BinOp{Op: e.Op, X: x, Y: y, Type: t}
}

// litValue lowers the composite literal e of type t (a map literal too,
// as the contents of a box: &map[K]V{...}).
func (b *builder) litValue(e *ast.CompositeLit, t *types.Type) Rvalue {
	if types.IsMap(t) {
		return b.mapLit(e, t)
	}
	return b.compositeLit(e, t)
}

func (b *builder) compositeLit(e *ast.CompositeLit, t *types.Type) Rvalue {
	u := types.Under(t)
	switch u.Kind {
	case types.CountWG:
		return &Use{Op: zeroOp(t)} // sync.CountingWaitGroup{} (0060)
	case types.Struct:
		ops := make([]Operand, len(u.Fields))
		set := make([]bool, len(u.Fields))
		for i, el := range e.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				fi := u.FieldIndex(kv.Key.(*ast.Ident).Name)
				ops[fi] = b.exprTo(kv.Value, u.Fields[fi].Type)
				set[fi] = true
			} else {
				ops[i] = b.exprTo(el, u.Fields[i].Type)
				set[i] = true
			}
		}
		for i, f := range u.Fields {
			if !set[i] {
				ops[i] = zeroOp(f.Type)
			}
		}
		return &Aggregate{Type: t, Ops: ops}
	default: // slice or array
		var ops []Operand
		if idxs := b.info.LitIndex[e]; idxs != nil {
			// keyed elements (0033 decision 2): evaluated in source
			// order, placed at their indexes; the gaps are zero values
			n := int64(0)
			for _, i := range idxs {
				n = max(n, i+1)
			}
			if u.Kind == types.Array {
				n = u.Len
			}
			ops = make([]Operand, n)
			set := make([]bool, n)
			for k, el := range e.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					el = kv.Value
				}
				ops[idxs[k]] = b.exprTo(el, u.Elem)
				set[idxs[k]] = true
			}
			for i := range ops {
				if !set[i] {
					ops[i] = zeroOp(u.Elem)
				}
			}
			return &Aggregate{Type: t, Ops: ops}
		}
		for _, el := range e.Elts {
			ops = append(ops, b.exprTo(el, u.Elem))
		}
		if u.Kind == types.Array {
			for int64(len(ops)) < u.Len {
				ops = append(ops, zeroOp(u.Elem))
			}
		}
		return &Aggregate{Type: t, Ops: ops}
	}
}

// callArgs evaluates the receiver and arguments of a function or method
// call in the order: receiver place, arguments, receiver borrow.
func (b *builder) callArgs(e *ast.CallExpr, ci *types.CallInfo) []Operand {
	f := ci.Func
	var finishRecv func() Operand
	if ci.Kind == types.CallMethod {
		finishRecv = b.recv(ci.Recv, f)
	}
	var pts []*types.Type
	for _, p := range f.Params {
		pts = append(pts, p.Type)
	}
	args := b.lowerArgs(e, pts, f.Variadic, ci.Spread)
	if finishRecv != nil {
		args = append([]Operand{finishRecv()}, args...)
	}
	if f.CallSite {
		args = append(args, b.siteArg(e.Lparen))
	}
	return args
}

// recv evaluates a receiver expression; the returned function performs the
// final borrow/move after the other arguments have been evaluated.
func (b *builder) recv(x ast.Expr, m *types.Func) func() Operand {
	base := m.RecvBase.Type()
	xt := b.typeOf(x)
	switch m.RecvKind {
	case types.RecvRef, types.RecvMut:
		pm := pmRead
		if m.RecvKind == types.RecvMut {
			pm = pmMut
		}
		p := b.derefAll(b.placeOrTempM(x, pm))
		rt := m.Recv.Type
		return func() Operand {
			r := b.temp(rt, x.Pos())
			b.assign(Place{Local: r}, &Ref{Mut: m.RecvKind == types.RecvMut, Place: p, Pos: x.Pos(), NilOK: types.IsNilable(rt) && endsDeref(p)}, true, x.Pos())
			return placeOp(Place{Local: r}, rt)
		}
	default:
		if types.Identical(xt, base) {
			op := b.expr(x)
			return func() Operand { return op }
		}
		p := b.derefAll(b.placeOrTemp(x))
		return func() Operand { return placeOp(p, base) }
	}
}

func (b *builder) call(e *ast.CallExpr) Rvalue {
	ci := b.info.Calls[e]
	switch ci.Kind {
	case types.CallFunc, types.CallMethod:
		return &Call{Func: ci.Func, Args: b.callArgs(e, ci)}
	case types.CallSelf:
		// the recursive closure's own lifted function, called directly
		// with its capture parameters (an owning closure's point into
		// its environment)
		var ops []Operand
		for _, id := range b.fn.Captures {
			ops = append(ops, Operand{Kind: OpCopy, Place: Place{Local: id}, Type: b.fn.Locals[id].Type})
		}
		args := b.lowerArgs(e, ci.Sig.Params, ci.Sig.Variadic, ci.Spread)
		return &Call{Func: ci.Func, Args: append(ops, args...), Self: len(ops)}
	case types.CallValue:
		var callee Place
		if b.mapEntryCall(e.Fun) {
			// m[k](x): the entry is borrowed mutably for the call (calling
			// a closure may update its captures; 0066 decision 7); a
			// missing key panics, as Go's nil function call does
			callee = b.placeOrTempM(e.Fun, pmMut)
		} else {
			callee = b.placeOrTemp(e.Fun)
		}
		args := b.lowerArgs(e, ci.Sig.Params, ci.Sig.Variadic, ci.Spread)
		return &CallValue{Callee: callee, Args: args, Sig: ci.Sig, Pos: e.Pos(), Shared: b.sharedCall(e.Fun)}
	case types.CallIface:
		var recv Place
		if ci.Mut {
			recv = b.derefAll(b.placeOrTempM(ci.Recv, pmMut))
		} else {
			recv = b.ifacePlace(ci.Recv)
		}
		args := b.lowerArgs(e, ci.Sig.Params, ci.Sig.Variadic, ci.Spread)
		if types.Under(ci.Iface).Methods[ci.Index].CallSite {
			args = append(args, b.siteArg(e.Lparen))
		}
		return &CallIface{Recv: recv, Iface: ci.Iface, Index: ci.Index, Mut: ci.Mut, Args: args, Sig: ci.Sig, Pos: e.Pos()}
	case types.CallConversion:
		a := e.Args[0]
		if types.IsIface(ci.Conv) || types.IsIfaceRef(ci.Conv) {
			return &Use{Op: b.exprTo(a, ci.Conv)}
		}
		from := b.typeOf(a)
		var op Operand
		if types.IsBasic(from) && !types.IsString(from) || types.IsUntyped(from) {
			op = b.expr(a)
		} else if ci.Conv.Kind == types.Ref {
			// a borrow conversion (ref[T](r), mut[T](r), 0044): r as an
			// argument of its own type (a mut variable is reborrowed);
			// the result keeps its loans
			op = b.argTo(a, types.NewRef(from.Elem))
		} else if ci.Conv.Kind == types.MutRef {
			op = b.argTo(a, types.NewMutRef(from.Elem))
		} else if types.IsStaticFn(from) != types.IsStaticFn(ci.Conv) {
			return &Use{Op: b.exprTo(a, ci.Conv)} // to or from a static function type (0081)
		} else if types.Identical(types.Under(from), types.Under(ci.Conv)) {
			op = b.expr(a) // ownership transfers through the conversion
		} else if fu, tu := types.Under(from), types.Under(ci.Conv); fu.Kind == types.OwnFn && tu.Kind == types.OwnFn {
			op = b.expr(a) // to or from a thread-safe owning closure type: the closure moves (0078 decision 3)
		} else if fu, tu := types.Under(from), types.Under(ci.Conv); fu.Kind == types.Box && tu.Kind == types.Box {
			op = b.expr(a) // (*L)(p): the box moves and is retyped (0072 decision 7h)
		} else if from.Kind == types.Ref || from.Kind == types.MutRef {
			// through a borrow (0043 decision 6): the conversion copies
			if types.Identical(types.Under(from.Elem), types.Under(ci.Conv)) && !types.IsCopy(from.Elem) {
				p := b.placeOrTemp(a).WithProj(Proj{Kind: ProjDeref})
				return &Builtin{Name: "clone", Args: []Operand{{Kind: OpRead, Place: p, Type: from.Elem}}, Type: ci.Conv}
			}
			op = b.readDeref(a)
		} else {
			op = b.exprRead(a) // string <-> []byte copies
		}
		return &Builtin{Name: "conv", Args: []Operand{op}, Type: ci.Conv}
	case types.CallSync:
		return b.syncCall(e, ci)
	case types.CallFmt:
		f := &Fmt{Name: ci.Name}
		args := b.operands(e)
		if ci.Name == "Errorf" {
			f.Name = "Sprintf"
			if ci.Wrap >= 0 {
				// %w (docs/design/0028-error-wrapping.md): the operand
				// becomes an owned error first, is formatted like %v,
				// then moves into the new error
				errT := b.info.ErrorWrap.Params[1].Type
				wrapped := b.temp(errT, e.Pos())
				fargs := args[1:]
				f.Format, _ = types.ParseFormat(constant.StringVal(b.tv(args[0]).Val))
				for i, a := range fargs {
					if i == ci.Wrap {
						b.assign(Place{Local: wrapped}, &Use{Op: b.exprTo(a, errT)}, true, a.Pos())
						f.Args = append(f.Args, Operand{Kind: OpRead, Place: Place{Local: wrapped}, Type: errT})
						continue
					}
					f.Args = append(f.Args, b.exprRead(a))
				}
				msg := b.temp(types.TString, e.Pos())
				b.assign(Place{Local: msg}, f, true, e.Pos())
				return &Call{Func: b.info.ErrorWrap, Args: []Operand{placeOp(Place{Local: msg}, types.TString), placeOp(Place{Local: wrapped}, errT)}}
			}
			b.fmtArgs(f, ci, args, true)
			msg := b.temp(types.TString, e.Pos())
			b.assign(Place{Local: msg}, f, true, e.Pos())
			return &Call{Func: b.info.ErrorsNew, Args: []Operand{placeOp(Place{Local: msg}, types.TString)}}
		}
		if strings.HasPrefix(ci.Name, "F") {
			// fmt.Fprint*(w, ...): format into a string, then write it
			// with one call of w's Write (docs/design/0015-stdlib-io.md)
			w := b.argTo(args[0], ci.Func.Params[0].Type)
			f.Name = "S" + ci.Name[1:]
			args = args[1:]
			b.fmtArgs(f, ci, args, f.Name == "Sprintf")
			msg := b.temp(types.TString, e.Pos())
			b.assign(Place{Local: msg}, f, true, e.Pos())
			return &Call{Func: ci.Func, Args: []Operand{w, placeOp(Place{Local: msg}, types.TString)}}
		}
		b.fmtArgs(f, ci, args, ci.Name == "Printf" || ci.Name == "Sprintf")
		return f
	}
	// builtins
	t := b.typeOf(e)
	if ci.Params != nil {
		// sort/slices (docs/design/0014-stdlib.md)
		var args []Operand
		for i, a := range e.Args {
			args = append(args, b.argTo(a, ci.Params[i]))
		}
		return &Builtin{Name: ci.Name, Args: args, Type: t, Elem: ci.ElemTyp}
	}
	switch ci.Name {
	case "len", "cap":
		return &Builtin{Name: ci.Name, Args: []Operand{b.readDeref(e.Args[0])}, Type: types.TInt}
	case "append":
		elemT := types.Under(t).Elem
		if e.Ellipsis.IsValid() {
			dst := b.expr(e.Args[0])
			src, cl := b.spreadSource(e)
			if cl {
				return &Builtin{Name: "appendnclone", Args: []Operand{dst, src}, Type: t}
			}
			return &Builtin{Name: "appendn", Args: []Operand{dst, src}, Type: t}
		}
		args := []Operand{b.expr(e.Args[0])}
		for _, a := range e.Args[1:] {
			args = append(args, b.exprTo(a, elemT))
		}
		return &Builtin{Name: "append", Args: args, Type: t}
	case "make":
		if types.IsChan(t) {
			n := constOp(constant.MakeInt64(0), types.TInt)
			if len(e.Args) > 1 {
				n = b.expr(e.Args[1])
			}
			return &Builtin{Name: "makechan", Args: []Operand{n}, Type: t}
		}
		if types.IsMap(t) {
			hint := constOp(constant.MakeInt64(0), types.TInt)
			if len(e.Args) > 1 {
				hint = b.expr(e.Args[1])
			}
			return &Builtin{Name: "make", Args: []Operand{hint}, Type: t}
		}
		args := []Operand{b.expr(e.Args[1])}
		if len(e.Args) > 2 {
			args = append(args, b.expr(e.Args[2]))
		}
		return &Builtin{Name: "make", Args: args, Type: t}
	case "new":
		if b.tv(e.Args[0]).Mode != types.TypeExpr {
			// new(v) (0033 decision 3): v moves into the box
			return &Builtin{Name: "newbox", Args: []Operand{b.exprTo(e.Args[0], t.Elem)}, Type: t}
		}
		return &Builtin{Name: "newbox", Args: []Operand{zeroOp(t.Elem)}, Type: t}
	case "print", "println":
		f := &Fmt{Name: ci.Name}
		for _, a := range e.Args {
			f.Args = append(f.Args, b.exprRead(a))
		}
		return f
	case "mut":
		if se, ok := types.Unparen(e.Args[0]).(*ast.SliceExpr); ok {
			return b.sliceRef(se, true)
		}
		return &Ref{Mut: true, Place: b.mutPlace(e.Args[0]), Pos: e.Pos()}
	case "take":
		return &Take{Place: b.mutPlace(e.Args[0])}
	case "clone":
		at := b.typeOf(e.Args[0])
		if types.IsView(at) {
			return &Builtin{Name: "vclone", Args: []Operand{b.exprRead(e.Args[0])}, Type: t}
		}
		if types.IsRef(at) {
			// clone(r) for r ref[T]/mut[T] clones the T (one dereference)
			p := b.placeOrTemp(e.Args[0]).WithProj(Proj{Kind: ProjDeref})
			k := OpRead
			if types.IsCopy(at.Elem) {
				k = OpCopy
			}
			return &Builtin{Name: "clone", Args: []Operand{{Kind: k, Place: p, Type: at.Elem}}, Type: t}
		}
		return &Builtin{Name: "clone", Args: []Operand{b.exprRead(e.Args[0])}, Type: t}
	case "clear":
		// 0033 decision 5: ElemTyp is the map type or the mutview type
		if types.IsMap(ci.ElemTyp) {
			return &Builtin{Name: "clear", Args: []Operand{b.argTo(e.Args[0], b.typeOf(e.Args[0]))}, Type: types.TVoid}
		}
		return &Builtin{Name: "clear", Args: []Operand{b.viewOf(e.Args[0], true)}, Type: types.TVoid}
	case "copy":
		dst := b.viewOf(e.Args[0], true)
		src := b.viewOf(e.Args[1], false)
		return &Builtin{Name: "copy", Args: []Operand{dst, src}, Type: types.TInt}
	case "split":
		v := b.argTo(e.Args[0], b.typeOf(e.Args[0]))
		i := b.exprTo(e.Args[1], types.TInt)
		return &Builtin{Name: "split", Args: []Operand{v, i}, Type: t}
	case "recover":
		return &Builtin{Name: "recover", Type: t}
	case "close":
		return &Builtin{Name: "close", Args: []Operand{b.readDeref(e.Args[0])}, Type: types.TVoid}
	case "mutex", "rwmutex", "once", "cell", "rc", "arc", "weak":
		return b.wrapCtor(e, ci.Name, t)
	case "min", "max":
		var args []Operand
		for _, a := range e.Args {
			args = append(args, b.expr(a))
		}
		return &Builtin{Name: ci.Name, Args: args, Type: t}
	case "complex", "real", "imag":
		// docs/design/0053-complex-numbers.md decision 4 (constant
		// calls were folded by the checker)
		var args []Operand
		for _, a := range e.Args {
			args = append(args, b.expr(a))
		}
		return &Builtin{Name: ci.Name, Args: args, Type: t}
	}
	panic("ir: unexpected builtin " + ci.Name)
}

// operands evaluates the results of g in a call f(g()) into temporaries,
// destroyed at the end of the statement unless f consumes them, and
// returns the identifiers standing for them; otherwise it returns e's
// arguments (docs/design/0024-go-compat-gaps.md). Call it once per call.
func (b *builder) operands(e *ast.CallExpr) []ast.Expr {
	m := b.info.MultiArgs[e]
	if m == nil {
		return e.Args
	}
	pos := m.Call.Pos()
	tup := b.temp(m.Type, pos)
	b.assign(Place{Local: tup}, b.rvalue(m.Call), true, pos)
	for i, v := range m.Vars {
		t := b.temp(v.Type, pos)
		src := Place{Local: tup}.WithProj(Proj{Kind: ProjField, Field: i})
		b.assign(Place{Local: t}, &Use{Op: placeOp(src, v.Type)}, true, pos)
		b.vars[v] = t
	}
	return b.info.CallArgs(e)
}

// lowerArgs lowers the arguments of a call with parameter types pts. For a
// variadic callee the final parameter is a view[T]: f(s...) borrows s,
// and f(a, b) moves the arguments into a temporary array destroyed at the
// end of the statement (docs/design/0019-variadics.md).
func (b *builder) lowerArgs(e *ast.CallExpr, pts []*types.Type, variadic, spread bool) []Operand {
	list := b.operands(e)
	if !variadic {
		var args []Operand
		for i, a := range list {
			args = append(args, b.argTo(a, pts[i]))
		}
		return args
	}
	nfix := len(pts) - 1
	vt := pts[nfix]
	var args []Operand
	for i := 0; i < nfix; i++ {
		args = append(args, b.argTo(list[i], pts[i]))
	}
	if spread {
		a := list[nfix]
		if at := b.typeOf(a); at.Kind == types.View || at.Kind == types.MutView {
			return append(args, b.argTo(a, vt))
		}
		p := b.derefAll(b.placeOrTemp(a))
		return append(args, b.viewTemp(&SliceRef{Place: p, Pos: a.Pos()}, vt, a.Pos()))
	}
	rest := list[nfix:]
	if len(rest) == 0 {
		return append(args, zeroOp(vt))
	}
	var ops []Operand
	for _, a := range rest {
		if op, ok := b.slotArg(a, vt.Elem); ok {
			ops = append(ops, op)
			continue
		}
		ops = append(ops, b.exprTo(a, vt.Elem))
	}
	at := types.NewArray(vt.Elem, int64(len(ops)))
	arr := b.temp(at, rest[0].Pos())
	b.assign(Place{Local: arr}, &Aggregate{Type: at, Ops: ops}, true, rest[0].Pos())
	return append(args, b.viewTemp(&SliceRef{Place: Place{Local: arr}, Pos: rest[0].Pos()}, vt, rest[0].Pos()))
}

// fmtArgs lowers the format (printf: args[0]) and operands of a fmt call.
func (b *builder) fmtArgs(f *Fmt, ci *types.CallInfo, args []ast.Expr, printf bool) {
	if printf {
		if ci.DynFormat {
			op := b.readDeref(args[0])
			f.FormatOp = &op
		} else {
			f.Format, _ = types.ParseFormat(constant.StringVal(b.tv(args[0]).Val))
		}
		args = args[1:]
	}
	if ci.Spread {
		op := b.readDeref(args[0])
		f.Spread = &op
		return
	}
	for _, a := range args {
		f.Args = append(f.Args, b.exprRead(a))
	}
}

// borrowTemp materializes the operand of an implicit borrow for a
// ...ref[I] argument (a constant or a temporary) in a temporary of type t
// that lives until the end of the statement (0032 decision 5).
func (b *builder) borrowTemp(e *ast.UnaryExpr, t *types.Type) Place {
	tmp := b.temp(t, e.Pos())
	b.assign(Place{Local: tmp}, &Use{Op: b.argTo(e.X, t)}, true, e.Pos())
	return Place{Local: tmp}
}

// spreadSource lowers the source of append(dst, src...): for
// append(dst, clone(src)...) of non-Copy elements, src itself, read, and
// true (each element is cloned into dst, 0066 decision 2).
func (b *builder) spreadSource(e *ast.CallExpr) (Operand, bool) {
	if b.info.SpreadClones[e] {
		cl := types.Unparen(e.Args[1]).(*ast.CallExpr)
		return b.readDeref(cl.Args[0]), true
	}
	return b.readDeref(e.Args[1]), false
}

// mapEntryCall reports whether the called function value e is a map
// entry m[k] that is not shared-callable.
func (b *builder) mapEntryCall(e ast.Expr) bool {
	ix, ok := types.Unparen(e).(*ast.IndexExpr)
	if !ok || b.sharedCall(e) {
		return false
	}
	t := b.info.TypeOf(ix.X)
	for t != nil && (t.Kind == types.Ref || t.Kind == types.MutRef) {
		t = t.Elem
	}
	return t != nil && types.Under(t) != nil && types.Under(t).Kind == types.Map
}
