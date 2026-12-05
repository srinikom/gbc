package borrow

import (
	"go/token"
	"sort"
	"strings"

	"gbc/internal/diag"
	"gbc/internal/ir"
	"gbc/internal/types"
)

// Lifetime checking (docs/design/0008-lifetimes.md).
//
// Callee side: every parameter starts with origin pseudo-loans, one per
// named lifetime and one per elided position of its type. They flow like
// loans; a returned value may only hold the origins of the lifetimes its
// type names, and a value stored behind a reference parameter only the
// origins of the lifetimes of that position.
//
// Caller side: a call's result holds the loans of the arguments whose
// parameter types share a lifetime with the result (all borrowing
// arguments when the result elides a lifetime); a call storing through a
// mut parameter adds the loans of the arguments sharing that position's
// lifetimes to the place the argument points to.
//
// A borrowing struct with several lifetimes is tracked per position
// (0049, slots.go): its results, stores and flows are computed per
// lifetime parameter.

type origin struct {
	desc string // "lifetime a", "parameter y", "data behind parameter it"
}

type ptsTarget struct {
	local   ir.LocalID
	through bool   // the reference points into what local (a reference) points to
	smap    ptsMap // positions of the target the pointee's positions designate
}

type storeEvent struct {
	param ir.LocalID
	loans bitset
	mask  uint64 // positions of the parameter's pointee stored into
	pos   token.Pos
}

func sortedLifes(set map[*types.Lifetime]bool) []*types.Lifetime {
	var out []*types.Lifetime
	for l := range set {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (c *funcChecker) newOrigin(desc string) int {
	c.origins = append(c.origins, origin{desc: desc})
	c.loans = append(c.loans, loan{place: ir.Place{Local: -1}, origin: len(c.origins) - 1})
	return len(c.loans) - 1
}

// collectOrigins creates the parameters' origin pseudo-loans; it runs
// before any loan state is allocated.
func (c *funcChecker) collectOrigins() {
	closure := c.fn.Src != nil && c.fn.Src.Lit != nil
	byLife := map[*types.Lifetime]int{}
	type paramOrigins struct {
		p     ir.LocalID
		full  []int
		outer [][]int // per position, when the value has several
		inner [][]int // per position of the pointee (one entry: all)
	}
	var ps []paramOrigins
	for _, p := range c.fn.Params {
		loc := c.fn.Locals[p]
		t := loc.Type
		if !types.Borrows(t) {
			continue
		}
		name := loc.Name
		if loc.Capture {
			name = "captured variable " + name
		} else {
			name = "parameter " + name
		}
		lifeOrigin := func(l *types.Lifetime) int {
			if closure {
				// lifetimes of a closure's parameters are never related
				return c.newOrigin(name)
			}
			if li, ok := byLife[l]; ok {
				return li
			}
			byLife[l] = c.newOrigin("lifetime " + l.Name)
			return byLife[l]
		}
		// positions of a borrowing struct with several lifetimes: one
		// origin per lifetime, a distinct one per elided position
		positions := func(t *types.Type, elided string) [][]int {
			out := make([][]int, typeSlots(t))
			for i := range out {
				if t.LifeArgs != nil {
					out[i] = []int{lifeOrigin(t.LifeArgs[i])}
				} else {
					out[i] = []int{c.newOrigin(elided)}
				}
			}
			return out
		}
		po := paramOrigins{p: p}
		switch t.Kind {
		case types.Ref, types.MutRef, types.View, types.MutView:
			if t.Life != nil {
				po.full = append(po.full, lifeOrigin(t.Life))
			} else {
				po.full = append(po.full, c.newOrigin(name))
			}
			if pt := pointee(t); typeSlots(pt) > 1 {
				po.inner = positions(pt, "the data behind "+name)
			} else {
				var in []int
				set := map[*types.Lifetime]bool{}
				elided := types.Lifetimes(t.Elem, set)
				for _, l := range sortedLifes(set) {
					in = append(in, lifeOrigin(l))
				}
				if elided {
					in = append(in, c.newOrigin("the data behind "+name))
				}
				po.inner = [][]int{in}
			}
			for _, in := range po.inner {
				po.full = append(po.full, in...)
			}
		case types.Fn:
			po.full = append(po.full, c.newOrigin(name))
		default:
			if typeSlots(t) > 1 {
				po.outer = positions(t, name)
				for _, o := range po.outer {
					po.full = append(po.full, o...)
				}
				break
			}
			set := map[*types.Lifetime]bool{}
			elided := types.Lifetimes(t, set)
			for _, l := range sortedLifes(set) {
				po.full = append(po.full, lifeOrigin(l))
			}
			if elided {
				po.full = append(po.full, c.newOrigin(name))
			}
		}
		ps = append(ps, po)
	}
	if c.fn.Ret >= 0 && !closure {
		set := map[*types.Lifetime]bool{}
		if !types.Lifetimes(c.fn.RetType, set) && len(set) > 0 {
			c.retAllowed = newBitset(len(c.loans))
			var names []string
			for _, l := range sortedLifes(set) {
				names = append(names, l.Name)
				if li, ok := byLife[l]; ok {
					c.retAllowed.set(li)
				}
			}
			c.retLifes = strings.Join(names, ", ")
			if rt := c.fn.RetType; typeSlots(rt) > 1 && rt.LifeArgs != nil {
				for _, l := range rt.LifeArgs {
					b := newBitset(len(c.loans))
					if li, ok := byLife[l]; ok {
						b.set(li)
					}
					c.retPos = append(c.retPos, b)
					c.retPosLifes = append(c.retPosLifes, l.Name)
				}
			}
		}
	}
	// All loans exist now: build the entry state.
	c.entry = c.newLoanState()
	c.storeAllowed = map[ir.LocalID][]bitset{}
	sets := func(lists [][]int) []bitset {
		var out []bitset
		for _, l := range lists {
			b := newBitset(len(c.loans))
			for _, li := range l {
				b.set(li)
			}
			out = append(out, b)
		}
		return out
	}
	for _, po := range ps {
		full := newBitset(len(c.loans))
		for _, li := range po.full {
			full.set(li)
		}
		if po.outer != nil {
			c.setOuter(c.entry, po.p, sets(po.outer)...)
		} else {
			c.setOuter(c.entry, po.p, full)
		}
		if po.inner != nil {
			in := sets(po.inner)
			c.setInner(c.entry, po.p, in...)
			if t := c.fn.Locals[po.p].Type; t.Kind == types.MutRef {
				c.storeAllowed[po.p] = in
			}
		}
	}
}

// ---- call signatures ----

const (
	flowNone = iota
	flowFull
	flowInner
)

type flow struct {
	from int // argument index
	mode int
	// mask: positions of the argument's value (flowFull) or of its
	// pointee (flowInner) that flow; posAll: the whole value
	mask uint64
}

// storeFlow is a flow into the pointee of a mut argument, at positions
// dst of the pointee.
type storeFlow struct {
	flow
	dst uint64
}

type sigEff struct {
	result [][]flow      // per position of the result: flows into it
	stores [][]storeFlow // per argument: flows into the value it points to
	merges [][]uint64    // per argument: groups of pointee positions sharing a lifetime
}

// flowFor tells what of an argument of type t flows into a position with
// lifetimes set (all of it when elided).
func flowFor(t *types.Type, set map[*types.Lifetime]bool, elided bool) (int, uint64) {
	if !types.Borrows(t) {
		return flowNone, 0
	}
	if elided {
		return flowFull, posAll
	}
	positions := func(t *types.Type) uint64 {
		var m uint64
		for i, l := range t.LifeArgs {
			if set[l] {
				m |= 1 << i
			}
		}
		return m
	}
	switch t.Kind {
	case types.Ref, types.MutRef, types.View, types.MutView:
		if t.Life != nil && set[t.Life] {
			return flowFull, posAll
		}
		if pt := pointee(t); typeSlots(pt) > 1 {
			if m := positions(pt); m != 0 {
				return flowInner, m
			}
			return flowNone, 0
		}
		in := map[*types.Lifetime]bool{}
		types.Lifetimes(t.Elem, in)
		for l := range in {
			if set[l] {
				return flowInner, posAll
			}
		}
		return flowNone, 0
	case types.Fn:
		return flowNone, 0
	}
	if typeSlots(t) > 1 && t.LifeArgs != nil {
		if m := positions(t); m != 0 {
			return flowFull, m
		}
		return flowNone, 0
	}
	in := map[*types.Lifetime]bool{}
	types.Lifetimes(t, in)
	for l := range in {
		if set[l] {
			return flowFull, posAll
		}
	}
	return flowNone, 0
}

func (c *funcChecker) sig(f *types.Func) *sigEff {
	if e, ok := c.sigs[f]; ok {
		return e
	}
	var params []*types.Type
	if f.Recv != nil {
		params = append(params, f.Recv.Type)
	}
	for _, p := range f.Params {
		params = append(params, p.Type)
	}
	e := &sigEff{stores: make([][]storeFlow, len(params)), merges: make([][]uint64, len(params))}
	if res := f.Result(); types.Borrows(res) {
		// one set of lifetimes per position of the result
		var sets []map[*types.Lifetime]bool
		var elided bool
		if typeSlots(res) > 1 && res.LifeArgs != nil {
			for _, l := range res.LifeArgs {
				sets = append(sets, map[*types.Lifetime]bool{l: true})
			}
		} else {
			set := map[*types.Lifetime]bool{}
			elided = types.Lifetimes(res, set)
			sets = append(sets, set)
		}
		for _, set := range sets {
			var fs []flow
			for j, t := range params {
				if m, mask := flowFor(t, set, elided); m != flowNone {
					fs = append(fs, flow{from: j, mode: m, mask: mask})
				}
			}
			e.result = append(e.result, fs)
		}
	}
	for j, t := range params {
		if t.Kind != types.MutRef {
			continue
		}
		// per position of the pointee: the lifetimes stored there
		var sets []map[*types.Lifetime]bool
		var dsts []uint64
		if typeSlots(t.Elem) > 1 {
			if t.Elem.LifeArgs == nil {
				continue // elided positions allow no stores
			}
			groups := map[*types.Lifetime]uint64{}
			for i, l := range t.Elem.LifeArgs {
				sets = append(sets, map[*types.Lifetime]bool{l: true})
				dsts = append(dsts, 1<<i)
				groups[l] |= 1 << i
			}
			for _, l := range t.Elem.LifeArgs {
				if g := groups[l]; g&(g-1) != 0 {
					e.merges[j] = append(e.merges[j], g)
					groups[l] = 0
				}
			}
		} else {
			set := map[*types.Lifetime]bool{}
			types.Lifetimes(t.Elem, set)
			if len(set) == 0 {
				continue
			}
			sets = append(sets, set)
			dsts = append(dsts, posAll)
		}
		for i, set := range sets {
			for k, u := range params {
				if k == j {
					continue
				}
				if m, mask := flowFor(u, set, false); m != flowNone {
					e.stores[j] = append(e.stores[j], storeFlow{flow{from: k, mode: m, mask: mask}, dsts[i]})
				}
			}
		}
	}
	c.sigs[f] = e
	return e
}

func (c *funcChecker) flowLoans(ls loanState, op ir.Operand, f flow, into bitset) {
	switch f.mode {
	case flowFull:
		if f.mask == posAll {
			c.operandLoans(ls, op, into)
		} else if sets := c.operandSets(ls, op); sets != nil {
			maskedUnion(sets, f.mask, into)
		}
	case flowInner:
		if f.mask == posAll {
			c.operandInner(ls, op, into)
		} else if sets := c.operandInnerSets(ls, op); sets != nil {
			maskedUnion(sets, f.mask, into)
		}
	}
}

// callResult adds the loans the result of call holds to into, and
// returns them per position when the result has several (nil
// otherwise).
func (c *funcChecker) callResult(ls loanState, call *ir.Call, into bitset) []bitset {
	e := c.sig(call.Func)
	var out []bitset
	for _, fs := range e.result {
		b := newBitset(len(c.loans))
		for _, f := range fs {
			if f.from < len(call.Args) {
				c.flowLoans(ls, call.Args[f.from], f, b)
			}
		}
		into.union(b)
		out = append(out, b)
	}
	if len(out) > 1 {
		return out
	}
	return nil
}

// callStores applies the stores a call performs through its mut
// arguments.
func (c *funcChecker) callStores(ls loanState, call *ir.Call, pos token.Pos, ev *[]storeEvent) {
	e := c.sig(call.Func)
	type pending struct {
		dst   ir.LocalID
		mask  uint64
		loans bitset
	}
	var todo []pending
	for j := range e.stores {
		if len(e.stores[j]) == 0 && len(e.merges[j]) == 0 || j >= len(call.Args) {
			continue
		}
		a := call.Args[j]
		if a.Kind != ir.OpCopy && a.Kind != ir.OpMove || !c.isRef[a.Place.Local] {
			continue
		}
		for _, f := range e.stores[j] {
			nb := newBitset(len(c.loans))
			c.flowLoans(ls, call.Args[f.from], f.flow, nb)
			if !nb.empty() {
				todo = append(todo, pending{a.Place.Local, f.dst, nb})
			}
		}
		// positions sharing a lifetime may exchange their data (0049)
		for _, g := range e.merges[j] {
			nb := newBitset(len(c.loans))
			if sets := c.operandInnerSets(ls, a); sets != nil {
				maskedUnion(sets, g, nb)
			}
			if !nb.empty() {
				todo = append(todo, pending{a.Place.Local, g, nb})
			}
		}
	}
	for _, t := range todo {
		c.addThrough(ls, t.dst, t.loans, t.mask, pos, ev, map[ir.LocalID]uint64{})
	}
}

// ---- stores through references ----

// computePts records, flow-insensitively, which locals each reference
// local may point into, so that a store through it reaches the owner.
func (c *funcChecker) computePts() {
	c.pts = make([][]ptsTarget, len(c.fn.Locals))
	add := func(d ir.LocalID, t ptsTarget) {
		for _, x := range c.pts[d] {
			if x.local == t.local && x.through == t.through && sameMap(x.smap, t.smap) {
				return
			}
		}
		c.pts[d] = append(c.pts[d], t)
	}
	viaOps := func(d ir.LocalID, ops []ir.Operand, copies bool) {
		for _, o := range ops {
			if (o.Kind == ir.OpCopy || o.Kind == ir.OpMove) && c.isRef[o.Place.Local] {
				var m ptsMap
				if copies && o.Place.IsLocal() && c.innerN[o.Place.Local] == c.innerN[d] && c.innerN[d] > 1 {
					// a copy of the reference: the same positions
					for i := 0; i < c.innerN[d]; i++ {
						m = append(m, 1<<i)
					}
				}
				add(d, ptsTarget{local: o.Place.Local, through: true, smap: m})
			}
		}
	}
	for _, b := range c.fn.Blocks {
		for _, s := range b.Stmts {
			switch s := s.(type) {
			case *ir.DeferPush:
				viaOps(s.List, s.Args, false)
			case *ir.DeferPop:
				for _, d := range s.Dsts {
					if c.isRef[d] {
						add(d, ptsTarget{local: s.List, through: true})
					}
				}
			}
			as, ok := s.(*ir.Assign)
			if !ok || !as.Dst.IsLocal() || !c.isRef[as.Dst.Local] {
				continue
			}
			d := as.Dst.Local
			switch r := as.Src.(type) {
			case *ir.Ref:
				if c.isRef[r.Place.Local] && types.Borrows(c.fn.PlaceType(r.Place)) {
					through := c.derefAt0(r.Place)
					var m ptsMap
					var base *types.Type
					var path []ir.Proj
					k := 0
					if through {
						base, path, k = ir.ProjType(c.fn.Locals[r.Place.Local].Type, r.Place.Proj[0]), r.Place.Proj[1:], c.innerN[r.Place.Local]
					} else {
						base, path, k = c.fn.Locals[r.Place.Local].Type, r.Place.Proj, c.outerN[r.Place.Local]
					}
					if _, masks := slotMap(base, path, k); len(masks) == c.innerN[d] && (k > 1 || len(masks) > 1) {
						m = masks
					}
					add(d, ptsTarget{local: r.Place.Local, through: through, smap: m})
				}
			case *ir.Use:
				viaOps(d, []ir.Operand{r.Op}, true)
			case *ir.Call:
				viaOps(d, r.Args, false)
			case *ir.CallValue:
				viaOps(d, r.Args, false)
			case *ir.CallIface:
				viaOps(d, r.Args, false)
			case *ir.Builtin:
				viaOps(d, r.Args, false)
			case *ir.Aggregate:
				viaOps(d, r.Ops, false)
			}
		}
	}
}

// addThrough adds loans to the value reference local r points to, at the
// positions of its pointee in mask, and to every local that value may
// live in. seen records the positions already handled per local.
func (c *funcChecker) addThrough(ls loanState, r ir.LocalID, loans bitset, mask uint64, pos token.Pos, ev *[]storeEvent, seen map[ir.LocalID]uint64) {
	if c.innerN[r] <= 1 {
		mask = 1
	} else {
		mask &= maskOf(c.innerN[r])
	}
	mask &^= seen[r]
	if mask == 0 {
		return
	}
	seen[r] |= mask
	c.addOuter(ls, r, posAll, loans) // r is a reference, or (a spurious edge) a value: keep its positions in step
	c.addInner(ls, r, mask, loans)
	if ev != nil && c.fn.Locals[r].Kind == ir.LocalParam {
		if _, ok := c.storeAllowed[r]; ok {
			*ev = append(*ev, storeEvent{param: r, loans: loans.copy(), mask: mask, pos: pos})
		}
	}
	for _, t := range c.pts[r] {
		m := t.smap.apply(mask)
		if t.through {
			c.addThrough(ls, t.local, loans, m, pos, ev, seen)
		} else {
			c.addOuter(ls, t.local, m, loans)
		}
	}
}

// checkStores reports values stored behind reference parameters that
// borrow data not allowed by the parameter's type.
func (c *funcChecker) checkStores(ev []storeEvent) {
	for _, e := range ev {
		// a store that may reach several positions must be allowed in
		// each of them
		var allowed bitset
		for i, b := range c.storeAllowed[e.param] {
			if len(c.storeAllowed[e.param]) > 1 && e.mask&(1<<i) == 0 {
				continue
			}
			if allowed == nil {
				allowed = b.copy()
			} else {
				for w := range allowed {
					allowed[w] &= b[w]
				}
			}
		}
		if allowed == nil {
			allowed = newBitset(len(c.loans))
		}
		pname := c.fn.Locals[e.param].Name
		if c.fn.Locals[e.param].Capture {
			pname = "captured variable " + pname
		} else {
			pname = "parameter " + pname
		}
		reported := false
		e.loans.each(func(li int) {
			if reported {
				return
			}
			l := c.loans[li]
			if l.origin >= 0 {
				if !allowed.has(li) {
					c.errorf(e.pos, diag.Lifetime, "cannot store a value borrowing from %s behind %s: its type does not allow that lifetime", c.origins[l.origin].desc, pname)
					reported = true
				}
				return
			}
			if c.throughRef(l.place) {
				return
			}
			loc := c.fn.Locals[l.place.Local]
			what := "local variable " + loc.Name
			if loc.Kind == ir.LocalTemp {
				what = "a temporary value"
			} else if loc.Kind == ir.LocalParam {
				what = "parameter " + loc.Name + " (owned by this function)"
			}
			d := c.errorf(e.pos, diag.Lifetime, "cannot store a reference to %s behind %s: it would outlive this function", what, pname)
			c.note(d, l.pos, "borrowed here")
			reported = true
		})
	}
}
