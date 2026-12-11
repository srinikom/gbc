package borrow

import (
	"go/token"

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
	c.liveIn_ = liveIn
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
			c.liveBlock(b, st, nil)
			if !st.equal(liveIn[b]) {
				liveIn[b] = st
				changed = true
			}
		}
	}
	return liveOut
}

// liveBlock transforms the live-out set st of block b into its live-in
// set. If outs is non-nil, outs[j] receives the set live after statement
// j. At a panic point the locals live in the landing block are live too,
// and so are the borrowing values with Drop it may destroy.
func (c *funcChecker) liveBlock(b ir.BlockID, st bitset, outs []bitset) {
	blk := c.fn.Blocks[b]
	landing := func(j int) {
		if !c.panics[b][j] {
			return
		}
		st.union(c.liveIn_[blk.Unwind])
		if c.dropLive != nil && c.dropLive[b] != nil && c.dropLive[b][j] != nil {
			st.union(c.dropLive[b][j])
		}
	}
	landing(len(blk.Stmts))
	if outs != nil {
		outs[len(blk.Stmts)] = st.copy()
	}
	c.liveTerm(blk, st)
	landing(len(blk.Stmts))
	for j := len(blk.Stmts) - 1; j >= 0; j-- {
		landing(j)
		if outs != nil {
			outs[j] = st.copy()
		}
		c.liveStmt(blk.Stmts[j], st, blk.Landing || !c.dropMayRead(b, j))
		landing(j)
	}
}

func (c *funcChecker) liveTerm(blk *ir.Block, st bitset) {
	if blk.Term != nil {
		for _, a := range termAccesses(blk.Term) {
			usedLocals(a, func(l ir.LocalID) { st.set(int(l)) })
		}
	}
}

// dropLiveness computes dropLive: for each panic point, the locals whose
// destruction by the landing block reads borrowed data (user Drop on a
// borrowing value) and that may hold a value there. Landing blocks
// destroy every local, so their Drop statements are not uses by
// themselves (most locals are already gone at most panic points).
func (c *funcChecker) dropLiveness() {
	var tracked []ir.LocalID
	for i, d := range c.dropUse {
		if d {
			tracked = append(tracked, ir.LocalID(i))
		}
	}
	if len(tracked) == 0 {
		return
	}
	n := len(c.fn.Locals)
	in := make([]bitset, len(c.fn.Blocks))
	out := make([]bitset, len(c.fn.Blocks))
	for i := range c.fn.Blocks {
		in[i], out[i] = newBitset(n), newBitset(n)
	}
	// maybe-initialized = not definitely uninitialized; derived from the
	// paths' maybe-uninitialized state is not enough (it cannot tell
	// "maybe" from "definitely"), so run a small forward analysis.
	transfer := func(s ir.Stmt, st bitset) {
		for _, a := range c.accesses(s) {
			if !a.place.IsLocal() || !c.dropUse[a.place.Local] {
				continue
			}
			switch a.kind {
			case accWrite:
				st.set(int(a.place.Local))
			case accMove, accDead, accTake:
				st.clear(int(a.place.Local))
			}
		}
	}
	c.dropLive = make([][]bitset, len(c.fn.Blocks))
	c.dropReads = make([][]bool, len(c.fn.Blocks))
	changed := true
	for changed {
		changed = false
		for _, b := range c.rpo {
			blk := c.fn.Blocks[b]
			st := newBitset(n)
			for _, p := range c.preds[b] {
				st.union(out[p])
			}
			for _, p := range c.unwindPreds[b] {
				st.union(out[p]) // conservative: may-init anywhere in p
				st.union(in[p])
			}
			in[b] = st.copy()
			pts := make([]bitset, len(blk.Stmts)+1)
			reads := make([]bool, len(blk.Stmts))
			for j, s := range blk.Stmts {
				if c.panics[b][j] {
					pts[j] = st.copy()
				}
				if d, ok := s.(*ir.Drop); ok && d.Place.IsLocal() && c.dropUse[d.Place.Local] {
					reads[j] = st.has(int(d.Place.Local))
				}
				before := st.copy()
				transfer(s, st)
				if c.panics[b][j] {
					// a statement that panics has not stored into the
					// local it initializes (the store is its last
					// effect), so that local is not destroyed by the
					// landing block unless it held a value before
					after := st.copy()
					for _, a := range c.accesses(s) {
						if a.dst && a.init && a.place.IsLocal() && !before.has(int(a.place.Local)) {
							after.clear(int(a.place.Local))
						}
					}
					pts[j].union(after)
				}
			}
			if c.panics[b][len(blk.Stmts)] {
				pts[len(blk.Stmts)] = st.copy()
			}
			c.dropLive[b] = pts
			c.dropReads[b] = reads
			if !st.equal(out[b]) {
				out[b] = st
				changed = true
			}
		}
	}
}

// dropMayRead reports whether statement j of block b, if it destroys a
// borrowing value with a user Drop, may find the value still there: after
// g.Release() / g.Unlock() moved a guard out, its scope-end Drop is a
// no-op and does not keep the guard's loans alive.
func (c *funcChecker) dropMayRead(b ir.BlockID, j int) bool {
	if c.dropReads == nil || c.dropReads[b] == nil {
		return true
	}
	if _, ok := c.fn.Blocks[b].Stmts[j].(*ir.Drop); !ok {
		return true
	}
	return c.dropReads[b][j]
}

// liveStmt transforms live-after into live-before for one statement.
// noDropUse: a Drop statement does not read the dropped value (landing
// blocks; values already moved out).
func (c *funcChecker) liveStmt(s ir.Stmt, st bitset, noDropUse bool) {
	acc := c.accesses(s)
	for _, a := range acc {
		if a.dst && a.place.IsLocal() {
			st.clear(int(a.place.Local))
		}
	}
	for _, a := range acc {
		usedLocals(a, func(l ir.LocalID) { st.set(int(l)) })
	}
	// Destroying a borrowing value with a user Drop uses its references.
	if d, ok := s.(*ir.Drop); ok && !noDropUse && d.Place.IsLocal() && c.dropUse[d.Place.Local] {
		st.set(int(d.Place.Local))
	}
}

// loanState holds, for each local that holds loans, the set of loans it
// may hold ([0, n)), and for references the loans held by the value they
// point to ("inner" loans, [n, 2n)); n is the number of locals. Locals
// with several lifetime positions have their position sets after that
// (slots.go, 0049).
type loanState []bitset

func (c *funcChecker) newLoanState() loanState {
	n := len(c.fn.Locals)
	ls := make(loanState, c.stateLen)
	for i := 0; i < n; i++ {
		if c.isRef[i] {
			ls[i] = newBitset(len(c.loans))
			ls[n+i] = newBitset(len(c.loans))
			for k := 0; k < c.outerN[i] && c.outerN[i] > 1; k++ {
				ls[c.outerAt[i]+k] = newBitset(len(c.loans))
			}
			for k := 0; k < c.innerN[i] && c.innerN[i] > 1; k++ {
				ls[c.innerAt[i]+k] = newBitset(len(c.loans))
			}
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

// copyFrom sets ls to o (same shape), copying the bits: transfers may
// replace a local's set, so storage is never shared.
func (ls loanState) copyFrom(o loanState) {
	for i, b := range o {
		if b == nil {
			continue
		}
		if ls[i] == nil || len(ls[i]) != len(b) {
			ls[i] = b.copy()
		} else {
			copy(ls[i], b)
		}
	}
}

func (ls loanState) clear() {
	for _, b := range ls {
		for i := range b {
			b[i] = 0
		}
	}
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

func (c *funcChecker) inner(ls loanState, l ir.LocalID) bitset { return ls[len(c.fn.Locals)+int(l)] }

// derefAt0 reports whether p dereferences its base reference local first.
func (c *funcChecker) derefAt0(p ir.Place) bool {
	return len(p.Proj) > 0 && p.Proj[0].Kind == ir.ProjDeref && types.IsRef(c.fn.Locals[p.Local].Type)
}

// valueLoans adds the loans held by the value stored at p.
func (c *funcChecker) valueLoans(ls loanState, p ir.Place, into bitset) {
	if !c.isRef[p.Local] || (len(p.Proj) > 0 && !types.Borrows(c.fn.PlaceType(p))) {
		return
	}
	if len(p.Proj) > 0 && (c.derefAt0(p) && c.innerN[p.Local] > 1 || !c.derefAt0(p) && c.outerN[p.Local] > 1) {
		// a part of a value with several positions: only the positions
		// it may hold (0049)
		for _, b := range c.valueSets(ls, p) {
			into.union(b)
		}
		return
	}
	if c.derefAt0(p) {
		into.union(c.inner(ls, p.Local))
	} else {
		into.union(ls[p.Local])
	}
}

// innerLoans adds the loans held by the value the reference stored at p
// points to.
func (c *funcChecker) innerLoans(ls loanState, p ir.Place, into bitset) {
	if c.isRef[p.Local] && !c.derefAt0(p) {
		into.union(c.inner(ls, p.Local))
	}
}

// operandLoans adds the loans an operand's value may hold.
func (c *funcChecker) operandLoans(ls loanState, op ir.Operand, into bitset) {
	if op.Kind == ir.OpCopy || op.Kind == ir.OpMove || op.Kind == ir.OpRead {
		c.valueLoans(ls, op.Place, into)
	}
}

func (c *funcChecker) operandInner(ls loanState, op ir.Operand, into bitset) {
	if op.Kind == ir.OpCopy || op.Kind == ir.OpMove || op.Kind == ir.OpRead {
		c.innerLoans(ls, op.Place, into)
	}
}

// rootLoans adds the loans that keep place p valid: those of the last
// reference dereferenced on its path (the loans held by that reference
// value), or of its base local when it goes through no reference.
func (c *funcChecker) rootLoans(ls loanState, p ir.Place, into bitset) {
	if !c.isRef[p.Local] {
		return
	}
	t := c.fn.Locals[p.Local].Type
	last := -1
	for i, pr := range p.Proj {
		if pr.Kind == ir.ProjDeref && types.IsRef(t) {
			last = i
		}
		t = ir.ProjType(t, pr)
	}
	if last <= 0 {
		into.union(ls[p.Local])
		return
	}
	prefix := ir.Place{Local: p.Local, Proj: p.Proj[:last]}
	c.valueLoans(ls, prefix, into)
	// Data behind an exclusive reference stored behind another reference
	// stays exclusive only while that outer reference is held: the borrow
	// also keeps everything that keeps the stored reference valid (as in
	// Rust, &'s &'a mut T yields at most a &'s T).
	if k := c.fn.PlaceType(prefix).Kind; k == types.MutRef || k == types.MutView {
		c.rootLoans(ls, prefix, into)
	}
}

// rvalueLoans computes the loans (nb) and inner loans (ni) of the value
// an assignment produces, and, where the value has several lifetime
// positions, its position sets (outer) or its pointee's (inner); nil:
// the whole set in every position.
func (c *funcChecker) rvalueLoans(ls loanState, s *ir.Assign, nb, ni bitset) (outer, inner []bitset) {
	for _, l := range c.loanAt[s] {
		nb.set(l)
	}
	switch r := s.Src.(type) {
	case *ir.Ref:
		c.rootLoans(ls, r.Place, nb)
		c.valueLoans(ls, r.Place, ni)
		if sets := c.valueSets(ls, r.Place); len(sets) > 1 {
			inner = sets
		}
		return nil, inner
	case *ir.SliceRef:
		c.rootLoans(ls, r.Place, nb)
		return nil, nil
	case *ir.FnBorrow:
		c.rootLoans(ls, r.Place, nb)
	case *ir.MakeClosure:
		// Closures inherit the loans of any variable they borrow.
		for _, p := range r.Places {
			c.rootLoans(ls, p, nb)
		}
		for _, o := range r.Ops {
			c.operandLoans(ls, o, nb)
		}
	case *ir.MapRef:
		c.rootLoans(ls, r.Map, nb)
	case *ir.MapEntry:
		// an entry of the map the loop's reference designates: it holds
		// that reference's loans
		c.rootLoans(ls, r.Map, nb)
	case *ir.Use:
		c.operandLoans(ls, r.Op, nb)
		c.operandInner(ls, r.Op, ni)
		if sets := c.operandSets(ls, r.Op); len(sets) > 1 {
			outer = sets
		}
		if sets := c.operandInnerSets(ls, r.Op); len(sets) > 1 {
			inner = sets
		}
		return outer, inner
	case *ir.Call:
		outer = c.callResult(ls, r, nb)
	case *ir.Aggregate:
		outer = c.aggregateSets(ls, r)
		for _, o := range r.Ops {
			c.operandLoans(ls, o, nb)
		}
	case *ir.CallValue:
		c.rootLoans(ls, r.Callee, nb)
		for _, a := range r.Args {
			c.operandLoans(ls, a, nb)
		}
	case *ir.CallIface:
		c.rootLoans(ls, r.Recv, nb)
		for _, a := range r.Args {
			c.operandLoans(ls, a, nb)
		}
	default:
		for _, o := range rvalueOperands(s.Src) {
			c.operandLoans(ls, o, nb)
		}
	}
	ni.union(nb)
	if outer != nil {
		// loans the assignment itself creates go to every position
		for _, b := range outer {
			for _, l := range c.loanAt[s] {
				b.set(l)
			}
		}
	}
	return outer, nil
}

func rvalueOperands(rv ir.Rvalue) []ir.Operand {
	switch r := rv.(type) {
	case *ir.BinOp:
		return []ir.Operand{r.X, r.Y}
	case *ir.UnOp:
		return []ir.Operand{r.X}
	case *ir.Builtin:
		return r.Args
	case *ir.Aggregate:
		return r.Ops
	case *ir.Fmt:
		return r.AllArgs()
	case *ir.TypeTest:
		return []ir.Operand{r.Op}
	}
	return nil
}

// loanTransfer applies one statement to the loan state. Stores behind
// reference parameters are appended to ev when it is non-nil.
func (c *funcChecker) loanTransfer(ls loanState, s ir.Stmt, ev *[]storeEvent) {
	switch s := s.(type) {
	case *ir.Go:
		// a scoped goroutine's loans are held by its WaitGroup until
		// wg.Wait() or the WaitGroup's destruction
		if s.WG >= 0 {
			c.valueLoans(ls, s.Callee.Place, ls[s.WG])
			c.valueLoans(ls, s.Callee.Place, c.inner(ls, s.WG))
		}
	case *ir.WGWait:
		c.setOuter(ls, s.WG)
		c.setInner(ls, s.WG)
	case *ir.DeferPush:
		// the deferred-call list holds the loans of every recorded
		// argument until it is drained at the function's exit
		for _, a := range s.Args {
			c.operandLoans(ls, a, ls[s.List])
			c.operandInner(ls, a, c.inner(ls, s.List))
		}
	case *ir.DeferPop:
		for _, d := range s.Dsts {
			if c.isRef[d] {
				c.setOuter(ls, d, ls[s.List])
				c.setInner(ls, d, c.inner(ls, s.List))
			}
		}
	case *ir.Eval:
		if call, ok := s.Src.(*ir.Call); ok {
			c.callStores(ls, call, s.P, ev)
		}
	case *ir.Assign:
		if call, ok := s.Src.(*ir.Call); ok {
			c.callStores(ls, call, s.P, ev)
		}
		d := s.Dst.Local
		if !c.isRef[d] {
			return
		}
		if !s.Dst.IsLocal() && !types.Borrows(c.fn.PlaceType(s.Dst)) {
			// the stored value cannot hold a borrow (e.g. the string
			// result of calling a borrowing closure)
			return
		}
		nb, ni := newBitset(len(c.loans)), newBitset(len(c.loans))
		outer, inner := c.rvalueLoans(ls, s, nb, ni)
		switch {
		case s.Dst.IsLocal():
			if len(outer) != c.outerN[d] {
				outer = []bitset{nb}
			}
			if len(inner) != c.innerN[d] {
				inner = []bitset{ni}
			}
			c.setOuter(ls, d, outer...)
			c.setInner(ls, d, inner...)
			// Overwriting a reference kills the loans taken through it
			// (*d…): *d now denotes different memory, and every holder of
			// such a loan also inherited d's own loans, which keep
			// protecting the original data (NLL's kill rule; enables
			// m = mut(m[i:])).
			if kill := c.derefLoans[d]; kill != nil && !kill.empty() {
				for _, b := range ls {
					if b != nil {
						b.subtract(kill)
					}
				}
			}
		case c.derefAt0(s.Dst):
			// a store through reference d: each position of the stored
			// value goes to the positions of d's pointee it lands in
			_, masks := slotMap(ir.ProjType(c.fn.Locals[d].Type, s.Dst.Proj[0]), s.Dst.Proj[1:], c.innerN[d])
			if len(outer) == len(masks) && len(masks) > 1 {
				for j, m := range masks {
					if !outer[j].empty() {
						c.addThrough(ls, d, outer[j], m, s.P, ev, map[ir.LocalID]uint64{})
					}
				}
			} else if !nb.empty() {
				c.addThrough(ls, d, nb, orMasks(masks), s.P, ev, map[ir.LocalID]uint64{})
			}
		default:
			// a field of a borrowing value: it now also holds nb, in the
			// positions the field has
			_, masks := slotMap(c.fn.Locals[d].Type, s.Dst.Proj, c.outerN[d])
			if len(outer) == len(masks) && len(masks) > 1 {
				for j, m := range masks {
					c.addOuter(ls, d, m, outer[j])
				}
			} else {
				c.addOuter(ls, d, orMasks(masks), nb)
			}
			c.addInner(ls, d, posAll, ni)
		}
	case *ir.StorageDead:
		if c.isRef[s.Local] {
			c.setOuter(ls, s.Local)
			c.setInner(ls, s.Local)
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
	in[0] = c.entry.copy()
	// buffers are reused across iterations (the states are large: one
	// loan set per reference local)
	st := c.newLoanState()
	changed := true
	for changed {
		changed = false
		for _, b := range c.rpo {
			if b != 0 {
				in[b].clear()
				for _, p := range c.preds[b] {
					in[b].union(out[p])
				}
			}
			st.copyFrom(in[b])
			for _, s := range c.fn.Blocks[b].Stmts {
				c.loanTransfer(st, s, nil)
			}
			if !st.equal(out[b]) {
				out[b].copyFrom(st)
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
	c.liveBlock(b, liveOutB.copy(), outs)
	for j, s := range blk.Stmts {
		acc := c.accesses(s)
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
		c.checkStatic(ls, s)
		var ev []storeEvent
		c.loanTransfer(ls, s, &ev)
		c.checkStores(ev)
	}
	if blk.Term != nil {
		for _, a := range termAccesses(blk.Term) {
			holders := outs[len(blk.Stmts)].copy()
			usedLocals(a, func(l ir.LocalID) { holders.set(int(l)) })
			c.checkAccess(a, ls, holders)
		}
		if _, ok := blk.Term.(*ir.Return); ok && c.fn.Ret >= 0 && c.isRef[c.fn.Ret] {
			c.checkReturn(ls, blk.Term.(*ir.Return))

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
	switch {
	case a.selfCall != "" && a.kind == accBorrowMut:
		d = c.errorf(a.pos, cat, "cannot call %s while %s is borrowed (%s captures it mutably)", a.selfCall, name, a.selfCall)
	case a.selfCall != "":
		d = c.errorf(a.pos, cat, "cannot call %s while %s is mutably borrowed (%s reads it)", a.selfCall, name, a.selfCall)
	}
	ak := a.kind
	if d != nil {
		ak = -1 // reported above
	}
	switch ak {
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
		if wg := c.fn.Locals[holder]; wg.Type.Kind == types.WaitGroup {
			c.note(d, l.pos, "borrowed by a goroutine started with %s.Go, which may run until %s is destroyed", wg.Name, wg.Name)
		} else if c.fn.Locals[holder].Kind == ir.LocalDefer {
			c.note(d, l.pos, "borrowed by a deferred call, which keeps the borrow until it runs at function exit")
		} else if use := c.laterUse(holder, a.pos); use.IsValid() {
			c.note(d, use, "borrow later used here")
		}
		return
	}
	kind := "borrowed"
	if l.mut {
		kind = "mutably borrowed"
	}
	if wg := c.fn.Locals[holder]; wg.Type.Kind == types.WaitGroup {
		c.note(d, l.pos, "%s is %s here by a goroutine started with %s.Go, which may run until %s.Wait() or the end of %s's scope", lname, kind, wg.Name, wg.Name, wg.Name)
		return
	}
	if c.fn.Locals[holder].Kind == ir.LocalDefer {
		c.note(d, l.pos, "%s is %s here by a deferred call, which keeps the borrow until it runs at function exit", lname, kind)
		return
	}
	c.note(d, l.pos, "%s is %s here", lname, kind)
	if use := c.laterUse(holder, a.pos); use > a.pos || use.IsValid() && !c.dropUse[holder] {
		c.note(d, use, "borrow later used here")
	} else if drop := c.dropAfter(holder, a.pos); drop.IsValid() {
		c.note(d, drop, "borrow later used when %s is destroyed here (its destruction may use what it borrows)", c.fn.Locals[holder].Name)
	} else if use.IsValid() {
		c.note(d, use, "borrow later used here")
	}
}

// dropAfter is the position of the first destruction of local l after
// pos, if any (a value whose destruction uses its loans, dropUse).
func (c *funcChecker) dropAfter(l ir.LocalID, pos token.Pos) token.Pos {
	best := token.NoPos
	for _, b := range c.fn.Blocks {
		for _, s := range b.Stmts {
			if d, ok := s.(*ir.Drop); ok && d.Place.IsLocal() && d.Place.Local == l && d.P > pos && (!best.IsValid() || d.P < best) {
				best = d.P
			}
		}
	}
	return best
}

// checkReturn verifies that a returned value only borrows data behind
// reference parameters, and only through the lifetimes its type names.
func (c *funcChecker) checkReturn(ls loanState, ret *ir.Return) {
	held := ls[c.fn.Ret]
	if c.retPos != nil {
		// per position (0049): each position may only hold its own
		// lifetime's origins
		reported := false
		for j, b := range c.outerSets(ls, c.fn.Ret) {
			b.each(func(li int) {
				l := c.loans[li]
				if reported || l.origin < 0 || c.retPos[j].has(li) || c.retAllowed != nil && !c.retAllowed.has(li) {
					return
				}
				reported = true
				c.errorf(ret.P, diag.Lifetime, "cannot return a value borrowing from %s where the result type %s has lifetime %s", c.origins[l.origin].desc, c.fn.RetType, c.retPosLifes[j])
			})
		}
	}
	held.each(func(li int) {
		l := c.loans[li]
		if l.origin >= 0 {
			if c.retAllowed != nil && !c.retAllowed.has(li) {
				c.errorf(ret.P, diag.Lifetime, "cannot return a value borrowing from %s: the result type only allows lifetime %s", c.origins[l.origin].desc, c.retLifes)
			}
			return
		}

		if c.throughRef(l.place) {
			// data behind a reference: its referent outlives the call
			// (the reference's own origins were inherited and are checked)
			return
		}
		loc := c.fn.Locals[l.place.Local]
		if l.callee && loc.Kind == ir.LocalParam && l.place.IsLocal() && types.Under(loc.Type).Kind == types.Fn {
			// calling (or reborrowing) a borrowing closure parameter: the
			// result borrows the closure's captures, which live in the
			// caller (like a reborrow through a mut[T] parameter); the
			// parameter's own origin was inherited and is checked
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

// throughRef reports whether place p designates data behind a reference
// (it dereferences a reference-typed value somewhere along its path).
func (c *funcChecker) throughRef(p ir.Place) bool {
	t := c.fn.Locals[p.Local].Type
	for _, pr := range p.Proj {
		if pr.Kind == ir.ProjDeref && types.IsRef(t) {
			return true
		}
		t = ir.ProjType(t, pr)
	}
	return false
}

// checkStatic checks the arguments of a call to a function that keeps
// one in a package-level variable (types.Func.Static, //gbc:static): the
// argument (for a reference parameter, the value it points to) may hold
// no loan of a local. Data a parameter borrows from the caller (origin
// pseudo-loans) is not known here and is accepted: the callee checks
// such values when it runs (slog.SetDefault panics on a borrowing
// logger), so this check only reports what is certain.
func (c *funcChecker) checkStatic(ls loanState, s ir.Stmt) {
	var call *ir.Call
	var pos token.Pos
	switch s := s.(type) {
	case *ir.Eval:
		call, _ = s.Src.(*ir.Call)
		pos = s.P
	case *ir.Assign:
		call, _ = s.Src.(*ir.Call)
		pos = s.P
	}
	if call == nil || call.Func == nil || len(call.Func.Static) == 0 {
		return
	}
	f := call.Func
	for i, p := range f.Params {
		why, ok := f.Static[p.Name]
		if !ok || i >= len(call.Args) {
			continue
		}
		held := newBitset(len(c.loans))
		if types.IsRef(p.Type) {
			c.operandInner(ls, call.Args[i], held)
		} else {
			c.operandLoans(ls, call.Args[i], held)
		}
		reported := false
		held.each(func(li int) {
			l := c.loans[li]
			if reported || l.origin >= 0 || l.place.Local < 0 {
				return
			}
			reported = true
			name := f.Name
			if f.Pkg != nil {
				name = f.Pkg.Name + "." + name
			}
			d := c.errorf(pos, diag.Lifetime, "cannot pass a value that borrows %s to %s: %s", c.placeName(l.place), name, why)
			c.note(d, l.pos, "%s is borrowed here", c.placeName(l.place))
		})
	}
}
