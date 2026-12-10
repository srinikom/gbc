package borrow

import (
	"fmt"
	"go/token"
	"strings"

	"gbc/internal/diag"
	"gbc/internal/ir"
	"gbc/internal/types"
)

// initAnalysis computes "maybe uninitialized" move paths and reports uses of
// moved or uninitialized values, illegal moves, and mutability violations.
func (c *funcChecker) initAnalysis() {
	n := len(c.paths)
	in := make([]bitset, len(c.fn.Blocks))
	out := make([]bitset, len(c.fn.Blocks))
	uw := make([]bitset, len(c.fn.Blocks)) // states at panic points
	for i := range c.fn.Blocks {
		in[i] = newBitset(n)
		out[i] = newBitset(n)
		uw[i] = newBitset(n)
	}
	// Entry: everything uninitialized except parameters and defer slots.
	entry := newBitset(n)
	for id, mp := range c.paths {
		k := c.fn.Locals[mp.local].Kind
		if k != ir.LocalParam && k != ir.LocalDefer {
			entry.set(id)
		}
	}
	reachable := make([]bool, len(c.fn.Blocks))
	reachable[0] = true
	in[0].assign(entry)
	changed := true
	for changed {
		changed = false
		for _, b := range c.rpo {
			if b != 0 {
				st := newBitset(n)
				any := false
				for _, p := range c.preds[b] {
					if reachable[p] {
						st.union(out[p])
						any = true
					}
				}
				for _, p := range c.unwindPreds[b] {
					if reachable[p] {
						st.union(uw[p])
						any = true
					}
				}
				if any && !reachable[b] {
					reachable[b] = true
					changed = true
				}
				in[b] = st
			}
			st := in[b].copy()
			u := newBitset(n)
			c.initBlock(b, st, false, u)
			if !st.equal(out[b]) || !u.equal(uw[b]) {
				out[b] = st
				uw[b] = u
				changed = true
			}
		}
	}
	c.initIn = in
	for _, b := range c.rpo {
		if reachable[b] {
			c.initBlock(b, in[b].copy(), true, nil)
		}
	}
}

// initBlock applies block b to the state st. When uw is non-nil it
// accumulates the states at the block's panic points: before and after
// each statement that may panic (a panic may happen after some of its
// operands were moved).
func (c *funcChecker) initBlock(b ir.BlockID, st bitset, report bool, uw bitset) {
	blk := c.fn.Blocks[b]
	c.unwinding = blk.Landing
	for j, s := range blk.Stmts {
		pp := uw != nil && c.panics[b][j]
		if pp {
			uw.union(st)
		}
		for _, a := range c.accesses(s) {
			c.initAccess(st, a, report)
		}
		if pp {
			uw.union(st)
		}
	}
	if blk.Term != nil {
		pp := uw != nil && c.panics[b][len(blk.Stmts)]
		if pp {
			uw.union(st)
		}
		for _, a := range termAccesses(blk.Term) {
			c.initAccess(st, a, report)
		}
		if pp {
			uw.union(st)
		}
	}
}

func (c *funcChecker) setTree(st bitset, id int, v bool) {
	if v {
		st.set(id)
	} else {
		st.clear(id)
	}
	for _, ch := range c.paths[id].children {
		c.setTree(st, ch, v)
	}
}

// firstUninit returns an uninitialized path among the ancestors of id (and
// id itself), and, if deep, its descendants.
func (c *funcChecker) firstUninit(st bitset, id int, deep bool) int {
	top := -1 // report the outermost uninitialized ancestor
	for p := id; p >= 0; p = c.paths[p].parent {
		if st.has(p) {
			top = p
		}
	}
	if top >= 0 {
		return top
	}
	if deep {
		var walk func(int) int
		walk = func(x int) int {
			for _, ch := range c.paths[x].children {
				if st.has(ch) {
					return ch
				}
				if r := walk(ch); r >= 0 {
					return r
				}
			}
			return -1
		}
		return walk(id)
	}
	return -1
}

func (c *funcChecker) exempt(l ir.LocalID) bool { return c.fn.Locals[l].Kind == ir.LocalDefer }

func (c *funcChecker) initAccess(st bitset, a access, report bool) {
	// Index locals are read.
	for _, p := range a.place.Proj {
		if p.Kind == ir.ProjIndex {
			c.checkInit(st, ir.Place{Local: p.Index}, a.pos, true, report)
		}
	}
	switch a.kind {
	case accDead:
		mp, _ := c.movePathPrefix(a.place)
		c.setTree(st, mp, true)
		return
	case accWrite:
		mp, whole := c.movePathPrefix(a.place)
		if report {
			c.checkMutable(a)
		}
		if a.update {
			c.checkInit(st, a.place, a.pos, true, report)
			return
		}
		if whole {
			if parent := c.paths[mp].parent; parent >= 0 {
				if u := c.firstUninit(st, parent, false); u >= 0 && report && !c.exempt(a.place.Local) {
					d := c.errorf(a.pos, diag.Move, "cannot assign to %s: %s was moved or is uninitialized", c.placeName(a.place), c.pathName(u))
					c.note(d, c.moveSite[u], "value moved here")
				}
			}
			c.setTree(st, mp, false)
			return
		}
		c.checkInit(st, a.place, a.pos, false, report)
		return
	case accMove:
		mp, whole := c.movePathPrefix(a.place)
		if report {
			c.checkMovable(a, whole)
		}
		wasInit := c.firstUninit(st, mp, whole) < 0
		c.resultUse = a.result
		c.checkInit(st, a.place, a.pos, true, report)
		c.resultUse = false
		if whole {
			c.setTree(st, mp, true)
			// only a move of an initialized value is a move site (moving
			// an uninitialized one is reported as such); a named result's
			// move at a return ends the function, so it never explains a
			// later use
			if _, ok := c.moveSite[mp]; !ok && wasInit && !a.result {
				c.moveSite[mp] = a.pos
			}
		}
		return
	case accTake, accBorrowMut:
		if report {
			c.checkMutable(a)
		}
	}
	c.checkInitAcc(st, a, report)
}

func (c *funcChecker) checkInitAcc(st bitset, a access, report bool) {
	c.deferredUse, c.resultUse = a.deferred, a.result
	c.checkInit(st, a.place, a.pos, true, report)
	c.deferredUse, c.resultUse = false, false
}

func (c *funcChecker) checkInit(st bitset, p ir.Place, pos token.Pos, deep bool, report bool) {
	if c.exempt(p.Local) {
		return
	}
	mp, whole := c.movePathPrefix(p)
	u := c.firstUninit(st, mp, deep && whole)
	if u < 0 || !report {
		return
	}
	if c.resultUse && c.unwinding {
		// named results stored while unwinding are returned only if a
		// deferred call recovers, which needs results with zero values;
		// moved-out storage is zeroed (0009, 0020)
		return
	}
	// Find a recorded move of u or a related path for the note.
	site, ok := c.moveSite[u]
	if !ok {
		for q := u; q >= 0 && !ok; q = c.paths[q].parent {
			site, ok = c.moveSite[q]
		}
	}
	if !ok {
		for id, s := range c.moveSite {
			if c.isDescendant(id, u) {
				site, ok = s, true
				break
			}
		}
	}
	name := c.pathName(u) // the variable (or field) that is uninitialized
	if !ok && c.resultUse && u == mp {
		// the move of a named result into the result at a return, and
		// no move explains it: it was never assigned on some path
		c.errorf(pos, diag.Init, "named result %s may be unassigned at this return (its type %s has no zero value, so assign it on every path)", name, c.fn.Locals[p.Local].Type)
		return
	}
	if ok {
		var d *diag.Diagnostic
		if u != mp && !c.isDescendant(mp, u) {
			d = c.errorf(pos, diag.Move, "use of partially moved value: %s (%s was moved)", c.placeName(p), name)
		} else {
			d = c.errorf(pos, diag.Move, "use of moved value: %s", name)
		}
		if c.deferredUse && c.unwinding {
			c.note(d, site, "value moved here; a panic after this point unwinds the function and runs the deferred function")
		} else if c.deferredUse {
			c.note(d, site, "value moved here, before the deferred function runs at function exit")
		} else if site == pos {
			c.note(d, site, "value moved here (earlier in the same statement, or in a previous iteration of a loop)")
		} else if site > pos {
			c.note(d, site, "value moved here, in a previous iteration of the loop")
		} else {
			c.note(d, site, "value moved here")
		}
		return
	}
	if c.deferredUse {
		// a deferred literal is created when its call runs, at function
		// exit: its captures must still be alive then (0004, 0022)
		c.errorf(pos, diag.Init, "deferred function literal uses %s, which may be uninitialized or already destroyed when the deferred call runs at function exit; pass it as an argument instead: defer func(%s %s) { ... }(%s)", name, name, c.fn.Locals[p.Local].Type, name)
		return
	}
	if t := c.fn.Locals[p.Local].Type; u == mp && len(p.Proj) == 0 && c.paths[u].parent < 0 && !types.Zeroable(t) && c.fn.Locals[p.Local].Kind != ir.LocalTemp {
		if t.Kind == types.Named && t.Name.Archetype {
			c.errorf(pos, diag.Init, "use of possibly uninitialized %s (type parameter %s may stand for a type with a destructor, which has no zero value, so var %s %s does not initialize it; constrain %s with zeroable, copyable or a type set, or take the value as a parameter)", name, t, name, t, t)
			return
		}
		c.errorf(pos, diag.Init, "use of possibly uninitialized %s (type %s has no zero value, so var %s %s does not initialize it; assign a value on every path first)", name, t, name, t)
		return
	}
	c.errorf(pos, diag.Init, "use of possibly uninitialized %s", name)
}

// moveHint suggests the alternatives to a move out of a borrowed place
// that exist for type t (take needs a zero value, clone a cloneable type).
func moveHint(t *types.Type) string {
	z, cl := types.Zeroable(t), types.Cloneable(t)
	switch {
	case z && cl:
		return "use take(...) to leave a zero value, or clone(...)"
	case z:
		return "use take(...) to leave a zero value"
	case cl:
		return "use clone(...)"
	case t.Kind == types.Named && t.Name.Archetype:
		return fmt.Sprintf("type parameter %s may stand for a type with a destructor, which can be neither taken nor cloned; borrow it instead", t)
	}
	return fmt.Sprintf("%s has no zero value and cannot be cloned; borrow it instead", t)
}

func (c *funcChecker) isDescendant(x, anc int) bool {
	for p := x; p >= 0; p = c.paths[p].parent {
		if p == anc {
			return true
		}
	}
	return false
}

// checkMovable reports moves out of places that are not move paths and
// partial moves out of types with Drop.
func (c *funcChecker) checkMovable(a access, whole bool) {
	if l := c.fn.Locals[a.place.Local]; l.Global != "" && len(a.place.Proj) > 0 {
		name := c.placeName(a.place)
		if len(a.place.Proj) == 1 {
			c.errorf(a.pos, diag.Move, "cannot move out of package-level variable %s (borrow it with &%s, or copy it with clone(%s))", name, name, name)
		} else {
			c.errorf(a.pos, diag.Move, "cannot move out of %s, which is part of package-level variable %s (borrow it, or copy it with clone(...))", name, l.Global)
		}
		return
	}
	t := c.fn.Locals[a.place.Local].Type
	mt := t // the type of the moved value
	for _, pr := range a.place.Proj {
		mt = ir.ProjType(mt, pr)
	}
	hint := moveHint(mt)
	if types.IsMaybe(mt) && len(a.place.Proj) > 0 {
		// (a temporary holding a converted value moves into its field)
		name := c.placeName(a.place)
		c.errorf(a.pos, diag.Move, "cannot move out of %s: a %s field cannot be moved out (borrow its elements with %s[:])", name, mt, name)
		return
	}
	for _, pr := range a.place.Proj {
		switch pr.Kind {
		case ir.ProjDeref:
			if l := c.fn.Locals[a.place.Local]; l.Capture && len(a.place.Proj) >= 1 {
				if c.fn.Src.Owned {
					c.errorf(a.pos, diag.Move, "cannot move captured variable %s out of an owning closure (it may be called again); use clone(%s) or take(%s)", l.Name, l.Name, l.Name)
				} else {
					c.errorf(a.pos, diag.Move, "cannot move captured variable %s out of a borrowing closure (it may be called again); use clone(%s)", l.Name, l.Name)
				}
				return
			}
			if types.IsView(t) {
				c.errorf(a.pos, diag.Move, "cannot move out of %s, which is behind a view (%s)", c.placeName(a.place), strings.Replace(hint, "take(...)", "take(...) on a mutview", 1))
				return
			}
			if l := c.fn.Locals[a.place.Local]; l.Entry != "" {
				c.errorf(a.pos, diag.Move, "cannot move out of map entry %s; borrow it with &%s, or clone(%s)", l.Entry, l.Entry, l.Entry)
				return
			}
			if types.IsRef(t) {
				c.errorf(a.pos, diag.Move, "cannot move out of %s, which is behind a reference (%s)", c.placeName(a.place), hint)
				return
			}
			if types.IsShared(t) {
				c.errorf(a.pos, diag.Move, "cannot move out of %s, which is shared by an %s handle (other handles may use it; use clone(...))", c.placeName(a.place), sharedName(t))
				return
			}
			if t.Kind == types.Guard {
				c.errorf(a.pos, diag.Move, "cannot move out of %s, which is behind a %s (%s)", c.placeName(a.place), guardName(t), hint)
				return
			}
		case ir.ProjIndex:
			c.errorf(a.pos, diag.Move, "cannot move out of element %s of a slice or array (%s)", c.placeName(a.place), hint)
			return
		case ir.ProjField:
			if t.Kind == types.Named && t.Name.HasDrop() {
				c.errorf(a.pos, diag.Move, "cannot move out of field %s: type %s implements Drop", c.placeName(a.place), t)
				return
			}
		}
		t = ir.ProjType(t, pr)
	}
	_ = whole
}

// checkMutable rejects writes/exclusive access through shared references.
func (c *funcChecker) checkMutable(a access) {
	if l := c.fn.Locals[a.place.Local]; l.Global != "" && l.Type.Kind == types.Ref && len(a.place.Proj) > 0 && !c.throughOther(a.place) {
		why := "package-level variables are read-only after initialization; use an atomic, mutex[T] or rwmutex[T] for shared mutable state"
		if l.Registry {
			why += " (" + l.Global + " is a registry: only registration functions of its package, run during package initialization, write it; docs/design/0059-package-init-order.md)"
		}
		name := c.placeName(a.place)
		of := ""
		if len(a.place.Proj) > 1 {
			of = " (part of package-level variable " + l.Global + ")"
		}
		switch {
		case a.mapOp != "":
			c.errorf(a.pos, diag.Mutability, "cannot %s map %s%s: %s", a.mapOp, name, of, why)
		case a.call:
			c.errorf(a.pos, diag.Mutability, "cannot call %s%s: calling a closure may update its captured state, and %s", name, of, why)
		case a.kind == accBorrowMut:
			c.errorf(a.pos, diag.Mutability, "cannot borrow %s%s as mutable: %s", name, of, why)
		case a.kind == accTake:
			c.errorf(a.pos, diag.Mutability, "cannot take %s%s: %s", name, of, why)
		default:
			c.errorf(a.pos, diag.Mutability, "cannot assign to %s%s: %s", name, of, why)
		}
		return
	}
	t := c.fn.Locals[a.place.Local].Type
	for i, pr := range a.place.Proj {
		if pr.Kind == ir.ProjIndex && t.Kind == types.Maybe {
			// a read-only maybe field (0052 decision 4b): its borrowed
			// state may be a shared view
			name := c.placeName(a.place)
			fname := c.placeName(ir.Place{Local: a.place.Local, Proj: a.place.Proj[:i]})
			switch a.kind {
			case accBorrowMut:
				c.errorf(a.pos, diag.Mutability, "cannot borrow %s as mutable: %s is a read-only %s (declare the field mutmaybe)", name, fname, t)
			case accTake:
				c.errorf(a.pos, diag.Mutability, "cannot take %s: %s is a read-only %s", name, fname, t)
			default:
				c.errorf(a.pos, diag.Mutability, "cannot assign to %s: %s is a read-only %s (declare the field mutmaybe)", name, fname, t)
			}
			return
		}
		if pr.Kind == ir.ProjDeref && types.IsMutList(t) && i+2 == len(a.place.Proj) && a.place.Proj[i+1].Kind == ir.ProjIndex && a.kind != accBorrowMut && !a.call && a.mapOp == "" {
			// dest[i] = mut(y): an element of a ...mut[any] list is a
			// borrow its caller (or a forwarding caller) lent and still
			// uses; replacing it would hand that caller a borrow that may
			// not outlive the call (docs/design/0076-database-sql.md
			// decision 1 (A))
			c.errorf(a.pos, diag.Mutability, "cannot assign to %s: the elements of a ...mut[any] list are the caller's borrows, lent for the call", c.placeName(a.place))
			return
		}
		if pr.Kind == ir.ProjDeref && t.Kind == types.View {
			name := c.placeName(a.place)
			vname := c.placeName(ir.Place{Local: a.place.Local, Proj: a.place.Proj[:i]})
			switch a.kind {
			case accBorrowMut:
				c.errorf(a.pos, diag.Mutability, "cannot borrow elements of %s as mutable: %s is a shared view (create a mutview with mut(s[a:b]) from the owner)", vname, vname)
			case accTake:
				c.errorf(a.pos, diag.Mutability, "cannot take %s: %s is a shared view", name, vname)
			default:
				c.errorf(a.pos, diag.Mutability, "cannot assign to %s: %s is a shared view", name, vname)
			}
			return
		}
		if pr.Kind == ir.ProjDeref && (types.IsShared(t) || t.Kind == types.Guard && !t.Excl) {
			what := "shared by an " + sharedName(t) + " handle"
			fix := "use a cell[T] or mutex[T] inside it for mutable state"
			if t.Kind == types.Guard {
				what, fix = "behind a "+guardName(t), "use BorrowMut / Lock for exclusive access"
			}
			switch {
			case a.mapOp != "":
				c.errorf(a.pos, diag.Mutability, "cannot %s map %s, which is %s (%s)", a.mapOp, c.placeName(a.place), what, fix)
			case a.call:
				c.errorf(a.pos, diag.Mutability, "cannot call %s, which is %s: calling a closure may update its captured state", c.placeName(a.place), what)
			case a.kind == accBorrowMut:
				c.errorf(a.pos, diag.Mutability, "cannot borrow %s as mutable, as it is %s (%s)", c.placeName(a.place), what, fix)
			case a.kind == accTake:
				c.errorf(a.pos, diag.Mutability, "cannot take %s, as it is %s", c.placeName(a.place), what)
			default:
				c.errorf(a.pos, diag.Mutability, "cannot assign to %s, which is %s (%s)", c.placeName(a.place), what, fix)
			}
			return
		}
		if pr.Kind == ir.ProjDeref && t.Kind == types.Ref {
			if a.mapOp != "" {
				c.errorf(a.pos, diag.Mutability, "cannot %s map %s, which is behind a shared reference", a.mapOp, c.placeName(a.place))
				return
			}
			if a.call {
				c.errorf(a.pos, diag.Mutability, "cannot call %s through a shared reference: calling a closure may update its captured state", c.placeName(a.place))
				return
			}
			switch a.kind {
			case accBorrowMut:
				c.errorf(a.pos, diag.Mutability, "cannot borrow %s as mutable, as it is behind a shared reference", c.placeName(a.place))
			case accTake:
				c.errorf(a.pos, diag.Mutability, "cannot take %s, as it is behind a shared reference", c.placeName(a.place))
			default:
				c.errorf(a.pos, diag.Mutability, "cannot assign to %s, which is behind a shared reference", c.placeName(a.place))
			}
			return
		}
		t = ir.ProjType(t, pr)
	}
	switch {
	case types.IsMaybe(t) && a.kind == accTake:
		c.errorf(a.pos, diag.Move, "cannot take %s: a %s field cannot be moved out (borrow its elements with %s[:])", c.placeName(a.place), t, c.placeName(a.place))
	case t.Kind == types.Maybe && a.kind == accBorrowMut:
		c.errorf(a.pos, diag.Mutability, "cannot borrow elements of %s as mutable: it is a read-only %s (declare the field mutmaybe)", c.placeName(a.place), t)
	}
}

func sharedName(t *types.Type) string {
	if types.Under(t).Kind == types.Arc {
		return "arc"
	}
	return "rc"
}

// guardName names a guard in diagnostics.
func guardName(t *types.Type) string {
	switch {
	case t.Src == types.Cell && t.Excl:
		return "cell guard (BorrowMut)"
	case t.Src == types.Cell:
		return "cell guard (Borrow)"
	case t.Excl:
		return "lock guard"
	}
	return "read-lock guard (RLock)"
}

// throughOther reports whether place p (rooted at a package-level variable
// reference) passes through another reference, view or handle after the
// variable itself, so that the access is judged by that indirection.
func (c *funcChecker) throughOther(p ir.Place) bool {
	t := c.fn.Locals[p.Local].Type
	for i, pr := range p.Proj {
		if i > 0 && pr.Kind == ir.ProjDeref && types.Under(t).Kind != types.Box {
			return true // a box is part of the variable; references, views and handles are not
		}
		t = ir.ProjType(t, pr)
	}
	return false
}
