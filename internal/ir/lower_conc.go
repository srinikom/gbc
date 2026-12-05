package ir

import (
	"go/ast"
	"go/constant"
	"go/token"

	"gbc/internal/types"
)

// Lowering of goroutines, channels, select and sync.WaitGroup
// (docs/design/0010-concurrency.md). Channel operations read the channel
// (a shared use: channels synchronize internally); sends move the value.

// recvRvalue lowers <-ch (or the comma-ok form, a (T, bool) tuple).
func (b *builder) recvRvalue(e *ast.UnaryExpr) Rvalue {
	ri := b.info.Recvs[e]
	ch := b.readDeref(e.X)
	if ri.CommaOk {
		return &Builtin{Name: "chanrecv2", Args: []Operand{ch}, Type: types.NewTuple(ri.Chan.Elem, types.TBool)}
	}
	return &Builtin{Name: "chanrecv", Args: []Operand{ch}, Type: ri.Chan.Elem}
}

// commaRecvType returns the (T, bool) type of a comma-ok receive, or nil.
func (b *builder) commaRecvType(e ast.Expr) *types.Type {
	u, ok := types.Unparen(e).(*ast.UnaryExpr)
	if !ok || u.Op != token.ARROW {
		return nil
	}
	if ri := b.info.Recvs[u]; ri != nil && ri.CommaOk {
		return types.NewTuple(ri.Chan.Elem, types.TBool)
	}
	return nil
}

func (b *builder) sendStmt(s *ast.SendStmt) {
	b.withTemps(s.End(), func() {
		ch := b.readDeref(s.Chan)
		elemT := types.Under(ch.Type).Elem
		v := b.exprTo(s.Value, elemT)
		b.emit(&Eval{Src: &Builtin{Name: "chansend", Args: []Operand{ch, v}, Type: types.TVoid}, P: s.Arrow})
	})
}

func (b *builder) goStmt(s *ast.GoStmt) {
	call := s.Call
	ci := b.info.Calls[call]
	b.withTemps(s.End(), func() {
		g := &Go{WG: -1, P: s.Pos()}
		switch ci.Kind {
		case types.CallFunc, types.CallMethod:
			g.Func = ci.Func
			g.Args = b.callArgs(call, ci)
		case types.CallValue:
			if fl, ok := types.Unparen(call.Fun).(*ast.FuncLit); ok {
				t := b.typeOf(call.Fun)
				tmp := b.temp(t, fl.Pos())
				b.assign(Place{Local: tmp}, b.makeClosure(fl, true, t), true, fl.Pos())
				g.Callee = placeOp(Place{Local: tmp}, t)
			} else {
				g.Callee = b.expr(call.Fun)
			}
			for i, a := range b.operands(call) {
				g.Args = append(g.Args, b.argTo(a, ci.Sig.Params[i]))
			}
			g.Sig = ci.Sig
		}
		b.emit(g)
	})
}

// wgStmt lowers wg.Go(func() {...}) and wg.Wait().
func (b *builder) wgStmt(call *ast.CallExpr, ci *types.CallInfo) {
	wg := b.vars[ci.WG]
	if ci.Name == "Wait" {
		b.emit(&WGWait{WG: wg, P: call.Pos()})
		return
	}
	fl := types.Unparen(call.Args[0]).(*ast.FuncLit)
	b.withTemps(call.End(), func() {
		t := b.typeOf(fl)
		mc := b.makeClosure(fl, false, t)
		mc.Spawn = true
		mc.ByVal = spawnByVal(mc, b.info.Lits[fl], b.prog.sharedCallable)
		tmp := b.temp(t, fl.Pos())
		b.assign(Place{Local: tmp}, mc, true, fl.Pos())
		b.emit(&Go{Callee: Operand{Kind: OpMove, Place: Place{Local: tmp}, Type: t}, Sig: t, WG: wg, P: call.Pos()})
	})
}

// spawnByVal decides how the literal of wg.Go captures each variable: a
// Copy value it does not modify is copied, a reference (mut, mutview,
// func) it does not assign is moved, except a shared-callable closure it
// only calls, which is borrowed (0032 decision 2), and everything else is
// borrowed.
func spawnByVal(mc *MakeClosure, lit *types.Func, shared func(*types.Var) bool) []bool {
	fn := mc.Fn
	out := make([]bool, len(mc.Places))
	for i, id := range fn.Captures {
		vt := lit.Captures[i].Type
		mutCap := fn.Locals[id].Type.Kind == types.MutRef
		switch {
		case types.IsCopy(vt):
			out[i] = !mutCap
		case vt.Kind == types.Fn && !mutCap && (vt.SyncMark || shared(lit.Captures[i])):
			// called through a shared borrow: several goroutines may
			// borrow it
		case vt.Kind == types.MutRef || vt.Kind == types.MutView || vt.Kind == types.Fn:
			out[i] = !assignsCapture(fn, id)
		}
	}
	return out
}

// escapeByVal decides how a returned borrowing literal captures each
// variable (0034 decision 1): the function's frame is gone when the
// literal runs, so Copy values (references and views included) are
// copied into its environment, even those it modifies (nothing else can
// observe the variable afterwards), and references it does not assign
// (mut, mutview, func) are moved. Other variables stay borrowed, which
// the borrow checker rejects as a reference to a local escaping.
func escapeByVal(mc *MakeClosure, lit *types.Func) []bool {
	fn := mc.Fn
	out := make([]bool, len(mc.Places))
	for i, id := range fn.Captures {
		vt := lit.Captures[i].Type
		switch {
		case types.IsCopy(vt):
			out[i] = true
		case vt.Kind == types.MutRef || vt.Kind == types.MutView || vt.Kind == types.Fn:
			out[i] = !assignsCapture(fn, id)
		}
	}
	return out
}

// assignsCapture reports whether the body of fn assigns, takes, moves or
// mutably borrows the captured variable itself (*id), as opposed to data
// reached through it.
func assignsCapture(fn *Func, id LocalID) bool {
	self := func(p Place) bool {
		return p.Local == id && len(p.Proj) == 1 && p.Proj[0].Kind == ProjDeref
	}
	found := false
	op := func(o Operand) {
		if o.Kind == OpMove && self(o.Place) {
			found = true
		}
	}
	for _, bl := range fn.Blocks {
		for _, s := range bl.Stmts {
			switch s := s.(type) {
			case *Assign:
				if self(s.Dst) {
					found = true
				}
				switch r := s.Src.(type) {
				case *Ref:
					if r.Mut && self(r.Place) {
						found = true
					}
				case *Take:
					if self(r.Place) {
						found = true
					}
				}
				for _, o := range rvalueOps(s.Src) {
					op(o)
				}
			case *Eval:
				for _, o := range rvalueOps(s.Src) {
					op(o)
				}
			case *AppendInPlace:
				if self(s.Place) {
					found = true
				}
			case *Swap:
				if self(s.A) || self(s.B) {
					found = true
				}
			}
		}
	}
	return found
}

// rvalueOps returns the operands of an rvalue.
func rvalueOps(rv Rvalue) []Operand {
	switch r := rv.(type) {
	case *Use:
		return []Operand{r.Op}
	case *BinOp:
		return []Operand{r.X, r.Y}
	case *UnOp:
		return []Operand{r.X}
	case *Call:
		return r.Args
	case *CallValue:
		return r.Args
	case *CallIface:
		return r.Args
	case *Builtin:
		return r.Args
	case *Aggregate:
		return r.Ops
	case *MakeClosure:
		return r.Ops
	case *Fmt:
		return r.AllArgs()
	}
	return nil
}

func (b *builder) rangeChan(s *ast.RangeStmt) {
	b.pushScope()
	pos := s.X.Pos()
	xt := b.typeOf(s.X)
	var src Place
	b.withTemps(pos, func() {
		if b.tv(s.X).Mode == types.Variable {
			src = b.place(s.X)
		} else {
			t := b.newLocal("", xt, pos, LocalTemp)
			b.assignExpr(Place{Local: t}, s.X, xt, true)
			src = Place{Local: t}
		}
	})
	// the loop holds a shared borrow of the channel
	chP := b.derefAll(src)
	ct := b.fn.PlaceType(chP)
	r := b.newLocal("", types.NewRef(ct), pos, LocalTemp)
	b.assign(Place{Local: r}, &Ref{Place: chP, Pos: pos}, true, pos)
	ch := Operand{Kind: OpRead, Place: Place{Local: r}.WithProj(Proj{Kind: ProjDeref}), Type: ct}
	elemT := types.Under(ct).Elem
	tt := types.NewTuple(elemT, types.TBool)
	tup := b.newLocal("", tt, pos, LocalTemp)
	head, body, exit := b.newBlock(), b.newBlock(), b.newBlock()
	b.gotoBlock(head)
	b.cur = head
	b.assign(Place{Local: tup}, &Builtin{Name: "chanrecv2", Args: []Operand{ch}, Type: tt}, false, pos)
	ok := Operand{Kind: OpCopy, Place: Place{Local: tup}.WithProj(Proj{Kind: ProjField, Field: 1}), Type: types.TBool}
	b.terminate(&If{Cond: ok, Then: body.ID, Else: exit.ID})
	b.cur = body
	b.pushScope()
	if s.Key != nil {
		if id, isID := s.Key.(*ast.Ident); !isID || id.Name != "_" {
			val := placeOp(Place{Local: tup}.WithProj(Proj{Kind: ProjField, Field: 0}), elemT)
			if s.Tok == token.DEFINE {
				v := b.info.Defs[id].(*types.Var)
				lid := b.newLocal(id.Name, v.Type, id.Pos(), LocalUser)
				b.vars[v] = lid
				b.assign(Place{Local: lid}, &Use{Op: val}, true, id.Pos())
			} else {
				b.withTemps(s.Key.Pos(), func() { b.store(s.Key, &Use{Op: val}, s.Key.Pos()) })
			}
		}
	}
	b.pushLoop(s, &loopCtx{brk: exit.ID, cont: head.ID, depth: len(b.scopes) - 1})
	b.stmt(s.Body)
	b.loops = b.loops[:len(b.loops)-1]
	b.popScope(s.Body.Rbrace)
	b.gotoBlock(head)
	b.cur = exit
	b.popScope(s.End())
}

func (b *builder) selectStmt(s *ast.SelectStmt) {
	b.pushScope()
	pos := s.Pos()
	idx := b.newLocal("", types.TInt, pos, LocalTemp)
	sel := &Select{Index: idx, P: pos}
	type arm struct {
		cc       *ast.CommClause
		index    int
		recv, ok LocalID
		elemT    *types.Type
	}
	var arms []arm
	for _, cl := range s.Body.List {
		cc := cl.(*ast.CommClause)
		a := arm{cc: cc, index: -1, recv: -1, ok: -1}
		var recvX *ast.UnaryExpr
		needOK := false
		switch comm := cc.Comm.(type) {
		case nil:
			sel.Default = true
		case *ast.SendStmt:
			ch := b.readDeref(comm.Chan)
			elemT := types.Under(ch.Type).Elem
			v := b.exprTo(comm.Value, elemT)
			tmp := b.newLocal("", elemT, comm.Value.Pos(), LocalTemp)
			b.assign(Place{Local: tmp}, &Use{Op: v}, true, comm.Value.Pos())
			a.index = len(sel.Cases)
			sel.Cases = append(sel.Cases, SelectCase{Send: true, Chan: ch, Val: placeOp(Place{Local: tmp}, elemT), Recv: -1, OK: -1})
		case *ast.ExprStmt:
			recvX = types.Unparen(comm.X).(*ast.UnaryExpr)
		case *ast.AssignStmt:
			recvX = types.Unparen(comm.Rhs[0]).(*ast.UnaryExpr)
			needOK = len(comm.Lhs) == 2
		}
		if recvX != nil {
			ch := b.readDeref(recvX.X)
			a.elemT = types.Under(ch.Type).Elem
			a.recv = b.newLocal("", a.elemT, recvX.Pos(), LocalTemp)
			if needOK {
				a.ok = b.newLocal("", types.TBool, recvX.Pos(), LocalTemp)
			}
			a.index = len(sel.Cases)
			sel.Cases = append(sel.Cases, SelectCase{Chan: ch, Recv: a.recv, OK: a.ok})
		}
		arms = append(arms, a)
	}
	b.emit(sel)
	join := b.newBlock()
	b.pushLoop(s, &loopCtx{brk: join.ID, cont: -1, depth: len(b.scopes)})
	idxOp := Operand{Kind: OpCopy, Place: Place{Local: idx}, Type: types.TInt}
	for _, a := range arms {
		body, next := b.newBlock(), b.newBlock()
		c := b.newLocalNoScope("", types.TBool, a.cc.Pos(), LocalTemp)
		b.assign(Place{Local: c}, &BinOp{Op: token.EQL, X: idxOp, Y: constOp(constant.MakeInt64(int64(a.index)), types.TInt), Type: types.TBool}, true, a.cc.Pos())
		b.terminate(&If{Cond: Operand{Kind: OpCopy, Place: Place{Local: c}, Type: types.TBool}, Then: body.ID, Else: next.ID})
		b.cur = body
		b.pushScope()
		if as, ok := a.cc.Comm.(*ast.AssignStmt); ok {
			vals := []Operand{placeOp(Place{Local: a.recv}, a.elemT)}
			if a.ok >= 0 {
				vals = append(vals, Operand{Kind: OpCopy, Place: Place{Local: a.ok}, Type: types.TBool})
			}
			for i, l := range as.Lhs {
				id, isID := l.(*ast.Ident)
				if isID && id.Name == "_" {
					continue
				}
				if as.Tok == token.DEFINE {
					v := b.info.Defs[id].(*types.Var)
					lid := b.newLocal(id.Name, v.Type, id.Pos(), LocalUser)
					b.vars[v] = lid
					b.assign(Place{Local: lid}, &Use{Op: vals[i]}, true, id.Pos())
				} else {
					l := l
					b.withTemps(l.Pos(), func() { b.store(l, &Use{Op: vals[i]}, l.Pos()) })
				}
			}
		}
		b.stmtList(a.cc.Body)
		b.popScope(a.cc.End())
		b.gotoBlock(join)
		b.cur = next
	}
	b.gotoBlock(join)
	b.loops = b.loops[:len(b.loops)-1]
	b.cur = join
	b.popScope(s.End())
}
