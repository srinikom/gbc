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

type origin struct {
	desc string // "lifetime a", "parameter y", "data behind parameter it"
}

type ptsTarget struct {
	local   ir.LocalID
	through bool // the reference points into what local (a reference) points to
}

type storeEvent struct {
	param ir.LocalID
	loans bitset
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
		p           ir.LocalID
		full, inner []int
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
		po := paramOrigins{p: p}
		switch t.Kind {
		case types.Ref, types.MutRef, types.View, types.MutView:
			if t.Life != nil {
				po.full = append(po.full, lifeOrigin(t.Life))
			} else {
				po.full = append(po.full, c.newOrigin(name))
			}
			set := map[*types.Lifetime]bool{}
			elided := types.Lifetimes(t.Elem, set)
			for _, l := range sortedLifes(set) {
				po.inner = append(po.inner, lifeOrigin(l))
			}
			if elided {
				po.inner = append(po.inner, c.newOrigin("the data behind "+name))
			}
			po.full = append(po.full, po.inner...)
		case types.Fn:
			po.full = append(po.full, c.newOrigin(name))
		default:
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
		}
	}
	// All loans exist now: build the entry state.
	c.entry = c.newLoanState()
	c.storeAllowed = map[ir.LocalID]bitset{}
	for _, po := range ps {
		for _, li := range po.full {
			c.entry[po.p].set(li)
		}
		in := c.inner(c.entry, po.p)
		for _, li := range po.inner {
			in.set(li)
		}
		if t := c.fn.Locals[po.p].Type; t.Kind == types.MutRef {
			c.storeAllowed[po.p] = in.copy()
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
}

type sigEff struct {
	result []int    // per argument: flowNone/flowFull/flowInner into the result
	stores [][]flow // per argument: flows into the value it points to
}

// flowMode tells what of an argument of type t flows into a position with
// lifetimes set (all of it when elided).
func flowMode(t *types.Type, set map[*types.Lifetime]bool, elided bool) int {
	if !types.Borrows(t) {
		return flowNone
	}
	if elided {
		return flowFull
	}
	switch t.Kind {
	case types.Ref, types.MutRef, types.View, types.MutView:
		if t.Life != nil && set[t.Life] {
			return flowFull
		}
		in := map[*types.Lifetime]bool{}
		types.Lifetimes(t.Elem, in)
		for l := range in {
			if set[l] {
				return flowInner
			}
		}
		return flowNone
	case types.Fn:
		return flowNone
	}
	in := map[*types.Lifetime]bool{}
	types.Lifetimes(t, in)
	for l := range in {
		if set[l] {
			return flowFull
		}
	}
	return flowNone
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
	e := &sigEff{result: make([]int, len(params)), stores: make([][]flow, len(params))}
	if res := f.Result(); types.Borrows(res) {
		set := map[*types.Lifetime]bool{}
		elided := types.Lifetimes(res, set)
		for j, t := range params {
			e.result[j] = flowMode(t, set, elided)
		}
	}
	for j, t := range params {
		if t.Kind != types.MutRef {
			continue
		}
		set := map[*types.Lifetime]bool{}
		types.Lifetimes(t.Elem, set)
		if len(set) == 0 {
			continue
		}
		for k, u := range params {
			if k == j {
				continue
			}
			if m := flowMode(u, set, false); m != flowNone {
				e.stores[j] = append(e.stores[j], flow{from: k, mode: m})
			}
		}
	}
	c.sigs[f] = e
	return e
}

func (c *funcChecker) flowLoans(ls loanState, op ir.Operand, mode int, into bitset) {
	switch mode {
	case flowFull:
		c.operandLoans(ls, op, into)
	case flowInner:
		c.operandInner(ls, op, into)
	}
}

// callResult adds the loans the result of call holds.
func (c *funcChecker) callResult(ls loanState, call *ir.Call, into bitset) {
	e := c.sig(call.Func)
	for j, a := range call.Args {
		if j < len(e.result) {
			c.flowLoans(ls, a, e.result[j], into)
		}
	}
}

// callStores applies the stores a call performs through its mut
// arguments.
func (c *funcChecker) callStores(ls loanState, call *ir.Call, pos token.Pos, ev *[]storeEvent) {
	e := c.sig(call.Func)
	type pending struct {
		dst   ir.LocalID
		loans bitset
	}
	var todo []pending
	for j, fs := range e.stores {
		if len(fs) == 0 || j >= len(call.Args) {
			continue
		}
		a := call.Args[j]
		if a.Kind != ir.OpCopy && a.Kind != ir.OpMove || !c.isRef[a.Place.Local] {
			continue
		}
		nb := newBitset(len(c.loans))
		for _, f := range fs {
			c.flowLoans(ls, call.Args[f.from], f.mode, nb)
		}
		if !nb.empty() {
			todo = append(todo, pending{a.Place.Local, nb})
		}
	}
	for _, t := range todo {
		c.addThrough(ls, t.dst, t.loans, pos, ev, map[ir.LocalID]bool{})
	}
}

// ---- stores through references ----

// computePts records, flow-insensitively, which locals each reference
// local may point into, so that a store through it reaches the owner.
func (c *funcChecker) computePts() {
	c.pts = make([][]ptsTarget, len(c.fn.Locals))
	add := func(d ir.LocalID, t ptsTarget) {
		for _, x := range c.pts[d] {
			if x == t {
				return
			}
		}
		c.pts[d] = append(c.pts[d], t)
	}
	viaOps := func(d ir.LocalID, ops []ir.Operand) {
		for _, o := range ops {
			if (o.Kind == ir.OpCopy || o.Kind == ir.OpMove) && c.isRef[o.Place.Local] {
				add(d, ptsTarget{local: o.Place.Local, through: true})
			}
		}
	}
	for _, b := range c.fn.Blocks {
		for _, s := range b.Stmts {
			switch s := s.(type) {
			case *ir.DeferPush:
				viaOps(s.List, s.Args)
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
					add(d, ptsTarget{local: r.Place.Local, through: c.derefAt0(r.Place)})
				}
			case *ir.Use:
				viaOps(d, []ir.Operand{r.Op})
			case *ir.Call:
				viaOps(d, r.Args)
			case *ir.CallValue:
				viaOps(d, r.Args)
			case *ir.CallIface:
				viaOps(d, r.Args)
			case *ir.Builtin:
				viaOps(d, r.Args)
			case *ir.Aggregate:
				viaOps(d, r.Ops)
			}
		}
	}
}

// addThrough adds loans to the value reference local r points to, and to
// every local that value may live in.
func (c *funcChecker) addThrough(ls loanState, r ir.LocalID, loans bitset, pos token.Pos, ev *[]storeEvent, seen map[ir.LocalID]bool) {
	if seen[r] {
		return
	}
	seen[r] = true
	ls[r].union(loans)
	c.inner(ls, r).union(loans)
	if ev != nil && c.fn.Locals[r].Kind == ir.LocalParam {
		if _, ok := c.storeAllowed[r]; ok {
			*ev = append(*ev, storeEvent{param: r, loans: loans.copy(), pos: pos})
		}
	}
	for _, t := range c.pts[r] {
		if t.through {
			c.addThrough(ls, t.local, loans, pos, ev, seen)
		} else {
			ls[t.local].union(loans)
		}
	}
}

// checkStores reports values stored behind reference parameters that
// borrow data not allowed by the parameter's type.
func (c *funcChecker) checkStores(ev []storeEvent) {
	for _, e := range ev {
		allowed := c.storeAllowed[e.param]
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
