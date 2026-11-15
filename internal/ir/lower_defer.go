package ir

import (
	"go/constant"
	"go/token"

	"gbc/internal/types"
)

// Deferred calls that may run more than once per call (a defer in a loop,
// docs/design/0022-defer-loops.md). Such a function records every
// deferred call in one run-time list (a LIFO of tagged records holding
// the function value and arguments); each exit, and each landing while
// unwinding, drains the list: it pops the records one by one and runs the
// matching call. A drain has a branch per defer statement; pruneDrains
// removes the branches of statements whose records cannot be in the list
// there (no path from the push to the drain), so a deferred literal's
// captures are only required where its record may exist.

// drain is one drain loop, recorded for pruneDrains.
type drain struct {
	head  BlockID
	tests map[int]BlockID // tag -> block testing for it
	next  map[int]BlockID // tag -> the test's else target
}

// drainDefers emits a drain loop of the run-time list at the current
// block.
func (b *builder) drainDefers(pos token.Pos, unwinding bool) {
	head, done := b.newBlock(), b.newBlock()
	b.gotoBlock(head)
	b.cur = head
	d := &drain{head: head.ID, tests: map[int]BlockID{}, next: map[int]BlockID{}}
	tag := b.newLocalNoScope("", types.TInt, pos, LocalTemp)
	b.assign(Place{Local: tag}, &DeferTop{List: b.dlist}, true, pos)
	for _, rec := range b.defers {
		then, els := b.newBlock(), b.newBlock()
		c := b.newLocalNoScope("", types.TBool, pos, LocalTemp)
		b.assign(Place{Local: c}, &BinOp{Op: token.EQL,
			X:    Operand{Kind: OpCopy, Place: Place{Local: tag}, Type: types.TInt},
			Y:    constOp(constant.MakeInt64(int64(rec.tag)), types.TInt),
			Type: types.TBool}, true, pos)
		d.tests[rec.tag] = b.cur.ID
		d.next[rec.tag] = els.ID
		b.terminate(&If{Cond: Operand{Kind: OpCopy, Place: Place{Local: c}, Type: types.TBool}, Then: then.ID, Else: els.ID})
		b.cur = then
		b.emit(&DeferPop{List: b.dlist, Dsts: rec.slots(), P: rec.pos})
		b.deferCall(rec, pos, unwinding)
		b.gotoBlock(head)
		b.cur = els
	}
	// tag 0: the list is empty (and freed)
	b.gotoBlock(done)
	b.cur = done
	b.drains = append(b.drains, d)
}

// pruneDrains removes, from every drain loop, the branches of defer
// statements none of whose pushes reaches the drain (following normal
// and unwind edges): their records cannot be in the list there.
func (b *builder) pruneDrains() {
	if len(b.drains) == 0 {
		return
	}
	fn := b.fn
	reach := map[int][]bool{} // tag -> blocks reachable from its pushes
	for _, bl := range fn.Blocks {
		for j, s := range bl.Stmts {
			p, ok := s.(*DeferPush)
			if !ok {
				continue
			}
			seen := reach[p.Tag]
			if seen == nil {
				seen = make([]bool, len(fn.Blocks))
				reach[p.Tag] = seen
			}
			// From the push's own block, its unwind edge counts only if a
			// later statement (or the terminator) may panic: panics before
			// the push happen without the record.
			var work []BlockID
			if bl.Term != nil {
				work = append(work, bl.Term.Succs()...)
			}
			if bl.Unwind >= 0 && b.panicsAfter(bl, j) {
				work = append(work, bl.Unwind)
			}
			for len(work) > 0 {
				x := work[len(work)-1]
				work = work[:len(work)-1]
				if seen[x] {
					continue
				}
				seen[x] = true
				xb := fn.Blocks[x]
				if xb.Unwind >= 0 {
					work = append(work, xb.Unwind)
				}
				if xb.Term != nil {
					work = append(work, xb.Term.Succs()...)
				}
			}
		}
	}
	for _, d := range b.drains {
		for tag, test := range d.tests {
			if seen := reach[tag]; seen != nil && seen[d.head] {
				continue
			}
			fn.Blocks[test].Term = &Goto{Target: d.next[tag]}
		}
	}
}

// panicsAfter reports whether a statement of bl after index j, or its
// terminator, may panic.
func (b *builder) panicsAfter(bl *Block, j int) bool {
	for _, s := range bl.Stmts[j+1:] {
		if MayPanic(b.fn, s) {
			return true
		}
	}
	return bl.Term != nil && TermMayPanic(b.fn, bl.Term)
}
