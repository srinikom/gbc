// Package borrow implements GBC's ownership checks on the IR:
//
//  1. Initialization / move analysis (forward "maybe uninitialized" dataflow
//     over move paths): rejects use after move, use before initialization,
//     moves out of borrowed or indexed content, and partial moves out of types
//     with Drop.
//  2. Mutability: rejects writes and exclusive borrows through shared
//     references.
//  3. Non-lexical borrow checking: liveness of reference-typed locals
//     (backward dataflow) combined with loan flow (which loans each reference
//     local may hold; forward dataflow). A loan is live at a point if a
//     reference local that may hold it is live there. Every access is checked
//     against live loans on overlapping places.
//  4. Returned references: a returned reference may only hold loans of data
//     behind reference parameters.
//
// Input invariant: IR produced by package ir from a well-typed program.
// Output: diagnostics only; the IR is not modified.
package borrow

import (
	"fmt"
	"go/ast"
	"go/token"
	"sort"

	"gbc/internal/diag"
	"gbc/internal/ir"
	"gbc/internal/types"
)

// Check runs all ownership analyses on every function of prog.
func Check(prog *ir.Program, diags *diag.List) {
	checkNilable(prog, diags) // nil-able references (0058 decision 3)
	// Generics (docs/design/0023-generics.md): archetype instances are
	// checked first; when one has errors, the other instances of the same
	// generic declaration are not checked (they would repeat the errors
	// with concrete types). Errors in other instances get a note naming
	// the instance.
	root := func(f *types.Func) *types.Func {
		for f.Parent != nil {
			f = f.Parent
		}
		return f
	}
	bad := map[*ast.FuncDecl]bool{}
	for _, fn := range prog.Funcs {
		if r := root(fn.Src); r.Archetype {
			n := len(diags.Items)
			newFuncChecker(fn, diags).run()
			if len(diags.Items) > n {
				bad[r.Source] = true
			}
		}
	}
	for _, fn := range prog.Funcs {
		r := root(fn.Src)
		if r.Archetype || r.Source != nil && bad[r.Source] {
			continue
		}
		n := len(diags.Items)
		newFuncChecker(fn, diags).run()
		if r.Source != nil && r.InstPos.IsValid() {
			for k := n; k < len(diags.Items); k++ {
				d := &diags.Items[k]
				d.Notes = append(d.Notes, diag.Note{Pos: diags.Fset.Position(r.InstPos), Msg: "in " + r.FullName() + " (instantiated here)"})
			}
		}
	}
	// whole-program rules of //gbc:registry globals (registry.go)
	checkRegistries(prog, diags)
}

type accKind int

const (
	accRead accKind = iota
	accMove
	accWrite // assignment (destination) or in-place mutation
	accTake
	accBorrowShared
	accBorrowMut
	accDead // Drop or StorageDead
)

type access struct {
	place    ir.Place
	kind     accKind
	pos      token.Pos
	dst      bool   // destination write (happens after operand evaluation)
	init     bool   // destination of an initializing assignment
	call     bool   // exclusive use of a function value by calling it
	selfCall string // a recursive closure's self-call (the closure's name)
	deferred bool   // capture by a deferred function literal (runs at exit)
	// result: a named result moved into the function's result at a
	// return (the last use of it on that path, so never a move site)
	result bool
	// update: an in-place modification of an initialized value (append,
	// map insert/delete); unlike an assignment it does not (re)initialize.
	update bool
	mapOp  string // "insert into" / "delete from": names map updates in messages
}

type loan struct {
	place ir.Place
	mut   bool
	pos   token.Pos
	// origin >= 0 marks a pseudo-loan standing for data a parameter
	// borrows from the caller (index into funcChecker.origins); it never
	// conflicts with accesses (place.Local is -1).
	origin int
	// callee marks the exclusive use of a closure value by calling or
	// reborrowing it: what it protects are the closure's captures, not
	// the closure variable's own storage.
	callee bool
}

type funcChecker struct {
	fn    *ir.Func
	diags *diag.List

	// accCache memoizes stmtAccesses: every dataflow pass walks the
	// statements again (callers must not modify the slices)
	accCache map[ir.Stmt][]access

	preds [][]ir.BlockID
	rpo   []ir.BlockID
	// Unwinding (docs/design/0009-panics.md): unwindPreds[l] lists the
	// blocks whose panic points unwind to landing block l; panics[b][j]
	// marks statement j of block b as a panic point (index len(Stmts):
	// the terminator).
	unwindPreds [][]ir.BlockID
	panics      [][]bool
	// dropLive[b][j]: locals with a user Drop reading their references
	// that may be initialized at panic point j of block b (the landing
	// block destroys them, which uses their loans).
	dropLive [][]bitset

	// move paths
	paths    []*movePath
	pathKey  map[string]int
	rootPath []int // local -> path id
	moveSite map[int]token.Pos

	// loans
	loans  []loan
	loanAt map[*ir.Assign][]int // loans created by an assignment
	// derefLoans[l]: loans whose place goes through *l (l a reference local)
	derefLoans []bitset
	// isRef[l]: local l holds loans (its type is a reference, a borrowing
	// struct, or contains them: types.Borrows).
	isRef    []bool
	useSites [][]token.Pos // per local, positions of uses

	// lifetimes (docs/design/0008-lifetimes.md)
	origins      []origin
	entry        loanState               // loan state at function entry (parameter origins)
	storeAllowed map[ir.LocalID][]bitset // ref parameter -> origins storable behind it, per position of its pointee
	retAllowed   bitset                  // origins a returned value may hold; nil: any
	retLifes     string                  // the result's lifetimes, for messages
	retPos       []bitset                // per position of a result with several lifetimes: the origins it may hold (0049)
	retPosLifes  []string                // their lifetime names
	pts          [][]ptsTarget           // what each reference local may point into

	// per-position loan sets (slots.go, 0049): number of position sets
	// of each local's value and of its pointee, and where they start in
	// a loanState; stateLen is a loanState's length
	outerN, outerAt []int
	innerN, innerAt []int
	stateLen        int
	dropUse         []bool   // destroying the local runs a user Drop that reads its references
	dropReads       [][]bool // per statement: a Drop of a dropUse local that may still hold a value
	sigs            map[*types.Func]*sigEff

	deferredUse bool // checkInit is reporting a deferred literal's capture
	resultUse   bool // checkInit is reporting a named result's return
	unwinding   bool // checking a landing block

	initIn  []bitset // maybe-uninitialized move paths at block entry
	liveIn_ []bitset // live-in sets of the last liveness run
}

type movePath struct {
	local    ir.LocalID
	proj     []ir.Proj
	parent   int
	children []int
}

func newFuncChecker(fn *ir.Func, diags *diag.List) *funcChecker {
	c := &funcChecker{fn: fn, diags: diags, pathKey: map[string]int{}, moveSite: map[int]token.Pos{}, loanAt: map[*ir.Assign][]int{}}
	c.preds = make([][]ir.BlockID, len(fn.Blocks))
	for _, b := range fn.Blocks {
		if b.Term == nil {
			continue
		}
		for _, s := range b.Term.Succs() {
			c.preds[s] = append(c.preds[s], b.ID)
		}
	}
	c.unwindPreds = make([][]ir.BlockID, len(fn.Blocks))
	c.panics = make([][]bool, len(fn.Blocks))
	for _, b := range fn.Blocks {
		pp := make([]bool, len(b.Stmts)+1)
		any := false
		if b.Unwind >= 0 {
			for j, s := range b.Stmts {
				pp[j] = ir.MayPanic(fn, s)
				any = any || pp[j]
			}
			if b.Term != nil {
				pp[len(b.Stmts)] = ir.TermMayPanic(fn, b.Term)
				any = any || pp[len(b.Stmts)]
			}
			if any {
				c.unwindPreds[b.Unwind] = append(c.unwindPreds[b.Unwind], b.ID)
			}
		}
		c.panics[b.ID] = pp
	}
	c.rpo = reversePostorder(fn)
	c.isRef = make([]bool, len(fn.Locals))
	c.dropUse = make([]bool, len(fn.Locals))
	for i, l := range fn.Locals {
		c.isRef[i] = types.Borrows(l.Type)
		c.dropUse[i] = c.isRef[i] && types.HasUserDrop(l.Type)
	}
	c.layoutSlots()
	c.sigs = map[*types.Func]*sigEff{}

	c.useSites = make([][]token.Pos, len(fn.Locals))
	return c
}

func reversePostorder(fn *ir.Func) []ir.BlockID {
	seen := make([]bool, len(fn.Blocks))
	var post []ir.BlockID
	var visit func(b ir.BlockID)
	visit = func(b ir.BlockID) {
		seen[b] = true
		if u := fn.Blocks[b].Unwind; u >= 0 && !seen[u] {
			visit(u)
		}
		if t := fn.Blocks[b].Term; t != nil {
			for _, s := range t.Succs() {
				if !seen[s] {
					visit(s)
				}
			}
		}
		post = append(post, b)
	}
	visit(0)
	// unreachable blocks are appended so they are still visited (with
	// optimistic states) and never produce spurious errors.
	for i := range fn.Blocks {
		if !seen[i] {
			visit(ir.BlockID(i))
		}
	}
	out := make([]ir.BlockID, len(post))
	for i, b := range post {
		out[len(post)-1-i] = b
	}
	return out
}

func (c *funcChecker) run() {
	c.buildPaths()
	c.collectLoans()
	c.computePts()
	c.initAnalysis()
	c.dropLiveness()
	live := c.liveness()
	c.borrowAnalysis(live)
	c.checkSpawnEnvs()
	c.checkSyncConvs()
}

// checkSyncConvs checks the function values converted to a thread-safe
// function type func(sync, ...) (0048 decision 3d): a function literal
// (MakeClosure.Sync) or a local variable bound once to one or to a named
// function (Func.SyncChecks). Several goroutines may call the result at
// once, so the closure must capture nothing exclusively (it never
// assigns, mut-borrows, takes or exclusively calls a captured variable),
// every captured place must be thread-safe (the predicate wg.Go literals
// use, 0011, with 0051's rule for places reached through a borrowed
// interface), and every captured function value must itself be known and
// checked the same way, a named function, or thread-safe.
func (c *funcChecker) checkSyncConvs() {
	for _, b := range c.fn.Blocks {
		for _, s := range b.Stmts {
			as, ok := s.(*ir.Assign)
			if !ok {
				continue
			}
			if mc, ok := as.Src.(*ir.MakeClosure); ok && mc.Sync && !mc.Owned {
				if why := c.syncEnvWhy(mc, map[*ir.MakeClosure]bool{}); why != "" {
					c.errorf(mc.Pos, diag.Send, "cannot use this function literal as a thread-safe func (%s): %s", syncTypeOf(mc.Type), why)
				}
			}
			if mc, ok := as.Src.(*ir.MakeClosure); ok && mc.Sync && mc.Owned {
				if why := c.syncOwnEnvWhy(mc); why != "" {
					c.errorf(mc.Pos, diag.Send, "cannot use this function literal as a thread-safe owning closure (%s): %s", syncTypeOf(mc.Type), why)
				}
			}
		}
	}
	for _, sc := range c.fn.SyncChecks {
		q := sc.Place
		l := c.fn.Locals[q.Local]
		t := c.fn.PlaceType(q)
		var why string
		switch {
		case len(q.Proj) == 0 && l.NoEnv:
		case len(q.Proj) == 0 && l.Closure != nil:
			why = c.syncEnvWhy(l.Closure, map[*ir.MakeClosure]bool{})
		default:
			why = "its captures are not known here, so it may not be safe to call from several goroutines (only a local bound once to a function literal or a named function can be converted)"
		}
		if why != "" {
			c.errorf(sc.Pos, diag.Send, "cannot use %s (type %s) as a thread-safe func (%s): %s", c.placeName(q), t, syncTypeOf(t), why)
		}
	}
}

// syncOwnEnvWhy explains why the owning closure env, converted to a
// thread-safe *func(sync, ...) (0078 decision 3 (C), the owning form of
// 0048 decision 3d), cannot be called from several goroutines at once,
// or returns "". Its captures were moved or copied into its environment
// (Ops); the body may only read them (Mut, from ir.captureWrites), and
// each must be thread-safe: Sync, since every caller reads it, and Send,
// since the closure is dropped by whichever goroutine owns it last. A
// captured func value is an owning closure (a borrowing one cannot be
// captured by an owning closure), which the body may call only if it is
// itself thread-safe (otherwise the call is exclusive: Mut).
func (c *funcChecker) syncOwnEnvWhy(env *ir.MakeClosure) string {
	for i, o := range env.Ops {
		name := "a captured value"
		if o.Place.Local >= 0 && int(o.Place.Local) < len(c.fn.Locals) {
			name = c.placeName(o.Place)
		}
		t := o.Type
		if i < len(env.Mut) && env.Mut[i] {
			if types.IsFunc(t) {
				return fmt.Sprintf("it calls %s, which is not thread-safe (its calls may update what it captures)", name)
			}
			return fmt.Sprintf("it changes %s, which the goroutines calling it would share (use a mutex or an atomic)", name)
		}
		if !types.ThreadSafe(t) {
			return fmt.Sprintf("it captures %s (type %s): %s", name, t, types.NotSyncWhy(t))
		}
	}
	return ""
}

// syncTypeOf spells the thread-safe form of function type t.
func syncTypeOf(t *types.Type) string {
	if t != nil && t.Kind == types.OwnFn {
		if t.SyncMark {
			return t.String()
		}
		u := *t
		u.SyncMark = true
		return u.String()
	}
	if t == nil || t.Kind != types.Fn {
		return "func(sync, ...)"
	}
	if t.SyncMark {
		return t.String()
	}
	u := *t
	u.SyncMark = true
	return u.String()
}

// syncEnvWhy explains why the borrowing closure env cannot be called from
// several goroutines at once, or returns "".
func (c *funcChecker) syncEnvWhy(env *ir.MakeClosure, seen map[*ir.MakeClosure]bool) string {
	if seen[env] {
		return ""
	}
	seen[env] = true
	for i, q := range env.Places {
		t := c.fn.PlaceType(q)
		if env.Mut[i] {
			if types.IsFunc(t) {
				return fmt.Sprintf("it calls %s, which is not thread-safe (its calls may update what it captures)", c.placeName(q))
			}
			return fmt.Sprintf("it changes %s, which the goroutines calling it would share (use a mutex or an atomic)", c.placeName(q))
		}
		if pq, ok := ifaceRefPrefix(c.fn, q); ok {
			q, t = pq, c.fn.PlaceType(pq)
		}
		if !types.ThreadSafe(t) {
			return fmt.Sprintf("it captures %s (type %s): %s", c.placeName(q), t, types.NotSyncWhy(t))
		}
		if ut := types.Under(t); ut != nil && ut.Kind == types.Fn && !ut.SyncMark {
			l := c.fn.Locals[q.Local]
			switch {
			case len(q.Proj) == 0 && l.NoEnv:
			case len(q.Proj) == 0 && l.Closure != nil:
				if why := c.syncEnvWhy(l.Closure, seen); why != "" {
					return fmt.Sprintf("it calls %s, and %s", c.placeName(q), why)
				}
			default:
				return fmt.Sprintf("it calls %s (type %s), whose captures are not known here", c.placeName(q), t)
			}
		}
	}
	return ""
}

// checkSpawnEnvs checks the func values that wg.Go literals capture
// (moved, or borrowed when shared-callable, 0032 decision 2): the
// goroutine uses what they capture while the spawning function may too,
// so each of their captured variables must be thread-safe, as the
// literal's own captures are (0011). A func value is accepted only when
// its environment is known: a local bound once to a closure literal of
// this function (checked recursively) or to a named function (no
// environment). A func parameter, or a variable assigned more than once,
// may hold any closure, so it is rejected (like Rust's dyn Fn, which is
// not Send or Sync); the type checker rejects func values nested in other
// captured values.
func (c *funcChecker) checkSpawnEnvs() {
	for _, b := range c.fn.Blocks {
		for _, s := range b.Stmts {
			as, ok := s.(*ir.Assign)
			if !ok {
				continue
			}
			mc, ok := as.Src.(*ir.MakeClosure)
			if !ok || !mc.Spawn {
				continue
			}
			seen := map[*ir.MakeClosure]bool{}
			var walk func(name string, env *ir.MakeClosure)
			// fnPlace checks a captured func value q reached through name
			fnPlace := func(name string, q ir.Place) {
				l := c.fn.Locals[q.Local]
				switch {
				case c.fn.PlaceType(q).SyncMark:
					// a thread-safe function value: its captures were
					// checked where it was made (0048 decision 3b)
				case len(q.Proj) == 0 && l.Closure != nil:
					walk(name, l.Closure)
				case len(q.Proj) == 0 && l.NoEnv:
				case name == l.Name:
					c.errorf(mc.Pos, diag.Send, "wg.Go: the goroutine cannot call %s (type %s): its captures are not known here, so they may not be safe to share between goroutines (only a local bound once to a function literal or a named function can be used)", c.placeName(q), c.fn.PlaceType(q))
				default:
					c.errorf(mc.Pos, diag.Send, "wg.Go: the goroutine cannot call %s, which captures %s (type %s): its captures are not known here, so they may not be safe to share between goroutines", name, c.placeName(q), c.fn.PlaceType(q))
				}
			}
			isFn := func(t *types.Type) bool {
				ut := types.Under(t)
				return ut != nil && ut.Kind == types.Fn
			}
			walk = func(name string, env *ir.MakeClosure) {
				if seen[env] {
					return
				}
				seen[env] = true
				for _, q := range env.Places {
					t := c.fn.PlaceType(q)
					// a place reached through a borrowed interface (the
					// receiver of a method value r.M) has the interface's
					// type, which counts as thread-safe; the borrowed
					// interface itself is not (0051)
					if pq, ok := ifaceRefPrefix(c.fn, q); ok {
						q, t = pq, c.fn.PlaceType(pq)
					}
					if !types.ThreadSafe(t) {
						c.errorf(mc.Pos, diag.Send, "wg.Go: the goroutine cannot call %s, which captures %s (type %s): %s", name, c.placeName(q), t, types.NotSyncWhy(t))
						continue
					}
					if isFn(t) {
						fnPlace(name, q)
					}
				}
			}
			for _, p := range mc.Places {
				if isFn(c.fn.PlaceType(p)) {
					fnPlace(c.fn.Locals[p.Local].Name, p)
				}
			}
		}
	}
}

// ifaceRefPrefix returns the shortest prefix of q that is a borrowed
// interface dereferenced by the rest of q (r in *r), if any.
func ifaceRefPrefix(fn *ir.Func, q ir.Place) (ir.Place, bool) {
	t := fn.Locals[q.Local].Type
	for i, pr := range q.Proj {
		if pr.Kind == ir.ProjDeref && types.IsIfaceRef(t) {
			return ir.Place{Local: q.Local, Proj: q.Proj[:i]}, true
		}
		t = ir.ProjType(t, pr)
	}
	return ir.Place{}, false
}

// ---- access extraction ----

func operandAccess(op ir.Operand, pos token.Pos, out []access) []access {
	switch op.Kind {
	case ir.OpCopy, ir.OpRead:
		return append(out, access{place: op.Place, kind: accRead, pos: pos})
	case ir.OpMove:
		return append(out, access{place: op.Place, kind: accMove, pos: pos})
	}
	return out
}

func rvalueAccesses(rv ir.Rvalue, pos token.Pos, out []access) []access {
	switch r := rv.(type) {
	case *ir.Use:
		out = operandAccess(r.Op, pos, out)
	case *ir.BinOp:
		out = operandAccess(r.X, pos, out)
		out = operandAccess(r.Y, pos, out)
	case *ir.UnOp:
		out = operandAccess(r.X, pos, out)
	case *ir.Ref:
		k := accBorrowShared
		if r.Mut {
			k = accBorrowMut
		}
		out = append(out, access{place: r.Place, kind: k, pos: pos})
	case *ir.SliceRef:
		if r.Lo != nil {
			out = operandAccess(*r.Lo, pos, out)
		}
		if r.Hi != nil {
			out = operandAccess(*r.Hi, pos, out)
		}
		k := accBorrowShared
		if r.Mut {
			k = accBorrowMut
		}
		out = append(out, access{place: r.Place, kind: k, pos: pos})
	case *ir.Call:
		for i, a := range r.Args {
			if i < r.Self {
				// a recursive closure's self-call uses each captured
				// variable as the closure does: exclusively if it is
				// captured mutably (0032 decision 3)
				k := accRead
				if a.Type.Kind == types.MutRef {
					k = accBorrowMut
				}
				out = append(out, access{place: ir.Place{Local: a.Place.Local, Proj: []ir.Proj{{Kind: ir.ProjDeref}}}, kind: k, pos: pos, selfCall: r.Func.Self.Name})
				continue
			}
			out = operandAccess(a, pos, out)
		}
	case *ir.CallValue:
		if r.Shared {
			// a shared-callable closure (0032): calls only read it
			out = append(out, access{place: r.Callee, kind: accRead, pos: pos})
		} else {
			out = append(out, access{place: r.Callee, kind: accBorrowMut, pos: pos, call: true})
		}
		for _, a := range r.Args {
			out = operandAccess(a, pos, out)
		}
	case *ir.FnBorrow:
		k := accBorrowMut
		if r.Shared {
			k = accRead // a thread-safe function value (0048)
		}
		out = append(out, access{place: r.Place, kind: k, pos: pos})
	case *ir.CallIface:
		// A mutating method is an exclusive use of the interface value;
		// a shared one reads it.
		k := accRead
		if r.Mut {
			k = accBorrowMut
		}
		out = append(out, access{place: r.Recv, kind: k, pos: r.Pos})
		for _, a := range r.Args {
			out = operandAccess(a, pos, out)
		}
	case *ir.TypeTest:
		out = operandAccess(r.Op, pos, out)
	case *ir.DeferTop:
		out = append(out, access{place: ir.Place{Local: r.List}, kind: accRead, pos: pos})
	case *ir.MapRef:
		out = operandAccess(r.Key, pos, out)
		a := access{place: r.Map, kind: accBorrowShared, pos: r.Pos}
		if r.Mut {
			a.kind = accBorrowMut
		}
		if r.Mode == ir.MapInsertKey {
			a.mapOp = "insert into"
		}
		out = append(out, a)
	case *ir.MapEntry:
		out = operandAccess(r.Index, pos, out)
		out = append(out, access{place: r.Map, kind: accRead, pos: pos})
	case *ir.MakeClosure:
		if r.Owned {
			for _, o := range r.Ops {
				out = operandAccess(o, pos, out)
			}
		}
		for i, p := range r.Places {
			k := accBorrowShared
			if r.Mut[i] {
				k = accBorrowMut
			}
			if r.ByVal != nil && r.ByVal[i] {
				// wg.Go literal: copied or moved into the goroutine
				k = accRead
				if !types.IsCopy(r.Fn.Locals[r.Fn.Captures[i]].Type.Elem) {
					k = accMove
				}
			}
			out = append(out, access{place: p, kind: k, pos: pos, deferred: r.Deferred})
		}
	case *ir.Builtin:
		for _, a := range r.Args {
			out = operandAccess(a, pos, out)
		}
	case *ir.Aggregate:
		for _, a := range r.Ops {
			out = operandAccess(a, pos, out)
		}
	case *ir.Take:
		out = append(out, access{place: r.Place, kind: accTake, pos: pos})
	case *ir.Fmt:
		for _, a := range r.AllArgs() {
			out = operandAccess(a, pos, out)
		}
	}
	return out
}

// accesses returns the (cached) accesses of statement s.
func (c *funcChecker) accesses(s ir.Stmt) []access {
	if a, ok := c.accCache[s]; ok {
		return a
	}
	if c.accCache == nil {
		c.accCache = map[ir.Stmt][]access{}
	}
	a := stmtAccesses(s)
	if as, ok := s.(*ir.Assign); ok && c.fn.Ret >= 0 && as.Dst.Local == c.fn.Ret && len(as.Dst.Proj) == 0 {
		for i := range a {
			if a[i].kind == accMove && len(a[i].place.Proj) == 0 && c.fn.Locals[a[i].place.Local].Named {
				a[i].result = true
			}
		}
	}
	c.accCache[s] = a
	return a
}

func stmtAccesses(s ir.Stmt) []access {
	var out []access
	switch s := s.(type) {
	case *ir.Assign:
		out = rvalueAccesses(s.Src, s.P, out)
		out = append(out, access{place: s.Dst, kind: accWrite, pos: s.P, dst: true, init: s.Init})
	case *ir.Eval:
		out = rvalueAccesses(s.Src, s.P, out)
	case *ir.Drop:
		out = append(out, access{place: s.Place, kind: accDead, pos: s.P})
	case *ir.StorageDead:
		out = append(out, access{place: ir.Place{Local: s.Local}, kind: accDead, pos: s.P})
	case *ir.AppendInPlace:
		for _, e := range s.Elems {
			out = operandAccess(e, s.P, out)
		}
		out = append(out, access{place: s.Place, kind: accWrite, pos: s.P, dst: true, update: true})
	case *ir.Swap:
		// an in-place update of both places: initialized, writable, no
		// conflicting loans; nothing moves (0030 decision 1)
		out = append(out, access{place: s.A, kind: accWrite, pos: s.P, dst: true, update: true})
		out = append(out, access{place: s.B, kind: accWrite, pos: s.P, dst: true, update: true})
	case *ir.MapInsert:
		out = operandAccess(s.Key, s.P, out)
		out = operandAccess(s.Val, s.P, out)
		out = append(out, access{place: s.Map, kind: accWrite, pos: s.P, dst: true, update: true, mapOp: "insert into"})
	case *ir.MapDelete:
		out = operandAccess(s.Key, s.P, out)
		out = append(out, access{place: s.Map, kind: accWrite, pos: s.P, dst: true, update: true, mapOp: "delete from"})
	case *ir.Go:
		if s.Func == nil {
			out = operandAccess(s.Callee, s.P, out)
		}
		for _, a := range s.Args {
			out = operandAccess(a, s.P, out)
		}
	case *ir.Select:
		for _, cs := range s.Cases {
			out = operandAccess(cs.Chan, s.P, out)
			if cs.Send {
				out = operandAccess(cs.Val, s.P, out)
			}
		}
		for _, cs := range s.Cases {
			if !cs.Send {
				out = append(out, access{place: ir.Place{Local: cs.Recv}, kind: accWrite, pos: s.P, dst: true, init: true})
				if cs.OK >= 0 {
					out = append(out, access{place: ir.Place{Local: cs.OK}, kind: accWrite, pos: s.P, dst: true, init: true})
				}
			}
		}
		out = append(out, access{place: ir.Place{Local: s.Index}, kind: accWrite, pos: s.P, dst: true, init: true})
	case *ir.DeferPush:
		// The list is read, not overwritten: it keeps the records (and
		// loans) pushed before (docs/design/0022-defer-loops.md).
		for _, a := range s.Args {
			out = operandAccess(a, s.P, out)
		}
		out = append(out, access{place: ir.Place{Local: s.List}, kind: accRead, pos: s.P})
	case *ir.DeferPop:
		out = append(out, access{place: ir.Place{Local: s.List}, kind: accRead, pos: s.P})
		for _, d := range s.Dsts {
			out = append(out, access{place: ir.Place{Local: d}, kind: accWrite, pos: s.P, dst: true, init: true})
		}
	}
	return out
}

func termAccesses(t ir.Terminator) []access {
	switch t := t.(type) {
	case *ir.If:
		return operandAccess(t.Cond, token.NoPos, nil)
	case *ir.Panic:
		return operandAccess(t.Msg, t.P, nil)
	}
	return nil
}

// usedLocals returns locals read by an access (base locals of non-dest
// places, the base of projected destinations, and index locals).
func usedLocals(a access, f func(ir.LocalID)) {
	for _, p := range a.place.Proj {
		if p.Kind == ir.ProjIndex {
			f(p.Index)
		}
	}
	if a.kind == accDead {
		return
	}
	if a.dst && a.place.IsLocal() {
		return
	}
	f(a.place.Local)
}

// ---- move paths ----

func (c *funcChecker) pathFor(local ir.LocalID, proj []ir.Proj) int {
	key := pathKeyOf(local, proj)
	if id, ok := c.pathKey[key]; ok {
		return id
	}
	parent := -1
	if len(proj) > 0 {
		parent = c.pathFor(local, proj[:len(proj)-1])
	}
	id := len(c.paths)
	c.paths = append(c.paths, &movePath{local: local, proj: append([]ir.Proj(nil), proj...), parent: parent})
	c.pathKey[key] = id
	if parent >= 0 {
		c.paths[parent].children = append(c.paths[parent].children, id)
	}
	return id
}

func pathKeyOf(local ir.LocalID, proj []ir.Proj) string {
	b := make([]byte, 0, 8+len(proj)*3)
	b = append(b, byte(local), byte(local>>8), byte(local>>16), byte(local>>24))
	for _, p := range proj {
		switch p.Kind {
		case ir.ProjField:
			b = append(b, 'f', byte(p.Field), byte(p.Field>>8))
		case ir.ProjDeref:
			b = append(b, 'd')
		}
	}
	return string(b)
}

// movePathPrefix returns the longest move-path prefix of p and whether the
// whole place is a move path. Move paths go through struct/tuple fields and
// box dereferences only.
func (c *funcChecker) movePathPrefix(p ir.Place) (int, bool) {
	t := c.fn.Locals[p.Local].Type
	n := 0
	for _, pr := range p.Proj {
		ok := false
		switch pr.Kind {
		case ir.ProjField:
			ok = true
		case ir.ProjDeref:
			ok = t.Kind == types.Box
		}
		if !ok {
			break
		}
		t = ir.ProjType(t, pr)
		n++
	}
	return c.pathFor(p.Local, p.Proj[:n]), n == len(p.Proj)
}

func (c *funcChecker) buildPaths() {
	c.rootPath = make([]int, len(c.fn.Locals))
	for i := range c.fn.Locals {
		c.rootPath[i] = c.pathFor(ir.LocalID(i), nil)
	}
	for _, b := range c.fn.Blocks {
		for _, s := range b.Stmts {
			for _, a := range c.accesses(s) {
				c.movePathPrefix(a.place)
				usedLocals(a, func(l ir.LocalID) { c.useSites[l] = append(c.useSites[l], a.pos) })
			}
		}
		if b.Term != nil {
			for _, a := range termAccesses(b.Term) {
				c.movePathPrefix(a.place)
			}
		}
	}
}

func (c *funcChecker) collectLoans() {
	for _, b := range c.fn.Blocks {
		for _, s := range b.Stmts {
			if as, ok := s.(*ir.Assign); ok {
				add := func(p ir.Place, mut bool, pos token.Pos) {
					c.loanAt[as] = append(c.loanAt[as], len(c.loans))
					c.loans = append(c.loans, loan{place: p, mut: mut, pos: pos, origin: -1})
				}
				switch r := as.Src.(type) {
				case *ir.CallValue:
					// a reference result borrows the callee (its captures)
					if types.Borrows(c.fn.PlaceType(as.Dst)) {
						add(r.Callee, !r.Shared, r.Pos)
						c.loans[len(c.loans)-1].callee = true
					}
				case *ir.CallIface:
					if types.Borrows(c.fn.PlaceType(as.Dst)) {
						add(r.Recv, r.Mut, r.Pos)
					}
				case *ir.Ref:
					add(r.Place, r.Mut, r.Pos)
				case *ir.SliceRef:
					add(r.Place, r.Mut, r.Pos)
				case *ir.MapRef:
					add(r.Map, r.Mut, r.Pos)
				case *ir.FnBorrow:
					add(r.Place, !r.Shared, r.Pos)
					c.loans[len(c.loans)-1].callee = true
				case *ir.MakeClosure:
					if !r.Owned {
						for i, p := range r.Places {
							if r.ByVal == nil || !r.ByVal[i] {
								add(p, r.Mut[i], r.Pos)
							}
						}
					}
				}
			}
		}
	}
	c.collectOrigins()
	c.derefLoans = make([]bitset, len(c.fn.Locals))
	for li, l := range c.loans {
		if len(l.place.Proj) > 0 && l.place.Proj[0].Kind == ir.ProjDeref && c.isRef[l.place.Local] {
			if c.derefLoans[l.place.Local] == nil {
				c.derefLoans[l.place.Local] = newBitset(len(c.loans))
			}
			c.derefLoans[l.place.Local].set(li)
		}
	}
}

// ---- diagnostics helpers ----

// placeName renders a place in source terms (auto-deref is implicit).
func (c *funcChecker) placeName(p ir.Place) string {
	l := c.fn.Locals[p.Local]
	proj := p.Proj
	if (l.Entry != "" || l.Global != "" || l.Slot != "" || l.Capture) && len(proj) > 0 && proj[0].Kind == ir.ProjDeref {
		// *t for a map lookup temporary t: the entry itself; for a
		// package-level variable reference: the variable; for a closure's
		// capture parameter: the captured variable
		s := l.Entry
		if l.Global != "" {
			s = l.Global
		}
		if l.Slot != "" {
			s = l.Slot // *d of a case *any binding: the any variable
		}
		if l.Capture {
			s = l.Name
		}
		t := l.Type.Elem
		for _, pr := range proj[1:] {
			switch pr.Kind {
			case ir.ProjField:
				if t.Kind != types.Tuple {
					s = s + "." + types.StructOf(t).Fields[pr.Field].Name
				}
			case ir.ProjIndex:
				s = s + "[_]"
			}
			t = ir.ProjType(t, pr)
		}
		return s
	}
	if l.Kind == ir.LocalTemp || l.Kind == ir.LocalDefer || l.Name == "" {
		return "temporary value"
	}
	s := l.Name
	t := l.Type
	pendingDeref := 0
	for _, pr := range p.Proj {
		switch pr.Kind {
		case ir.ProjDeref:
			if !types.IsView(t) { // a view's elements are written v[...], not *v
				pendingDeref++
			}
		case ir.ProjField:
			pendingDeref = 0
			if t.Kind == types.Tuple {
				s = s + "." + string(rune('0'+pr.Field))
			} else {
				s = s + "." + types.StructOf(t).Fields[pr.Field].Name
			}
		case ir.ProjIndex:
			pendingDeref = 0
			s = s + "[_]"
		}
		t = ir.ProjType(t, pr)
	}
	for i := 0; i < pendingDeref; i++ {
		s = "*" + s
	}
	return s
}

func (c *funcChecker) pathName(id int) string {
	mp := c.paths[id]
	return c.placeName(ir.Place{Local: mp.local, Proj: mp.proj})
}

func (c *funcChecker) errorf(pos token.Pos, cat, format string, args ...any) *diag.Diagnostic {
	return c.diags.Errorf(pos, cat, format, args...)
}

func (c *funcChecker) note(d *diag.Diagnostic, pos token.Pos, format string, args ...any) {
	if pos.IsValid() {
		c.diags.Note(d, pos, format, args...)
	}
}

// laterUse finds the first use of local l after pos (or the first use
// overall for loop back edges).
func (c *funcChecker) laterUse(l ir.LocalID, pos token.Pos) token.Pos {
	sites := append([]token.Pos(nil), c.useSites[l]...)
	sort.Slice(sites, func(i, j int) bool { return sites[i] < sites[j] })
	for _, s := range sites {
		if s > pos {
			return s
		}
	}
	if len(sites) > 0 {
		return sites[0]
	}
	return token.NoPos
}
