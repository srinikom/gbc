package ir

// Lowering of maps (docs/design/0007-maps.md). A map entry m[k] used as a
// place becomes a MapRef temporary t pointing at the value, and the place
// *t: reads, borrows (&m[k], mut(m[k])) and reborrows then follow the
// ordinary rules for references. Inserting writes are MapInsert statements
// or MapRef temporaries in insert mode.

import (
	"go/ast"
	"go/constant"
	"go/token"

	"gbc/internal/types"
)

// placeMode says how a place expression will be used.
type placeMode int

const (
	pmRead   placeMode = iota // reads and shared borrows
	pmMut                     // writes through the place, exclusive borrows
	pmInsert                  // like pmMut; a top-level map entry is inserted if missing
)

// mutPlace lowers a place that will be written or mutably borrowed.
func (b *builder) mutPlace(e ast.Expr) Place { return b.placeM(e, pmMut) }

// placeOrTempM is placeOrTemp with a place mode.
func (b *builder) placeOrTempM(e ast.Expr, m placeMode) Place {
	if b.tv(e).Mode == types.Variable {
		return b.placeM(e, m)
	}
	return b.placeOrTemp(e)
}

// mapKeyRead lowers a lookup key: borrowed (K, or *r for a ref[K] key).
func (b *builder) mapKeyRead(e ast.Expr) Operand {
	if t := b.typeOf(e); t.Kind == types.Ref || t.Kind == types.MutRef {
		return b.readDeref(e)
	}
	return b.exprRead(e)
}

// mapKeyOwned lowers an inserted key: moved (or copied through a ref[K]
// of a Copy K, which the checker guarantees).
func (b *builder) mapKeyOwned(e ast.Expr, kt *types.Type) Operand {
	if t := b.typeOf(e); t.Kind == types.Ref || t.Kind == types.MutRef {
		return b.readDeref(e)
	}
	return b.exprTo(e, kt)
}

// mapIndex returns the map index info of e, or nil.
func (b *builder) mapIndex(e ast.Expr) (*ast.IndexExpr, *types.MapIndex) {
	ix, ok := types.Unparen(e).(*ast.IndexExpr)
	if !ok {
		return nil, nil
	}
	return ix, b.info.MapIndex[ix]
}

// mapPlace returns the place of the map indexed by ix (auto-dereferenced).
func (b *builder) mapPlace(ix *ast.IndexExpr, m placeMode) Place {
	if m == pmInsert {
		m = pmMut
	}
	return b.derefAll(b.placeOrTempM(ix.X, m))
}

// mapRefTemp emits t := MapRef(...) and returns t.
func (b *builder) mapRefTemp(ix *ast.IndexExpr, mi *types.MapIndex, m placeMode) LocalID {
	mp := b.mapPlace(ix, m)
	var key Operand
	if m == pmInsert {
		key = b.mapKeyOwned(ix.Index, mi.Map.Key)
	} else {
		key = b.mapKeyRead(ix.Index)
	}
	mode, mut := MapZero, false
	switch m {
	case pmMut:
		mode, mut = MapPanic, true
	case pmInsert:
		mode, mut = MapInsertKey, true
	}
	t := b.temp(types.NewRawRef(mi.Map.Elem, mut), ix.Pos())
	b.fn.Locals[t].Entry = types.ExprString(ix)
	b.assign(Place{Local: t}, &MapRef{Mut: mut, Map: mp, Key: key, Mode: mode, Pos: ix.Pos()}, true, ix.Pos())
	return t
}

// mapEntryPlace lowers m[k] used as a place to *t.
func (b *builder) mapEntryPlace(ix *ast.IndexExpr, mi *types.MapIndex, m placeMode) Place {
	return Place{Local: b.mapRefTemp(ix, mi, m)}.WithProj(Proj{Kind: ProjDeref})
}

// mapStore lowers m[k] = <val> (val is evaluated after the map and key).
func (b *builder) mapStore(ix *ast.IndexExpr, mi *types.MapIndex, val func() Operand, pos token.Pos) {
	mp := b.mapPlace(ix, pmMut)
	key := b.mapKeyOwned(ix.Index, mi.Map.Key)
	v := val()
	b.emit(&MapInsert{Map: mp, Key: key, Val: v, P: pos})
}

// store assigns rv to the target expression l (a map entry or a place).
func (b *builder) store(l ast.Expr, rv Rvalue, pos token.Pos) {
	if ix, mi := b.mapIndex(l); mi != nil {
		vt := mi.Map.Elem
		t := b.temp(vt, pos)
		b.assign(Place{Local: t}, rv, true, pos)
		b.mapStore(ix, mi, func() Operand { return placeOp(Place{Local: t}, vt) }, pos)
		return
	}
	b.assign(b.mutPlace(l), rv, false, pos)
}

// mapLit lowers a map composite literal: make, then insert in order.
func (b *builder) mapLit(e *ast.CompositeLit, t *types.Type) Rvalue {
	u := types.Under(t)
	tmp := b.temp(t, e.Pos())
	n := constOp(constant.MakeInt64(int64(len(e.Elts))), types.TInt)
	b.assign(Place{Local: tmp}, &Builtin{Name: "make", Args: []Operand{n}, Type: t}, true, e.Pos())
	for _, el := range e.Elts {
		kv := el.(*ast.KeyValueExpr)
		k := b.exprTo(kv.Key, u.Key)
		v := b.exprTo(kv.Value, u.Elem)
		b.emit(&MapInsert{Map: Place{Local: tmp}, Key: k, Val: v, P: kv.Pos()})
	}
	return &Use{Op: placeOp(Place{Local: tmp}, t)}
}

// deleteStmt lowers delete(m, k).
func (b *builder) deleteStmt(call *ast.CallExpr) {
	mp := b.derefAll(b.placeOrTempM(call.Args[0], pmMut))
	key := b.mapKeyRead(call.Args[1])
	b.emit(&MapDelete{Map: mp, Key: key, P: call.Pos()})
}

// commaOkMap lowers v, ok := m[k] (V Copy) and r, ok := &m[k]: a shared
// lookup that refers to a zero value when the key is missing.
func (b *builder) commaOkMap(rhs ast.Expr, store func(i int, rv Rvalue, pos token.Pos)) {
	r := types.Unparen(rhs)
	amp := false
	if u, ok := r.(*ast.UnaryExpr); ok && u.Op == token.AND {
		r, amp = types.Unparen(u.X), true
	}
	ix := r.(*ast.IndexExpr)
	mi := b.info.MapIndex[ix]
	t := b.mapRefTemp(ix, mi, pmRead)
	tt := b.fn.Locals[t].Type
	vt := mi.Map.Elem
	entry := Place{Local: t}.WithProj(Proj{Kind: ProjDeref})
	ok := b.temp(types.TBool, rhs.Pos())
	b.assign(Place{Local: ok}, &Builtin{Name: "mapfound", Args: []Operand{{Kind: OpCopy, Place: Place{Local: t}, Type: tt}}, Type: types.TBool}, true, rhs.Pos())
	if amp {
		store(0, &Ref{Place: entry, Pos: rhs.Pos()}, rhs.Pos())
	} else {
		store(0, &Use{Op: Operand{Kind: OpCopy, Place: entry, Type: vt}}, rhs.Pos())
	}
	store(1, &Use{Op: Operand{Kind: OpCopy, Place: Place{Local: ok}, Type: types.TBool}}, rhs.Pos())
}

// isCommaOkMap reports whether rhs is a comma-ok map lookup.
func (b *builder) isCommaOkMap(rhs ast.Expr) bool {
	r := types.Unparen(rhs)
	if u, ok := r.(*ast.UnaryExpr); ok && u.Op == token.AND {
		r = types.Unparen(u.X)
	}
	ix, ok := r.(*ast.IndexExpr)
	return ok && b.info.MapIndex[ix] != nil && b.info.MapIndex[ix].CommaOk
}

// rangeMap lowers a range loop over a map (shared) or a mut[map]
// (exclusive): the loop holds one reference r to the map and walks the
// live entries in insertion order with mapnext.
func (b *builder) rangeMap(s *ast.RangeStmt) {
	b.pushScope()
	pos := s.X.Pos()
	xt := b.typeOf(s.X)
	mutRange := xt.Kind == types.MutRef
	var mt *types.Type
	var coll Place
	b.withTemps(pos, func() {
		var rt *types.Type
		var rv Rvalue
		if mutRange {
			mt = xt.Elem
			rt = xt
			if b.tv(s.X).Mode == types.Variable {
				// reborrow a mut[map] variable for the loop
				rv = &Ref{Mut: true, Place: b.place(s.X).WithProj(Proj{Kind: ProjDeref}), Pos: pos}
			}
		} else {
			mt = xt
			rt = types.NewRef(xt)
			var src Place
			if b.tv(s.X).Mode == types.Variable {
				src = b.place(s.X)
			} else {
				t := b.newLocal("", xt, pos, LocalTemp)
				b.assignExpr(Place{Local: t}, s.X, xt, true)
				src = Place{Local: t}
			}
			rv = &Ref{Place: src, Pos: pos}
		}
		r := b.newLocal("", rt, pos, LocalTemp)
		if rv != nil {
			b.assign(Place{Local: r}, rv, true, pos)
		} else {
			b.assignExpr(Place{Local: r}, s.X, rt, true)
		}
		coll = Place{Local: r}.WithProj(Proj{Kind: ProjDeref})
	})
	u := types.Under(mt)
	idx := b.newLocal("", types.TInt, pos, LocalTemp)
	b.assign(Place{Local: idx}, &Use{Op: constOp(constant.MakeInt64(0), types.TInt)}, true, pos)
	idxOp := Operand{Kind: OpCopy, Place: Place{Local: idx}, Type: types.TInt}
	head, body, post, exit := b.newBlock(), b.newBlock(), b.newBlock(), b.newBlock()
	b.gotoBlock(head)
	b.cur = head
	b.assign(Place{Local: idx}, &Builtin{Name: "mapnext", Args: []Operand{{Kind: OpRead, Place: coll, Type: mt}, idxOp}, Type: types.TInt}, false, pos)
	c := b.newLocalNoScope("", types.TBool, pos, LocalTemp)
	b.assign(Place{Local: c}, &BinOp{Op: token.GEQ, X: idxOp, Y: constOp(constant.MakeInt64(0), types.TInt), Type: types.TBool}, true, pos)
	b.terminate(&If{Cond: Operand{Kind: OpCopy, Place: Place{Local: c}, Type: types.TBool}, Then: body.ID, Else: exit.ID})
	b.cur = body
	b.pushScope()
	bind := func(e ast.Expr, isKey bool) {
		if e == nil {
			return
		}
		if id, ok := e.(*ast.Ident); ok && id.Name == "_" {
			return
		}
		et := u.Elem
		if isKey {
			et = u.Key
		}
		ent := &MapEntry{Map: coll, Index: idxOp, Key: isKey, Mut: mutRange && !isKey}
		var rv Rvalue
		var vt *types.Type
		switch {
		case ent.Mut:
			vt = types.NewMutRef(et)
			rv = ent
		case types.IsCopy(et):
			vt = et
			t := b.newLocal("", types.NewRawRef(et, false), e.Pos(), LocalTemp)
			b.assign(Place{Local: t}, ent, true, e.Pos())
			rv = &Use{Op: Operand{Kind: OpCopy, Place: Place{Local: t}.WithProj(Proj{Kind: ProjDeref}), Type: et}}
		default:
			vt = types.NewRef(et)
			rv = ent
		}
		if s.Tok == token.DEFINE {
			id := e.(*ast.Ident)
			v := b.info.Defs[id].(*types.Var)
			lid := b.newLocal(id.Name, v.Type, id.Pos(), LocalUser)
			b.vars[v] = lid
			b.assign(Place{Local: lid}, rv, true, e.Pos())
			return
		}
		_ = vt
		b.store(e, rv, e.Pos())
	}
	bind(s.Key, true)
	bind(s.Value, false)
	b.loops = append(b.loops, &loopCtx{brk: exit.ID, cont: post.ID, depth: len(b.scopes) - 1})
	b.stmt(s.Body)
	b.loops = b.loops[:len(b.loops)-1]
	b.popScope(s.Body.Rbrace)
	b.gotoBlock(post)
	b.cur = post
	b.assign(Place{Local: idx}, &BinOp{Op: token.ADD, X: idxOp, Y: constOp(constant.MakeInt64(1), types.TInt), Type: types.TInt}, false, pos)
	b.gotoBlock(head)
	b.cur = exit
	b.popScope(s.End())
}
