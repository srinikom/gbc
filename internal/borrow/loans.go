package borrow

import (
	"gbc/internal/diag"
	"gbc/internal/ir"
	"gbc/internal/types"
)

// liveness computes live-out sets of locals for every block (backward).
func (c *funcChecker) liveness() []bitset {
	n := len(c.fn.Locals)
	liveIn := make([]bitset, len(c.fn.Blocks))
	liveOut := make([]bitset, len(c.fn.Blocks))
	for i := range c.fn.Blocks {
		liveIn[i] = newBitset(n)
		liveOut[i] = newBitset(n)
	}
	changed := true
	for changed {
		changed = false
		for i := len(c.rpo) - 1; i >= 0; i-- {
			b := c.rpo[i]
			blk := c.fn.Blocks[b]
			out := newBitset(n)
			if blk.Term != nil {
				for _, s := range blk.Term.Succs() {
					out.union(liveIn[s])
				}
			}
			liveOut[b] = out
			st := out.copy()
			c.liveTerm(blk, st)
			for j := len(blk.Stmts) - 1; j >= 0; j-- {
				c.liveStmt(blk.Stmts[j], st)
			}
			if !st.equal(liveIn[b]) {
				liveIn[b] = st
				changed = true
			}
		}
	}
	return liveOut
}

func (c *funcChecker) liveTerm(blk *ir.Block, st bitset) {
	if blk.Term != nil {
		for _, a := range termAccesses(blk.Term) {
			usedLocals(a, func(l ir.LocalID) { st.set(int(l)) })
		}
	}
}

// liveStmt transforms live-after into live-before for one statement.
func (c *funcChecker) liveStmt(s ir.Stmt, st bitset) {
	acc := stmtAccesses(s)
	for _, a := range acc {
		if a.dst && a.place.IsLocal() {
			st.clear(int(a.place.Local))
		}
	}
	for _, a := range acc {
		usedLocals(a, func(l ir.LocalID) { st.set(int(l)) })
	}
}

// loanState maps each reference local to the set of loans it may hold.
type loanState []bitset

func (c *funcChecker) newLoanState() loanState {
	ls := make(loanState, len(c.fn.Locals))
	for i := range ls {
		if c.isRef[i] {
			ls[i] = newBitset(len(c.loans))
		}
	}
	return ls
}

func (ls loanState) copy() loanState {
	out := make(loanState, len(ls))
	for i, b := range ls {
		if b != nil {
			out[i] = b.copy()
		}
	}
	return out
}

func (ls loanState) union(o loanState) bool {
	changed := false
	for i, b := range ls {
		if b != nil && b.union(o[i]) {
			changed = true
		}
	}
	return changed
}

func (ls loanState) equal(o loanState) bool {
	for i, b := range ls {
		if b != nil && !b.equal(o[i]) {
			return false
		}
	}
	return true
}

// heldBy returns the loans an operand's value may hold.
func (c *funcChecker) operandLoans(ls loanState, op ir.Operand, into bitset) {
	if (op.Kind == ir.OpCopy || op.Kind == ir.OpMove) && op.Place.IsLocal() && c.isRef[op.Place.Local] {
		into.union(ls[op.Place.Local])
	}
}

func (c *funcChecker) loanTransfer(ls loanState, s ir.Stmt) {
	switch s := s.(type) {
	case *ir.Assign:
		if !s.Dst.IsLocal() || !c.isRef[s.Dst.Local] {
			return
		}
		nb := newBitset(len(c.loans))
		switch r := s.Src.(type) {
		case *ir.Ref, *ir.SliceRef:
			var p ir.Place
			if rr, ok := r.(*ir.Ref); ok {
				p = rr.Place
			} else {
				p = r.(*ir.SliceRef).Place
			}
			for _, l := range c.loanAt[s] {
				nb.set(l)
			}
			if len(p.Proj) > 0 && p.Proj[0].Kind == ir.ProjDeref && c.isRef[p.Local] {
				nb.union(ls[p.Local])
			}
		case *ir.FnBorrow, *ir.MakeClosure:
			// Closures and func reborrows also inherit the loans of any
			// reference-typed variable they borrow (whole or through *).
			for _, l := range c.loanAt[s] {
				nb.set(l)
			}
			var places []ir.Place
			if fb, ok := r.(*ir.FnBorrow); ok {
				places = []ir.Place{fb.Place}
			} else {
				places = r.(*ir.MakeClosure).Places
			}
			for _, p := range places {
				if c.isRef[p.Local] {
					nb.union(ls[p.Local])
				}
			}
		case *ir.MapRef:
			for _, l := range c.loanAt[s] {
				nb.set(l)
			}
			if p := r.Map; len(p.Proj) > 0 && p.Proj[0].Kind == ir.ProjDeref && c.isRef[p.Local] {
				nb.union(ls[p.Local])
			}
		case *ir.MapEntry:
			// an entry of the map the loop's reference designates: it
			// holds that reference's loans
			if p := r.Map; len(p.Proj) > 0 && p.Proj[0].Kind == ir.ProjDeref && c.isRef[p.Local] {
				nb.union(ls[p.Local])
			}
		case *ir.Use:
			c.operandLoans(ls, r.Op, nb)
		case *ir.Call:
			for _, a := range r.Args {
				c.operandLoans(ls, a, nb)
			}
		}
		ls[s.Dst.Local] = nb
		// Overwriting a reference kills the loans taken through it (*d…):
		// *d now denotes different memory, and every holder of such a loan
		// also inherited d's own loans, which keep protecting the original
		// data (NLL's kill rule; enables m = mut(m[i:])).
		if kill := c.derefLoans[s.Dst.Local]; kill != nil {
			for _, b := range ls {
				if b != nil {
					b.subtract(kill)
				}
			}
		}
	case *ir.StorageDead:
		if c.isRef[s.Local] {
			ls[s.Local] = newBitset(len(c.loans))
		}
	}
}

// overlap reports whether two places may refer to overlapping memory.
func overlap(a, b ir.Place) bool {
	if a.Local != b.Local {
		return false
	}
	n := len(a.Proj)
	if len(b.Proj) < n {
		n = len(b.Proj)
	}
	for i := 0; i < n; i++ {
		pa, pb := a.Proj[i], b.Proj[i]
		if pa.Kind != pb.Kind {
			return true // conservative
		}
		if pa.Kind == ir.ProjField && pa.Field != pb.Field {
			return false
		}
	}
	return true
}

// throughRefDeref reports whether loan place lp dereferences a reference at
// or below the access place ap (so destroying/reassigning ap does not
// invalidate the borrowed data).
func (c *funcChecker) throughRefDeref(ap, lp ir.Place) bool {
	if len(lp.Proj) <= len(ap.Proj) {
		return false
	}
	t := c.fn.PlaceType(ap)
	for _, pr := range lp.Proj[len(ap.Proj):] {
		if pr.Kind == ir.ProjDeref && types.IsRef(t) {
			return true
		}
		t = ir.ProjType(t, pr)
	}
	return false
}

func (c *funcChecker) conflicts(a access, l loan) bool {
	if !overlap(a.place, l.place) {
		return false
	}
	switch a.kind {
	case accRead, accBorrowShared:
		return l.mut
	case accDead, accWrite:
		if c.throughRefDeref(a.place, l.place) {
			return false
		}
		return true
	}
	return true // move, take, mutable borrow
}

func (c *funcChecker) borrowAnalysis(liveOut []bitset) {
	if len(c.loans) == 0 {
		return
	}
	in := make([]loanState, len(c.fn.Blocks))
	out := make([]loanState, len(c.fn.Blocks))
	for i := range c.fn.Blocks {
		in[i] = c.newLoanState()
		out[i] = c.newLoanState()
	}
	changed := true
	for changed {
		changed = false
		for _, b := range c.rpo {
			if b != 0 {
				st := c.newLoanState()
				for _, p := range c.preds[b] {
					st.union(out[p])
				}
				in[b] = st
			}
			st := in[b].copy()
			for _, s := range c.fn.Blocks[b].Stmts {
				c.loanTransfer(st, s)
			}
			if !st.equal(out[b]) {
				out[b] = st
				changed = true
			}
		}
	}
	for _, b := range c.rpo {
		c.checkBlock(b, in[b].copy(), liveOut[b])
	}
}

func (c *funcChecker) checkBlock(b ir.BlockID, ls loanState, liveOutB bitset) {
	blk := c.fn.Blocks[b]
	// Per-statement live-out sets, computed backward.
	outs := make([]bitset, len(blk.Stmts)+1)
	st := liveOutB.copy()
	c.liveTerm(blk, st)
	outs[len(blk.Stmts)] = liveOutB.copy()
	for j := len(blk.Stmts) - 1; j >= 0; j-- {
		outs[j] = st.copy()
		c.liveStmt(blk.Stmts[j], st)
	}
	for j, s := range blk.Stmts {
		acc := stmtAccesses(s)
		// Locals used by this statement hold loans that must stay valid
		// while its operands are evaluated.
		used := newBitset(len(c.fn.Locals))
		for _, a := range acc {
			usedLocals(a, func(l ir.LocalID) { used.set(int(l)) })
		}
		for _, a := range acc {
			holders := outs[j].copy()
			if !a.dst {
				holders.union(used)
			}
			c.checkAccess(a, ls, holders)
		}
		c.loanTransfer(ls, s)
	}
	if blk.Term != nil {
		for _, a := range termAccesses(blk.Term) {
			holders := liveOutB.copy()
			usedLocals(a, func(l ir.LocalID) { holders.set(int(l)) })
			c.checkAccess(a, ls, holders)
		}
		if _, ok := blk.Term.(*ir.Return); ok && c.fn.Ret >= 0 && c.isRef[c.fn.Ret] {
			c.checkReturn(ls[c.fn.Ret], blk.Term.(*ir.Return))
		}
	}
}

func (c *funcChecker) checkAccess(a access, ls loanState, holders bitset) {
	if a.dst && a.init && a.place.IsLocal() {
		return // fresh initialization of a local cannot conflict
	}
	reported := false
	holders.each(func(h int) {
		if reported || ls[h] == nil {
			return
		}
		ls[h].each(func(li int) {
			if reported {
				return
			}
			l := c.loans[li]
			if !c.conflicts(a, l) {
				return
			}
			reported = true
			c.reportConflict(a, l, ir.LocalID(h))
		})
	})
}

func (c *funcChecker) reportConflict(a access, l loan, holder ir.LocalID) {
	name := c.placeName(a.place)
	lname := c.placeName(l.place)
	var d *diag.Diagnostic
	cat := diag.Borrow
	switch a.kind {
	case accRead:
		d = c.errorf(a.pos, cat, "cannot use %s because it is mutably borrowed", name)
	case accWrite:
		if a.mapOp != "" {
			d = c.errorf(a.pos, cat, "cannot %s map %s because it is borrowed", a.mapOp, name)
		} else {
			d = c.errorf(a.pos, cat, "cannot assign to %s because it is borrowed", name)
		}
	case accMove:
		d = c.errorf(a.pos, cat, "cannot move out of %s because it is borrowed", name)
	case accTake:
		d = c.errorf(a.pos, cat, "cannot take %s because it is borrowed", name)
	case accBorrowShared:
		d = c.errorf(a.pos, cat, "cannot borrow %s as shared because it is also borrowed as mutable", name)
	case accBorrowMut:
		if a.mapOp != "" {
			d = c.errorf(a.pos, cat, "cannot %s map %s because it is borrowed", a.mapOp, name)
		} else if l.mut {
			d = c.errorf(a.pos, cat, "cannot borrow %s as mutable more than once at a time", name)
		} else {
			d = c.errorf(a.pos, cat, "cannot borrow %s as mutable because it is also borrowed as shared", name)
		}
	case accDead:
		cat = diag.Lifetime
		if c.fn.Locals[a.place.Local].Kind == ir.LocalTemp {
			d = c.errorf(l.pos, cat, "temporary value dropped while borrowed")
			c.note(d, a.pos, "temporary value is destroyed here, while still borrowed")
		} else {
			d = c.errorf(l.pos, cat, "%s does not live long enough", c.placeName(ir.Place{Local: a.place.Local}))
			c.note(d, a.pos, "%s is destroyed here, while still borrowed", c.placeName(ir.Place{Local: a.place.Local}))
		}
		if use := c.laterUse(holder, a.pos); use.IsValid() {
			c.note(d, use, "borrow later used here")
		}
		return
	}
	kind := "borrowed"
	if l.mut {
		kind = "mutably borrowed"
	}
	c.note(d, l.pos, "%s is %s here", lname, kind)
	if use := c.laterUse(holder, a.pos); use.IsValid() {
		c.note(d, use, "borrow later used here")
	}
}

// checkReturn verifies that a returned reference only borrows data behind
// reference parameters.
func (c *funcChecker) checkReturn(held bitset, ret *ir.Return) {
	held.each(func(li int) {
		l := c.loans[li]
		loc := c.fn.Locals[l.place.Local]
		if types.IsRef(loc.Type) && len(l.place.Proj) > 0 && l.place.Proj[0].Kind == ir.ProjDeref {
			// data behind a reference: a parameter's referent outlives the
			// call; any other reference local's own loans were inherited by
			// the reborrow and are checked separately
			return
		}
		var d *diag.Diagnostic
		switch loc.Kind {
		case ir.LocalParam:
			d = c.errorf(ret.P, diag.Lifetime, "cannot return a reference to %s: parameter %s is owned by this function and destroyed when it returns", c.placeName(l.place), loc.Name)
		case ir.LocalTemp:
			d = c.errorf(ret.P, diag.Lifetime, "cannot return a reference to a temporary value")
		default:
			d = c.errorf(ret.P, diag.Lifetime, "cannot return a reference to local variable %s", loc.Name)
		}
		c.note(d, l.pos, "borrowed here")
	})
}
