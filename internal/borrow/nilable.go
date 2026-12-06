package borrow

import (
	"go/token"

	"gbc/internal/diag"
	"gbc/internal/ir"
	"gbc/internal/types"
)

// Nil-able references (docs/design/0058-nilable-receivers.md decision 3).
//
// A nil-able reference (ref[T, nil], mut[T, nil]) lives in a local of
// one function: a receiver, parameter, local or temporary, or, in a
// closure body, behind a capture parameter (*c). checkNilable runs a
// forward must-analysis per function: a tracked reference is "known
// non-nil" where a test of it against nil says so, and at a join only
// when every predecessor knows it. Every dereference through a tracked
// reference and every use of its value other than copying it into
// another nil-able reference, comparing it, passing it for a nil-able
// parameter or capturing it needs the fact; anything that may change the
// reference (an assignment, an exclusive borrow, a move) kills it.
//
// Short circuits (r == nil || r.x, r != nil && r.x) and conditions held
// in boolean temporaries are followed by conditional facts: for a
// boolean local b, the facts known when b is true and when b is false
// (each a superset of the facts known now), merged at joins like the
// facts themselves.
//
// A closure body starts knowing a captured reference non-nil only when
// every creation of the closure captured it by shared borrow or by value
// while it was known non-nil (a shared loan forbids writes to it while
// the closure lives; a copy cannot change). An exclusive capture never
// carries the fact: a call may change it for the next one.

// nilSet is a set of tracked roots (locals) known non-nil.
type nilSet []bool

func (s nilSet) clone() nilSet { return append(nilSet(nil), s...) }

// condFacts are the facts known when a boolean local is true (t) and
// false (f).
type condFacts struct{ t, f nilSet }

// nilState is the analysis state at a program point.
type nilState struct {
	known nilSet
	conds map[ir.LocalID]*condFacts
}

func (s *nilState) clone() *nilState {
	n := &nilState{known: s.known.clone(), conds: map[ir.LocalID]*condFacts{}}
	for b, cf := range s.conds {
		n.conds[b] = &condFacts{t: cf.t.clone(), f: cf.f.clone()}
	}
	return n
}

// gain records that root r is known non-nil.
func (s *nilState) gain(r ir.LocalID) {
	s.known[r] = true
	for _, cf := range s.conds {
		cf.t[r], cf.f[r] = true, true
	}
}

// forget records that root r may be nil (or changed).
func (s *nilState) forget(r ir.LocalID) {
	s.known[r] = false
	for _, cf := range s.conds {
		cf.t[r], cf.f[r] = false, false
	}
}

// assume replaces the facts by k (a superset of the current ones, valid
// on one edge) and widens the conditional facts accordingly.
func (s *nilState) assume(k nilSet) {
	s.known = k.clone()
	for _, cf := range s.conds {
		for i, v := range k {
			if v {
				cf.t[i], cf.f[i] = true, true
			}
		}
	}
}

func allSet(n int) nilSet {
	s := make(nilSet, n)
	for i := range s {
		s[i] = true
	}
	return s
}

type nilChecker struct {
	fn    *ir.Func
	diags *diag.List // nil: compute facts only
	seed  []bool     // per capture index: known non-nil on entry
	// seeds collects, for each closure created here, the facts at its
	// creation (AND over creations), per capture index.
	seeds    map[*ir.Func][]bool
	reported map[token.Pos]bool
}

// checkNilable runs the analysis over prog. Closure entry facts are
// computed first (a greatest fixed point over creation sites), then
// every function is checked once with them.
func checkNilable(prog *ir.Program, diags *diag.List) {
	var fns []*ir.Func
	for _, fn := range prog.Funcs {
		if hasNilable(fn) {
			fns = append(fns, fn)
		}
	}
	if len(fns) == 0 {
		return
	}
	var seeds map[*ir.Func][]bool
	for iter := 0; iter < 50; iter++ {
		next := map[*ir.Func][]bool{}
		for _, fn := range fns {
			s := seeds[fn]
			if seeds == nil {
				s = optimistic(fn)
			}
			(&nilChecker{fn: fn, seed: s, seeds: next}).run()
		}
		if seeds != nil && sameSeeds(seeds, next) {
			break
		}
		seeds = next
	}
	for _, fn := range fns {
		(&nilChecker{fn: fn, diags: diags, seed: seeds[fn], seeds: map[*ir.Func][]bool{}, reported: map[token.Pos]bool{}}).run()
	}
}

// optimistic is the first iteration's seed: every capture known non-nil
// (the fixed point then removes what some creation does not establish).
func optimistic(fn *ir.Func) []bool {
	s := make([]bool, len(fn.Captures))
	for i := range s {
		s[i] = true
	}
	return s
}

func sameSeeds(a, b map[*ir.Func][]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for f, x := range a {
		y, ok := b[f]
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
	}
	return true
}

// hasNilable reports whether fn has a nil-able local or captures one.
func hasNilable(fn *ir.Func) bool {
	for _, l := range fn.Locals {
		if types.IsNilable(l.Type) || l.Capture && l.Type != nil && types.IsNilable(l.Type.Elem) {
			return true
		}
	}
	return false
}

// root reports whether local l holds a tracked reference: a nil-able
// local (deref depth 0) or a capture parameter pointing at one (the
// reference is *l, depth 1).
func (c *nilChecker) root(l ir.LocalID) (depth int, ok bool) {
	loc := c.fn.Locals[l]
	if types.IsNilable(loc.Type) {
		return 0, true
	}
	if loc.Capture && loc.Type != nil && types.IsNilable(loc.Type.Elem) {
		return 1, true
	}
	return 0, false
}

// isRoot reports whether p denotes a tracked reference itself (r, or
// *c for a capture parameter c).
func (c *nilChecker) isRoot(p ir.Place) bool {
	d, ok := c.root(p.Local)
	if !ok || len(p.Proj) != d {
		return false
	}
	for _, pr := range p.Proj {
		if pr.Kind != ir.ProjDeref {
			return false
		}
	}
	return true
}

func (c *nilChecker) entry() *nilState {
	s := &nilState{known: make(nilSet, len(c.fn.Locals)), conds: map[ir.LocalID]*condFacts{}}
	for i, id := range c.fn.Captures {
		if i < len(c.seed) && c.seed[i] {
			if _, ok := c.root(id); ok {
				s.known[id] = true
			}
		}
	}
	return s
}

func (c *nilChecker) run() {
	fn := c.fn
	n := len(fn.Blocks)
	if n == 0 {
		return
	}
	in := make([]*nilState, n)
	in[0] = c.entry()
	// forward must-analysis until stable; an unreached predecessor does
	// not constrain a join (in[b] == nil: not reached yet)
	for changed, iter := true, 0; changed && iter < 200; iter++ {
		changed = false
		for _, b := range fn.Blocks {
			s := in[b.ID]
			if s == nil {
				continue
			}
			outs := c.block(b, s.clone(), false)
			for i, succ := range b.Term.Succs() {
				if mergeInto(&in[succ], outs[i]) {
					changed = true
				}
			}
			if b.Unwind >= 0 {
				// a landing block knows nothing (conservative)
				empty := &nilState{known: make(nilSet, len(fn.Locals)), conds: map[ir.LocalID]*condFacts{}}
				if mergeInto(&in[b.Unwind], empty) {
					changed = true
				}
			}
		}
	}
	for _, b := range fn.Blocks {
		if in[b.ID] != nil {
			c.block(b, in[b.ID].clone(), true)
		}
	}
}

// intersect sets dst &= s and reports a change.
func intersect(dst, s nilSet) bool {
	changed := false
	for i := range dst {
		if dst[i] && !s[i] {
			dst[i] = false
			changed = true
		}
	}
	return changed
}

// mergeInto intersects s into *dst (initializing it) and reports a change.
func mergeInto(dst **nilState, s *nilState) bool {
	if *dst == nil {
		*dst = s.clone()
		return true
	}
	d := *dst
	changed := false
	// a boolean tracked on one side only: the other side knows its plain
	// facts whatever its value
	for b, cf := range d.conds {
		o := s.conds[b]
		ot, of := s.known, s.known
		if o != nil {
			ot, of = o.t, o.f
		}
		if intersect(cf.t, ot) {
			changed = true
		}
		if intersect(cf.f, of) {
			changed = true
		}
	}
	for b, o := range s.conds {
		if d.conds[b] == nil {
			t, f := o.t.clone(), o.f.clone()
			intersect(t, d.known)
			intersect(f, d.known)
			d.conds[b] = &condFacts{t: t, f: f}
			changed = true
		}
	}
	if intersect(d.known, s.known) {
		changed = true
	}
	return changed
}

// block runs the transfer function of b from s; it returns the state on
// each successor edge. With final, it records closure seeds and reports.
func (c *nilChecker) block(b *ir.Block, s *nilState, final bool) []*nilState {
	for _, st := range b.Stmts {
		c.stmt(st, s, final)
	}
	succs := b.Term.Succs()
	outs := make([]*nilState, len(succs))
	for i := range outs {
		outs[i] = s.clone()
	}
	switch t := b.Term.(type) {
	case *ir.If:
		c.operandUse(t.Cond, s, token.NoPos, final)
		if t.Cond.Kind != ir.OpConst && t.Cond.Place.IsLocal() {
			if cf := s.conds[t.Cond.Place.Local]; cf != nil {
				outs[0].assume(cf.t)
				outs[1].assume(cf.f)
			}
		}
	case *ir.Panic:
		c.operandUse(t.Msg, s, t.P, final)
	}
	return outs
}

func (c *nilChecker) report(pos token.Pos, root ir.LocalID, final bool) {
	if !final || c.diags == nil || c.reported[pos] {
		return
	}
	c.reported[pos] = true
	name := c.fn.Locals[root].Display()
	c.diags.Errorf(pos, diag.Borrow, "%s may be nil here: test it first (if %s == nil { return ... })", name, name)
}

// place checks every dereference through a tracked reference in p
// (except a last one that passes nil through, nilOK).
func (c *nilChecker) place(p ir.Place, s *nilState, pos token.Pos, nilOK, final bool) {
	t := c.fn.Locals[p.Local].Type
	for i, pr := range p.Proj {
		if pr.Kind == ir.ProjDeref && types.IsNilable(t) && !(nilOK && i == len(p.Proj)-1) {
			prefix := ir.Place{Local: p.Local, Proj: p.Proj[:i]}
			// a nil-able reference reached another way is never tracked,
			// so never known non-nil
			if !c.isRoot(prefix) || !s.known[p.Local] {
				c.report(pos, p.Local, final)
			}
		}
		t = ir.ProjType(t, pr)
	}
}

// operandUse checks an operand that reads a value: a tracked reference
// read as a value outside the allowed uses needs the fact.
func (c *nilChecker) operandUse(o ir.Operand, s *nilState, pos token.Pos, final bool) {
	if o.Kind == ir.OpConst {
		return
	}
	c.place(o.Place, s, pos, false, final)
	if c.isRoot(o.Place) && !s.known[o.Place.Local] {
		c.report(pos, o.Place.Local, final)
	}
}

// operandPass checks an operand passed on as a nil-able reference
// (copied into one, compared, passed for a nil-able parameter): only
// dereferences in its place need the fact.
func (c *nilChecker) operandPass(o ir.Operand, s *nilState, pos token.Pos, final bool) {
	if o.Kind == ir.OpConst {
		return
	}
	if types.IsNilable(o.Type) {
		c.place(o.Place, s, pos, false, final)
		return
	}
	c.operandUse(o, s, pos, final)
}

// kill forgets what is known about the tracked reference p denotes, if
// any: it is assigned, borrowed exclusively or moved; a boolean local
// written or borrowed exclusively loses its conditional facts.
func (c *nilChecker) kill(p ir.Place, s *nilState) {
	if c.isRoot(p) {
		s.forget(p.Local)
	}
	delete(s.conds, p.Local)
}

// killOperand kills a moved tracked reference.
func (c *nilChecker) killOperand(o ir.Operand, s *nilState) {
	if o.Kind == ir.OpMove {
		c.kill(o.Place, s)
	}
}

func isNilConst(o ir.Operand) bool {
	return o.Kind == ir.OpConst && o.Const == nil && (types.IsNilable(o.Type) || o.Type != nil && o.Type.Kind == types.UntypedNil)
}

func (c *nilChecker) args(ops []ir.Operand, s *nilState, pos token.Pos, final bool) {
	for _, a := range ops {
		c.operandPass(a, s, pos, final)
	}
	for _, a := range ops {
		c.killOperand(a, s)
	}
}

func (c *nilChecker) stmt(st ir.Stmt, s *nilState, final bool) {
	pos := st.Pos()
	switch x := st.(type) {
	case *ir.Assign:
		cond, isCond := c.condOf(x.Src, s)
		known := c.rvalue(x.Src, s, x.P, final)
		c.place(x.Dst, s, x.P, false, final)
		if x.Dst.IsLocal() {
			delete(s.conds, x.Dst.Local)
		}
		if c.isRoot(x.Dst) {
			s.forget(x.Dst.Local)
			if known {
				s.gain(x.Dst.Local)
			}
		} else if x.Dst.IsLocal() && isCond {
			s.conds[x.Dst.Local] = cond
		}
	case *ir.Eval:
		c.rvalue(x.Src, s, x.P, final)
	case *ir.StorageDead:
		delete(s.conds, x.Local)
	case *ir.Drop, *ir.FnRelease, *ir.DeferMark, *ir.WGWait:
	case *ir.AppendInPlace:
		for _, e := range x.Elems {
			c.operandUse(e, s, pos, final)
		}
		c.place(x.Place, s, pos, false, final)
		c.kill(x.Place, s)
	case *ir.Swap:
		c.place(x.A, s, pos, false, final)
		c.place(x.B, s, pos, false, final)
		c.kill(x.A, s)
		c.kill(x.B, s)
	case *ir.MapInsert:
		c.operandUse(x.Key, s, pos, final)
		c.operandUse(x.Val, s, pos, final)
		c.place(x.Map, s, pos, false, final)
	case *ir.MapDelete:
		c.operandUse(x.Key, s, pos, final)
		c.place(x.Map, s, pos, false, final)
	case *ir.Go:
		if x.Func == nil {
			c.operandUse(x.Callee, s, pos, final)
		}
		c.args(x.Args, s, pos, final)
	case *ir.Select:
		for _, cs := range x.Cases {
			c.operandUse(cs.Chan, s, pos, final)
			if cs.Send {
				c.operandUse(cs.Val, s, pos, final)
			}
		}
		for _, cs := range x.Cases {
			if !cs.Send {
				c.kill(ir.Place{Local: cs.Recv}, s)
				delete(s.conds, cs.Recv)
				if cs.OK >= 0 {
					delete(s.conds, cs.OK)
				}
			}
		}
		delete(s.conds, x.Index)
	case *ir.DeferPush:
		c.args(x.Args, s, pos, final)
	case *ir.DeferPop:
		for _, d := range x.Dsts {
			c.kill(ir.Place{Local: d}, s)
			delete(s.conds, d)
		}
	default:
		// an unknown statement: forget everything (conservative)
		for i := range s.known {
			s.forget(ir.LocalID(i))
		}
		s.conds = map[ir.LocalID]*condFacts{}
	}
}

// condOf returns the conditional facts of a boolean rvalue: a test of a
// tracked reference against nil, a negation or copy of a tracked
// boolean, a constant.
func (c *nilChecker) condOf(rv ir.Rvalue, s *nilState) (*condFacts, bool) {
	n := len(s.known)
	test := func(r ir.LocalID, isNil bool) (*condFacts, bool) {
		nn := s.known.clone()
		nn[r] = true
		if isNil {
			return &condFacts{t: s.known.clone(), f: nn}, true
		}
		return &condFacts{t: nn, f: s.known.clone()}, true
	}
	switch r := rv.(type) {
	case *ir.Builtin:
		if r.Name == "isnil" && len(r.Args) == 1 && r.Args[0].Kind != ir.OpConst && c.isRoot(r.Args[0].Place) {
			return test(r.Args[0].Place.Local, true)
		}
	case *ir.BinOp:
		if r.Op != token.EQL && r.Op != token.NEQ {
			return nil, false
		}
		x, y := r.X, r.Y
		if isNilConst(x) {
			x, y = y, x
		}
		if isNilConst(y) && x.Kind != ir.OpConst && c.isRoot(x.Place) {
			return test(x.Place.Local, r.Op == token.EQL)
		}
	case *ir.UnOp:
		if r.Op == token.NOT && r.X.Kind != ir.OpConst && r.X.Place.IsLocal() {
			if cf := s.conds[r.X.Place.Local]; cf != nil {
				return &condFacts{t: cf.f.clone(), f: cf.t.clone()}, true
			}
		}
	case *ir.Use:
		if r.Op.Kind == ir.OpConst {
			if r.Op.Const != nil && r.Op.Type != nil && types.IsBoolean(r.Op.Type) {
				// a constant: the other value never happens
				if r.Op.Const.String() == "true" {
					return &condFacts{t: s.known.clone(), f: allSet(n)}, true
				}
				return &condFacts{t: allSet(n), f: s.known.clone()}, true
			}
			return nil, false
		}
		if r.Op.Place.IsLocal() {
			if cf := s.conds[r.Op.Place.Local]; cf != nil {
				return &condFacts{t: cf.t.clone(), f: cf.f.clone()}, true
			}
		}
	}
	return nil, false
}

// rvalue checks rv and applies its kills; it reports whether rv, stored
// into a nil-able reference, is known non-nil.
func (c *nilChecker) rvalue(rv ir.Rvalue, s *nilState, pos token.Pos, final bool) bool {
	switch r := rv.(type) {
	case *ir.Use:
		c.operandPass(r.Op, s, pos, final)
		known := r.Op.Kind != ir.OpConst && c.isRoot(r.Op.Place) && s.known[r.Op.Place.Local]
		c.killOperand(r.Op, s)
		return known
	case *ir.BinOp:
		if (r.Op == token.EQL || r.Op == token.NEQ) && (types.IsNilable(r.X.Type) || types.IsNilable(r.Y.Type)) {
			c.operandPass(r.X, s, pos, final)
			c.operandPass(r.Y, s, pos, final)
			return false
		}
		c.operandUse(r.X, s, pos, final)
		c.operandUse(r.Y, s, pos, final)
	case *ir.UnOp:
		c.operandUse(r.X, s, pos, final)
	case *ir.Ref:
		rp := r.Pos
		if !rp.IsValid() {
			rp = pos
		}
		c.place(r.Place, s, rp, r.NilOK, final)
		if r.Mut {
			c.kill(r.Place, s)
		}
		if !r.NilOK {
			return true // a borrow of a place is never nil
		}
		// passing nil through: known non-nil when the reference it
		// passes on is
		n := len(r.Place.Proj)
		if n > 0 && r.Place.Proj[n-1].Kind == ir.ProjDeref {
			q := ir.Place{Local: r.Place.Local, Proj: r.Place.Proj[:n-1]}
			return c.isRoot(q) && s.known[q.Local]
		}
		return true
	case *ir.SliceRef:
		if r.Lo != nil {
			c.operandUse(*r.Lo, s, pos, final)
		}
		if r.Hi != nil {
			c.operandUse(*r.Hi, s, pos, final)
		}
		c.place(r.Place, s, r.Pos, false, final)
		if r.Mut {
			c.kill(r.Place, s)
		}
	case *ir.Call:
		c.args(r.Args, s, pos, final)
	case *ir.CallValue:
		c.place(r.Callee, s, pos, false, final)
		c.args(r.Args, s, pos, final)
	case *ir.CallIface:
		c.place(r.Recv, s, r.Pos, false, final)
		c.args(r.Args, s, pos, final)
	case *ir.FnBorrow:
		c.place(r.Place, s, r.Pos, false, final)
	case *ir.TypeTest:
		c.operandUse(r.Op, s, pos, final)
	case *ir.MapRef:
		c.operandUse(r.Key, s, pos, final)
		c.place(r.Map, s, r.Pos, false, final)
	case *ir.MapEntry:
		c.operandUse(r.Index, s, pos, final)
		c.place(r.Map, s, pos, false, final)
	case *ir.MakeClosure:
		c.closure(r, s, final)
	case *ir.Builtin:
		for _, a := range r.Args {
			if r.Name == "isnil" {
				c.operandPass(a, s, pos, final) // a test reads only the reference
				continue
			}
			c.operandUse(a, s, pos, final)
		}
	case *ir.Aggregate:
		for _, a := range r.Ops {
			c.operandUse(a, s, pos, final)
		}
	case *ir.Take:
		c.place(r.Place, s, pos, false, final)
		c.kill(r.Place, s)
	case *ir.Fmt:
		for _, a := range r.AllArgs() {
			c.operandUse(a, s, pos, final)
		}
	case *ir.FuncValue, *ir.GlobalRef, *ir.ConstRef, *ir.DeferTop:
	default:
		for i := range s.known {
			s.forget(ir.LocalID(i))
		}
	}
	return false
}

// closure checks a closure's captures and records what its body may
// assume about captured nil-able references.
func (c *nilChecker) closure(r *ir.MakeClosure, s *nilState, final bool) {
	seed := make([]bool, len(r.Fn.Captures))
	if r.Owned {
		for i, o := range r.Ops {
			c.operandPass(o, s, r.Pos, final)
			if i < len(seed) && o.Kind != ir.OpConst && c.isRoot(o.Place) {
				seed[i] = s.known[o.Place.Local]
			}
			c.killOperand(o, s)
		}
	}
	for i, p := range r.Places {
		nilOK := i < len(r.NilOK) && r.NilOK[i]
		if c.isRoot(p) {
			// the reference itself is captured
			c.place(p, s, r.Pos, false, final)
			if i < len(seed) {
				seed[i] = !r.Mut[i] && s.known[p.Local]
			}
		} else {
			c.place(p, s, r.Pos, nilOK, final)
		}
		if r.Mut[i] {
			c.kill(p, s)
		}
	}
	if old, ok := c.seeds[r.Fn]; ok {
		for i := range old {
			old[i] = old[i] && seed[i]
		}
	} else {
		c.seeds[r.Fn] = seed
	}
}
