package borrow

import (
	"gbc/internal/ir"
	"gbc/internal/types"
)

// Per-position loan sets (docs/design/0049-per-field-lifetimes.md).
//
// A value of a borrowing struct with k >= 2 lifetime parameters holds k
// loan sets, one per parameter position; a reference to such a struct
// holds its own set and k inner sets. The local's whole set (ls[l], and
// inner(ls, l)) is always the union of its position sets, so every check
// that does not ask for a position reads the whole set as before. Each
// position set over-approximates what the data at that position may
// borrow: a write the checker cannot attribute to a position adds to all
// positions it may reach.

// posAll is the mask of every position.
const posAll = ^uint64(0)

// typeSlots is the number of loan sets a value of type t holds: one per
// lifetime parameter for a borrowing struct with several, else one.
func typeSlots(t *types.Type) int {
	if t != nil && t.Kind == types.Named && t.Name != nil {
		if n := len(t.Name.LifeParams); n >= 2 && n <= 64 {
			return n
		}
	}
	return 1
}

// pointee is the type a reference type designates for per-position
// tracking (views designate slices: one set).
func pointee(t *types.Type) *types.Type {
	if t != nil && (t.Kind == types.Ref || t.Kind == types.MutRef) {
		return t.Elem
	}
	return nil
}

func maskOf(k int) uint64 {
	if k >= 64 {
		return posAll
	}
	return uint64(1)<<k - 1
}

func orMasks(ms []uint64) uint64 {
	var m uint64
	for _, x := range ms {
		m |= x
	}
	return m
}

func broadcast(m uint64, n int) []uint64 {
	out := make([]uint64, n)
	for i := range out {
		out[i] = m
	}
	return out
}

// lifeIndex is the position of lifetime l among tn's parameters, or -1.
func lifeIndex(tn *types.TypeName, l *types.Lifetime) int {
	for i, p := range tn.LifeParams {
		if p == l {
			return i
		}
	}
	for i, p := range tn.LifeParams {
		if p.Name == l.Name {
			return i
		}
	}
	return -1
}

// slotMap follows path from a value of type t whose k sets are the base
// positions, and returns the type reached and, for each of its
// positions, the mask of base positions its data may come from.
func slotMap(t *types.Type, path []ir.Proj, k int) (*types.Type, []uint64) {
	masks := make([]uint64, k)
	for i := range masks {
		masks[i] = 1 << i
	}
	for _, pr := range path {
		nt := ir.ProjType(t, pr)
		if pr.Kind == ir.ProjField && t.Kind == types.Named && t.Name.IsBorrowing() {
			f := types.StructOf(t).Fields[pr.Field].Type
			at := func(l *types.Lifetime) uint64 {
				if len(masks) == 1 {
					return masks[0]
				}
				if i := lifeIndex(t.Name, l); i >= 0 && i < len(masks) {
					return masks[i]
				}
				return orMasks(masks)
			}
			switch {
			case (f.Kind == types.Ref || f.Kind == types.MutRef || f.Kind == types.View || f.Kind == types.MutView || types.IsMaybe(f)) && f.Life != nil:
				masks = []uint64{at(f.Life)}
			case f.Kind == types.Named && f.Name.IsBorrowing() && f.LifeArgs != nil:
				n := typeSlots(f)
				nm := make([]uint64, n)
				if n == 1 {
					for _, l := range f.LifeArgs {
						nm[0] |= at(l)
					}
				} else {
					for j := range nm {
						nm[j] = at(f.LifeArgs[j])
					}
				}
				masks = nm
			default:
				masks = broadcast(orMasks(masks), typeSlots(f))
			}
		} else {
			masks = broadcast(orMasks(masks), typeSlots(nt))
		}
		t = nt
	}
	return t, masks
}

// ---- loan state layout ----

// layoutSlots assigns the extra loan-state entries of locals with
// several positions (after the 2n whole sets).
func (c *funcChecker) layoutSlots() {
	n := len(c.fn.Locals)
	c.outerN = make([]int, n)
	c.outerAt = make([]int, n)
	c.innerN = make([]int, n)
	c.innerAt = make([]int, n)
	next := 2 * n
	for i, l := range c.fn.Locals {
		c.outerN[i], c.innerN[i] = 1, 1
		if !c.isRef[i] {
			continue
		}
		if k := typeSlots(l.Type); k > 1 {
			c.outerN[i], c.outerAt[i] = k, next
			next += k
		}
		if k := typeSlots(pointee(l.Type)); k > 1 {
			c.innerN[i], c.innerAt[i] = k, next
			next += k
		}
	}
	c.stateLen = next
}

// outerSets are local l's position sets (its whole set when it has one).
func (c *funcChecker) outerSets(ls loanState, l ir.LocalID) []bitset {
	if k := c.outerN[l]; k > 1 {
		return ls[c.outerAt[l] : c.outerAt[l]+k]
	}
	return ls[l : l+1]
}

// innerSets are the position sets of what reference l points to.
func (c *funcChecker) innerSets(ls loanState, l ir.LocalID) []bitset {
	n := ir.LocalID(len(c.fn.Locals))
	if k := c.innerN[l]; k > 1 {
		return ls[c.innerAt[l] : c.innerAt[l]+k]
	}
	return ls[n+l : n+l+1]
}

// setSets replaces a whole set and its position sets: vals has one set
// per position, or any other number (then each position gets their
// union).
func (c *funcChecker) setSets(ls loanState, whole int, at, k int, vals []bitset) {
	u := newBitset(len(c.loans))
	for _, v := range vals {
		u.union(v)
	}
	ls[whole] = u
	if k <= 1 {
		return
	}
	for i := 0; i < k; i++ {
		if len(vals) == k {
			ls[at+i] = vals[i].copy()
		} else {
			ls[at+i] = u.copy()
		}
	}
}

func (c *funcChecker) setOuter(ls loanState, l ir.LocalID, vals ...bitset) {
	c.setSets(ls, int(l), c.outerAt[l], c.outerN[l], vals)
}

func (c *funcChecker) setInner(ls loanState, l ir.LocalID, vals ...bitset) {
	c.setSets(ls, len(c.fn.Locals)+int(l), c.innerAt[l], c.innerN[l], vals)
}

// addOuter adds b to the positions of l in mask (and to its whole set).
func (c *funcChecker) addOuter(ls loanState, l ir.LocalID, mask uint64, b bitset) {
	ls[l].union(b)
	if k := c.outerN[l]; k > 1 {
		for i := 0; i < k; i++ {
			if mask&(1<<i) != 0 {
				ls[c.outerAt[l]+i].union(b)
			}
		}
	}
}

func (c *funcChecker) addInner(ls loanState, l ir.LocalID, mask uint64, b bitset) {
	c.inner(ls, l).union(b)
	if k := c.innerN[l]; k > 1 {
		for i := 0; i < k; i++ {
			if mask&(1<<i) != 0 {
				ls[c.innerAt[l]+i].union(b)
			}
		}
	}
}

// placeBase returns the sets a place's value is read from, the type they
// describe and the path from there: the pointee's inner sets when p
// dereferences its base reference first, else the local's own sets.
func (c *funcChecker) placeBase(ls loanState, p ir.Place) ([]bitset, *types.Type, []ir.Proj) {
	t := c.fn.Locals[p.Local].Type
	if c.derefAt0(p) {
		return c.innerSets(ls, p.Local), ir.ProjType(t, p.Proj[0]), p.Proj[1:]
	}
	return c.outerSets(ls, p.Local), t, p.Proj
}

// valueSets are the loans held by the value stored at p, per position
// of its type (nil when it holds none).
func (c *funcChecker) valueSets(ls loanState, p ir.Place) []bitset {
	if !c.isRef[p.Local] || (len(p.Proj) > 0 && !types.Borrows(c.fn.PlaceType(p))) {
		return nil
	}
	base, t, path := c.placeBase(ls, p)
	_, masks := slotMap(t, path, len(base))
	out := make([]bitset, len(masks))
	for j, m := range masks {
		out[j] = newBitset(len(c.loans))
		for i, b := range base {
			if m&(1<<i) != 0 {
				out[j].union(b)
			}
		}
	}
	return out
}

// operandSets: valueSets of an operand's place.
func (c *funcChecker) operandSets(ls loanState, op ir.Operand) []bitset {
	if op.Kind == ir.OpCopy || op.Kind == ir.OpMove || op.Kind == ir.OpRead {
		return c.valueSets(ls, op.Place)
	}
	return nil
}

// operandInnerSets: the inner sets of a reference operand, per position
// of its pointee when the operand is a whole local.
func (c *funcChecker) operandInnerSets(ls loanState, op ir.Operand) []bitset {
	if op.Kind != ir.OpCopy && op.Kind != ir.OpMove && op.Kind != ir.OpRead {
		return nil
	}
	p := op.Place
	if !c.isRef[p.Local] || c.derefAt0(p) {
		return nil
	}
	if p.IsLocal() {
		var out []bitset
		for _, b := range c.innerSets(ls, p.Local) {
			out = append(out, b.copy())
		}
		return out
	}
	return []bitset{c.inner(ls, p.Local).copy()}
}

// maskedUnion adds the sets of positions in mask (every set when there
// is only one) to into.
func maskedUnion(sets []bitset, mask uint64, into bitset) {
	for i, b := range sets {
		if len(sets) == 1 || mask&(1<<i) != 0 {
			into.union(b)
		}
	}
}

// aggregateSets computes the position sets of a struct literal of a
// borrowing struct with several lifetimes (nil otherwise).
func (c *funcChecker) aggregateSets(ls loanState, r *ir.Aggregate) []bitset {
	t := r.Type
	k := typeSlots(t)
	if k <= 1 {
		return nil
	}
	st := types.StructOf(t)
	if st == nil || len(st.Fields) != len(r.Ops) {
		return nil
	}
	out := make([]bitset, k)
	for i := range out {
		out[i] = newBitset(len(c.loans))
	}
	for fi, op := range r.Ops {
		if !types.Borrows(st.Fields[fi].Type) {
			continue
		}
		_, masks := slotMap(t, []ir.Proj{{Kind: ir.ProjField, Field: fi}}, k)
		vals := c.operandSets(ls, op)
		if len(vals) != len(masks) {
			u := newBitset(len(c.loans))
			c.operandLoans(ls, op, u)
			vals = broadcastSets(u, len(masks))
		}
		for j, m := range masks {
			for i := 0; i < k; i++ {
				if m&(1<<i) != 0 {
					out[i].union(vals[j])
				}
			}
		}
	}
	return out
}

func broadcastSets(b bitset, n int) []bitset {
	out := make([]bitset, n)
	for i := range out {
		out[i] = b
	}
	return out
}

// ptsMap is the map of a points-to edge: for each position of the
// reference's pointee, the target's positions it designates (nil: all).
type ptsMap []uint64

func (m ptsMap) apply(mask uint64) uint64 {
	if m == nil {
		return posAll
	}
	var out uint64
	for j, t := range m {
		if mask&(1<<j) != 0 {
			out |= t
		}
	}
	if len(m) == 1 && mask != 0 {
		out = m[0]
	}
	return out
}

func sameMap(a, b ptsMap) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
