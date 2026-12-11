package ir

import (
	"go/ast"
	"go/constant"
	"go/token"
	"sort"

	"gbc/internal/types"
)

type scope struct{ locals []LocalID }

type loopCtx struct {
	brk, cont BlockID // cont == -1 for switch
	depth     int     // len(scopes) when the construct was entered
	label     string  // label of the statement ("" if none)
	fall      BlockID // switch: the next clause body (fallthrough)
}

// scopeMark is a scope and how many locals it held at some point.
type scopeMark struct {
	sc *scope
	n  int
}

// labelInfo is a label of the function being lowered (M16,
// docs/design/0018-labels.md).
type labelInfo struct {
	block   *Block
	defined bool
	chain   []scopeMark // scopes at the label
	pending []pendingGoto
}

// pendingGoto is a forward goto whose cleanup is emitted into tramp once
// the label's scopes are known.
type pendingGoto struct {
	tramp   *Block
	chain   []scopeMark
	lowered int
	pos     token.Pos
}

type deferRec struct {
	flag LocalID // static mode: set once the defer statement ran
	call *ast.CallExpr
	ci   *types.CallInfo
	args []LocalID // -1 for constant arguments (fmt only)
	fn   LocalID   // the deferred function value (-1: a literal or a direct call)
	tag  int       // dynamic mode: the record tag (1-based)
	pos  token.Pos
}

type builder struct {
	prog   *Program
	info   *types.Info
	capt   map[*types.Var]bool // captured variables (closure bodies)
	fn     *Func
	cur    *Block
	vars   map[*types.Var]LocalID
	scopes []*scope
	loops  []*loopCtx
	defers []*deferRec
	deferM map[*ast.DeferStmt]*deferRec
	// dlist >= 0: the function has a defer that may run more than once and
	// keeps every deferred call in this run-time list (0022); drains
	// records the drain loops for pruneDrains.
	dlist  LocalID
	drains []*drain
	// lowered: deferred calls whose defer statement has been lowered, in
	// order; a statement lowered after k of them unwinds to landings[k].
	lowered   []*deferRec
	landings  map[int]*Block
	inLanding bool
	temps     []*scope
	// extend: temporaries of the statement being lowered belong to the
	// enclosing scope (init statements of if/switch: they live until the
	// end of the whole statement, like Rust's if-let scrutinee).
	extend bool

	labelOf map[ast.Stmt]string // labeled loops, switches and selects
	labels  map[string]*labelInfo

	named []LocalID // named results (docs/design/0020-named-results.md)
	site  LocalID   // a CallSite function's hidden call-site parameter (0: none)
}

// Build lowers every checked function to IR. It must only be called when
// type checking reported no errors.
func Build(info *types.Info) *Program {
	prog := &Program{Info: info, lits: map[*types.Func]*Func{}, thunks: map[string]*Func{},
		closureOf: map[*types.Var]*MakeClosure{}, noEnv: map[*types.Var]bool{}, scanned: map[*types.Func]bool{}, assigned: map[*types.Var]bool{}}
	for _, f := range info.Funcs {
		if f.Extern {
			continue // implemented in the C runtime (gbc_std.h)
		}
		fn := buildFunc(prog, info, f)
		prog.Funcs = append(prog.Funcs, fn)
		if f == info.Main {
			prog.Main = fn
		}
	}
	for _, p := range info.Packages {
		if fn := buildPkgInit(prog, info, p); fn != nil {
			prog.Funcs = append(prog.Funcs, fn)
			prog.Inits = append(prog.Inits, fn)
		}
	}
	return prog
}

func buildFunc(prog *Program, info *types.Info, f *types.Func) *Func {
	b := newBuilder(prog, info)
	body := f.Body()
	pos := body.Pos()
	if f.Decl != nil {
		pos = f.Decl.Pos()
	} else {
		pos = f.Lit.Pos()
	}
	fn := &Func{Name: f.FullName(), Src: f, Ret: -1, RetType: f.Result(), Pos: pos, End: body.Rbrace}
	b.fn = fn
	b.cur = b.newBlock()
	b.pushScope()
	if f.Recv != nil {
		id := b.newLocal(f.Recv.Name, f.Recv.Type, f.Recv.Pos, LocalParam)
		b.vars[f.Recv] = id
		fn.Params = append(fn.Params, id)
	}
	for _, v := range f.Captures {
		// Captured variables become mut[T] parameters; borrowing closures
		// downgrade them to ref[T] after lowering if never mutated.
		id := b.newLocal(v.Name, types.NewRawRef(v.Type, true), v.Pos, LocalParam)
		fn.Locals[id].Capture = true
		b.vars[v] = id
		b.capt[v] = true
		fn.Params = append(fn.Params, id)
		fn.Captures = append(fn.Captures, id)
	}
	for _, p := range f.Params {
		id := b.newLocal(p.Name, p.Type, p.Pos, LocalParam)
		b.vars[p] = id
		fn.Params = append(fn.Params, id)
	}
	if f.CallSite {
		// the hidden call-site parameter (types.Func.CallSite), last
		id := b.newLocal("callsite", types.NewRef(types.TString), f.Pos, LocalParam)
		if f.Site != nil {
			b.vars[f.Site] = id
		}
		fn.Params = append(fn.Params, id)
		b.site = id + 1
	}
	for _, v := range f.ResultVars {
		// named results: locals of the body, zeroed when the type has a
		// zero value, moved into the result after the deferred calls ran
		id := b.newLocal(v.Name, v.Type, v.Pos, LocalUser)
		b.fn.Locals[id].Named = true
		b.vars[v] = id
		b.named = append(b.named, id)
		if types.Zeroable(v.Type) {
			b.assign(Place{Local: id}, &Use{Op: zeroOp(v.Type)}, true, v.Pos)
		}
	}
	if len(f.Results) > 0 {
		fn.Ret = b.newLocalNoScope("", fn.RetType, f.Pos, LocalReturn)
	}
	// declarations generated for the function (range-over-func defer
	// records, types/rangefunc.go)
	b.stmtList(b.info.FuncPrologue[f])
	b.collectDefers(body)
	b.stmtList(body.List)
	if b.cur != nil {
		if len(f.Results) == 0 {
			b.exit(body.Rbrace)
		} else {
			b.terminate(&Panic{Msg: Operand{Kind: OpConst, Const: constant.MakeString("missing return"), Type: types.TString}, P: body.Rbrace})
		}
	}
	b.finishLandings(body.Rbrace)
	b.pruneDrains()
	if f.Lit != nil && !f.Owned {
		inferCaptureModes(fn)
	}
	return fn
}

func newBuilder(prog *Program, info *types.Info) *builder {
	return &builder{prog: prog, info: info, vars: map[*types.Var]LocalID{}, capt: map[*types.Var]bool{},
		deferM: map[*ast.DeferStmt]*deferRec{}, landings: map[int]*Block{}, dlist: -1,
		labelOf: map[ast.Stmt]string{}, labels: map[string]*labelInfo{}}
}

// landing returns the landing block for panics raised after k deferred
// calls have been registered (created empty; filled by finishLandings).
func (b *builder) landing(k int) BlockID {
	if l, ok := b.landings[k]; ok {
		return l.ID
	}
	save := b.inLanding
	b.inLanding = true
	l := b.newBlock()
	b.inLanding = save
	b.landings[k] = l
	return l.ID
}

// setUnwind gives the current block the unwind target of the statements
// about to be emitted, starting a new block when it changes.
func (b *builder) setUnwind() {
	if b.inLanding {
		return
	}
	want := b.landing(len(b.lowered))
	if b.cur.Unwind == want {
		return
	}
	if b.cur.Unwind >= 0 {
		next := b.newBlock()
		b.cur.Term = &Goto{Target: next.ID}
		b.cur = next
	}
	b.cur.Unwind = want
}

// finishLandings fills the landing blocks: run the registered deferred
// calls (each guarded by its flag), destroy every owned local (moved,
// destroyed and uninitialized locals are all-zero, for which destruction
// is a no-op) and resume unwinding in the caller.
func (b *builder) finishLandings(pos token.Pos) {
	ks := make([]int, 0, len(b.landings))
	for k := range b.landings {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	b.inLanding = true
	for _, k := range ks {
		b.cur = b.landings[k]
		b.runDefers(pos, b.lowered[:k], true)
		b.storeNamed(pos) // returned if a deferred call recovered
		// Borrowing values with a destructor (borrowing structs with Drop,
		// sync.WaitGroups) go first: their destruction reads the data they
		// borrow, which the other locals may own.
		for _, first := range []bool{true, false} {
			for id := len(b.fn.Locals) - 1; id >= 0; id-- {
				t := b.fn.Locals[id].Type
				// the result is returned after a recovery (Resume)
				if LocalID(id) != b.fn.Ret && types.NeedsDrop(t) && (types.Borrows(t) && types.HasUserDrop(t)) == first {
					b.emit(&Drop{Place: Place{Local: LocalID(id)}, P: pos})
				}
				if !first && LocalID(id) != b.fn.Ret && types.Under(t).Kind == types.Fn {
					b.emit(&FnRelease{Local: LocalID(id), P: pos})
				}
			}
		}
		b.terminate(&Resume{P: pos})
	}
	b.inLanding = false
}

// inferCaptureModes gives each capture parameter of a borrowing closure
// the weakest reference type its uses allow: mut[T] if the body writes,
// mutably borrows, takes from, calls or moves the variable, else ref[T].
func inferCaptureModes(fn *Func) {
	mut := captureWrites(fn)
	for _, id := range fn.Captures {
		if !mut[id] {
			l := fn.Locals[id]
			l.Type = types.NewRawRef(l.Type.Elem, false)
		}
	}
	// self-calls pass the capture parameters with their final types
	for _, bl := range fn.Blocks {
		for _, s := range bl.Stmts {
			var rv Rvalue
			switch s := s.(type) {
			case *Assign:
				rv = s.Src
			case *Eval:
				rv = s.Src
			}
			if c, ok := rv.(*Call); ok {
				for i := 0; i < c.Self; i++ {
					c.Args[i].Type = fn.Locals[c.Args[i].Place.Local].Type
				}
			}
		}
	}
}

// captureWrites reports the locals of fn that its body writes, mutably
// borrows, takes from, calls exclusively or moves (for the capture
// parameters: those a borrowing closure captures mutably, and those that
// keep an owning closure from being thread-safe, 0078 decision 3).
func captureWrites(fn *Func) map[LocalID]bool {
	mut := map[LocalID]bool{}
	mark := func(p Place) { mut[p.Local] = true }
	op := func(o Operand) {
		if o.Kind == OpMove {
			mark(o.Place)
		}
	}
	for _, bl := range fn.Blocks {
		for _, s := range bl.Stmts {
			var rv Rvalue
			switch s := s.(type) {
			case *Assign:
				mark(s.Dst)
				rv = s.Src
			case *Eval:
				rv = s.Src
			case *AppendInPlace:
				mark(s.Place)
				for _, e := range s.Elems {
					op(e)
				}
			case *Swap:
				mark(s.A)
				mark(s.B)
			case *MapInsert:
				mark(s.Map)
				op(s.Key)
				op(s.Val)
			case *MapDelete:
				mark(s.Map)
			}
			switch r := rv.(type) {
			case *Ref:
				if r.Mut {
					mark(r.Place)
				}
			case *SliceRef:
				if r.Mut {
					mark(r.Place)
				}
			case *Take:
				mark(r.Place)
			case *MapRef:
				if r.Mut {
					mark(r.Map)
				}
				op(r.Key)
			case *MapEntry:
				if r.Mut {
					mark(r.Map)
				}
			case *FnBorrow:
				if !r.Shared {
					mark(r.Place)
				}
			case *CallValue:
				if !r.Shared {
					mark(r.Callee) // calling a closure may update its captures
				}
				for _, a := range r.Args {
					op(a)
				}
			case *CallIface:
				if r.Mut {
					mark(r.Recv)
				}
				for _, a := range r.Args {
					op(a)
				}
			case *MakeClosure:
				for i, p := range r.Places {
					if r.Mut[i] {
						mark(p)
					}
				}
				for _, o := range r.Ops {
					op(o)
				}
			case *Use:
				op(r.Op)
			case *Call:
				for _, a := range r.Args {
					op(a)
				}
			case *Builtin:
				for _, a := range r.Args {
					op(a)
				}
			case *Aggregate:
				for _, a := range r.Ops {
					op(a)
				}
			case *BinOp:
				op(r.X)
				op(r.Y)
			case *UnOp:
				op(r.X)
			}
		}
	}
	return mut
}

// liftLit lowers a function literal to its own IR function (once).
func (b *builder) liftLit(lit *types.Func) *Func {
	if fn, ok := b.prog.lits[lit]; ok {
		return fn
	}
	fn := buildFunc(b.prog, b.info, lit)
	b.prog.lits[lit] = fn
	b.prog.Funcs = append(b.prog.Funcs, fn)
	return fn
}

// makeClosure lowers a function literal expression to a closure value.
func (b *builder) makeClosure(e *ast.FuncLit, owned bool, t *types.Type) *MakeClosure {
	lit := b.info.Lits[e]
	fn := b.liftLit(lit)
	mc := &MakeClosure{Fn: fn, Owned: owned, Type: t, Pos: e.Pos(), Sync: b.info.SyncConvs[e]}
	var writes map[LocalID]bool
	if owned && mc.Sync {
		writes = captureWrites(fn) // a thread-safe owning closure (0078 decision 3)
	}
	for i, v := range lit.Captures {
		p := b.varPlaceOf(v)
		if owned {
			mc.Ops = append(mc.Ops, placeOp(p, v.Type))
			if mc.Sync {
				mc.Mut = append(mc.Mut, writes[fn.Captures[i]])
			}
			continue
		}
		mc.Places = append(mc.Places, p)
		mc.Mut = append(mc.Mut, fn.Locals[fn.Captures[i]].Type.Kind == types.MutRef)
	}
	return mc
}

// ---- infrastructure ----

func (b *builder) newBlock() *Block {
	bl := &Block{ID: BlockID(len(b.fn.Blocks)), Unwind: -1, Landing: b.inLanding}
	b.fn.Blocks = append(b.fn.Blocks, bl)
	return bl
}

func (b *builder) newLocalNoScope(name string, t *types.Type, pos token.Pos, kind LocalKind) LocalID {
	id := LocalID(len(b.fn.Locals))
	b.fn.Locals = append(b.fn.Locals, &Local{ID: id, Name: name, Type: t, Pos: pos, Kind: kind})
	return id
}

func (b *builder) newLocal(name string, t *types.Type, pos token.Pos, kind LocalKind) LocalID {
	id := b.newLocalNoScope(name, t, pos, kind)
	sc := b.scopes[len(b.scopes)-1]
	sc.locals = append(sc.locals, id)
	return id
}

func (b *builder) temp(t *types.Type, pos token.Pos) LocalID {
	id := b.newLocalNoScope("", t, pos, LocalTemp)
	if len(b.temps) > 0 {
		ts := b.temps[len(b.temps)-1]
		ts.locals = append(ts.locals, id)
	} else {
		sc := b.scopes[len(b.scopes)-1]
		sc.locals = append(sc.locals, id)
	}
	return id
}

func (b *builder) ensureBlock() {
	if b.cur == nil {
		b.cur = b.newBlock() // unreachable code
	}
}

func (b *builder) emit(s Stmt) {
	b.ensureBlock()
	b.setUnwind()
	b.cur.Stmts = append(b.cur.Stmts, s)
}

func (b *builder) terminate(t Terminator) {
	b.ensureBlock()
	switch t.(type) {
	case *Panic, *If:
		b.setUnwind()
	}
	b.cur.Term = t
	b.cur = nil
}

func (b *builder) gotoBlock(target *Block) {
	if b.cur != nil {
		b.terminate(&Goto{Target: target.ID})
	}
}

func (b *builder) assign(dst Place, rv Rvalue, init bool, pos token.Pos) {
	if init {
		b.bindFunc(dst, rv)
	}
	b.emit(&Assign{Dst: dst, Src: rv, Init: init, P: pos})
}

func (b *builder) pushScope() { b.scopes = append(b.scopes, &scope{}) }

// popScope emits cleanup for the innermost scope and removes it.
func (b *builder) popScope(pos token.Pos) {
	sc := b.scopes[len(b.scopes)-1]
	if b.cur != nil {
		b.cleanup(sc, pos)
	}
	b.scopes = b.scopes[:len(b.scopes)-1]
}

func (b *builder) cleanup(sc *scope, pos token.Pos) { b.cleanupLocals(sc.locals, pos) }

// cleanupLocals destroys locals in reverse order.
func (b *builder) cleanupLocals(locals []LocalID, pos token.Pos) {
	for i := len(locals) - 1; i >= 0; i-- {
		id := locals[i]
		if types.NeedsDrop(b.fn.Locals[id].Type) {
			b.emit(&Drop{Place: Place{Local: id}, P: pos})
		}
		b.emit(&StorageDead{Local: id, P: pos})
	}
}

// withTemps runs f with a fresh temporary scope and destroys the temporaries
// afterwards (end of full expression / statement).
func (b *builder) withTemps(pos token.Pos, f func()) {
	if b.extend && len(b.temps) == 0 {
		b.extend = false
		f()
		return
	}
	ts := &scope{}
	b.temps = append(b.temps, ts)
	f()
	b.temps = b.temps[:len(b.temps)-1]
	if b.cur != nil {
		b.cleanup(ts, pos)
	}
}

// cleanupTemps destroys all live temporaries (used before return/break).
func (b *builder) cleanupTemps(pos token.Pos) {
	for i := len(b.temps) - 1; i >= 0; i-- {
		b.cleanup(b.temps[i], pos)
	}
}

// exit runs deferred calls, destroys all locals and returns.
func (b *builder) exit(pos token.Pos) {
	b.cleanupTemps(pos)
	b.runDefers(pos, b.lowered, false)
	b.storeNamed(pos)
	for i := len(b.scopes) - 1; i >= 0; i-- {
		b.cleanup(b.scopes[i], pos)
	}
	b.terminate(&Return{P: pos})
}

func (b *builder) tv(e ast.Expr) types.TV { return b.info.Types[e] }

func (b *builder) typeOf(e ast.Expr) *types.Type { return b.info.Types[e].Type }

func constOp(v constant.Value, t *types.Type) Operand {
	return Operand{Kind: OpConst, Const: v, Type: t}
}

func zeroOp(t *types.Type) Operand { return Operand{Kind: OpConst, Type: t} }

func placeOp(p Place, t *types.Type) Operand {
	if types.IsCopy(t) {
		return Operand{Kind: OpCopy, Place: p, Type: t}
	}
	return Operand{Kind: OpMove, Place: p, Type: t}
}

// varPlace returns the place of a variable: its local, or *param for a
// variable captured by the closure being lowered.
func (b *builder) varPlace(id *ast.Ident) Place {
	return b.varPlaceOf(b.info.ObjectOf(id).(*types.Var))
}

func (b *builder) varPlaceOf(v *types.Var) Place {
	if v.Global {
		// a registration function writes its registries
		// (docs/design/0059-package-init-order.md decision 4)
		return b.globalPlace(v, v.Registry && b.fn.Src != nil && b.fn.Src.RegistersVar(v), token.NoPos)
	}
	p := Place{Local: b.vars[v]}
	if b.capt[v] {
		p = p.WithProj(Proj{Kind: ProjDeref})
	}
	return p
}

// ---- statements ----

func (b *builder) stmtList(list []ast.Stmt) {
	for _, s := range list {
		b.stmt(s)
	}
}

func (b *builder) block(list []ast.Stmt, end token.Pos) {
	b.pushScope()
	b.stmtList(list)
	b.popScope(end)
}

func (b *builder) stmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.BlockStmt:
		b.block(s.List, s.Rbrace)
	case *ast.EmptyStmt:
	case *ast.ExprStmt:
		call, isCall := types.Unparen(s.X).(*ast.CallExpr)
		if !isCall {
			// <-ch: the received value is destroyed with the statement
			b.withTemps(s.End(), func() {
				u := types.Unparen(s.X).(*ast.UnaryExpr)
				t := b.typeOf(u)
				tmp := b.temp(t, u.Pos())
				b.assign(Place{Local: tmp}, b.recvRvalue(u), true, u.Pos())
			})
			return
		}
		if ci := b.info.Calls[call]; ci != nil && ci.Kind == types.CallWG {
			b.wgStmt(call, ci)
			return
		}
		if ci := b.info.Calls[call]; ci != nil && ci.Kind == types.CallBuiltin && ci.Name == "delete" {
			b.withTemps(s.End(), func() { b.deleteStmt(call) })
			return
		}
		if ci := b.info.Calls[call]; ci != nil && ci.Kind == types.CallBuiltin && ci.Name == "panic" {
			// temporaries are destroyed by the landing block
			b.withTemps(s.End(), func() {
				var msg Operand
				if types.IsIface(b.typeOf(call.Args[0])) {
					msg = b.expr(call.Args[0]) // the owned value moves into the panic
				} else {
					msg = b.exprRead(call.Args[0])
				}
				b.terminate(&Panic{Msg: msg, P: call.Pos()})
			})
			return
		}
		b.withTemps(s.End(), func() {
			rv := b.call(call)
			t := b.typeOf(call)
			if t.Kind == types.Tuple && len(t.Elems) == 0 {
				b.emit(&Eval{Src: rv, P: call.Pos()})
			} else {
				tmp := b.temp(t, call.Pos())
				b.assign(Place{Local: tmp}, rv, true, call.Pos())
			}
		})
	case *ast.DeclStmt:
		gd := s.Decl.(*ast.GenDecl)
		if gd.Tok != token.VAR {
			return // constants are folded by the checker
		}
		for _, sp := range gd.Specs {
			vs := sp.(*ast.ValueSpec)
			b.withTemps(vs.End(), func() { b.varSpec(vs) })
		}
	case *ast.AssignStmt:
		b.withTemps(s.End(), func() { b.assignStmt(s) })
	case *ast.IncDecStmt:
		b.withTemps(s.End(), func() {
			p := b.placeM(s.X, pmInsert)
			t := b.typeOf(s.X)
			op := token.ADD
			if s.Tok == token.DEC {
				op = token.SUB
			}
			one := constant.MakeInt64(1)
			if types.IsFloat(t) {
				one = constant.MakeFloat64(1)
			} else if types.IsComplex(t) {
				one = constant.ToComplex(one)
			}
			b.assign(p, &BinOp{Op: op, X: placeOp(p, t), Y: constOp(one, t), Type: t}, false, s.Pos())
		})
	case *ast.ReturnStmt:
		b.returnStmt(s)
	case *ast.IfStmt:
		b.ifStmt(s)
	case *ast.ForStmt:
		b.forStmt(s)
	case *ast.RangeStmt:
		b.rangeStmt(s)
	case *ast.SwitchStmt:
		b.switchStmt(s)
	case *ast.BranchStmt:
		b.branch(s)
	case *ast.LabeledStmt:
		b.labeledStmt(s)
	case *ast.DeferStmt:
		b.deferStmt(s)
	case *ast.TypeSwitchStmt:
		b.typeSwitch(s)
	case *ast.GoStmt:
		b.goStmt(s)
	case *ast.SendStmt:
		b.sendStmt(s)
	case *ast.SelectStmt:
		b.selectStmt(s)
	}
}

func (b *builder) varSpec(vs *ast.ValueSpec) {
	var declT *types.Type
	if len(vs.Values) == 0 {
		for _, n := range vs.Names {
			v := b.info.Defs[n].(*types.Var)
			id := b.newLocal(n.Name, v.Type, n.Pos(), LocalUser)
			b.vars[v] = id
			if types.Zeroable(v.Type) {
				b.assign(Place{Local: id}, &Use{Op: zeroOp(v.Type)}, true, n.Pos())
			}
		}
		return
	}
	_ = declT
	if len(vs.Values) == 1 && len(vs.Names) > 1 {
		b.tupleDefine(vs.Names, vs.Values[0], true)
		return
	}
	ops := b.multiRHS(vs.Values, func(i int) *types.Type { return b.info.Defs[vs.Names[i]].(*types.Var).Type })
	for i, n := range vs.Names {
		v := b.info.Defs[n].(*types.Var)
		if n.Name == "_" {
			b.discard(ops[i], n.Pos())
			continue
		}
		id := b.newLocal(n.Name, v.Type, n.Pos(), LocalUser)
		b.vars[v] = id
		b.assignOperandOrExpr(Place{Local: id}, ops[i], vs.Values[i], v.Type, true)
	}
}

// pending is either an already evaluated operand or an expression to be
// evaluated directly into its destination (single assignment).
type pending struct {
	op   Operand
	ok   bool
	expr ast.Expr
}

// multiRHS evaluates right-hand sides. With a single RHS the expression is
// returned unevaluated so it can be lowered directly into the destination;
// with several, they are evaluated into temporaries first (Go's two-phase
// assignment semantics).
func (b *builder) multiRHS(rhs []ast.Expr, target func(i int) *types.Type) []pending {
	out := make([]pending, len(rhs))
	if len(rhs) == 1 {
		out[0] = pending{expr: rhs[0]}
		return out
	}
	for i, r := range rhs {
		op := b.exprTo(r, target(i))
		if op.Kind == OpCopy || op.Kind == OpMove {
			// materialize, so later assignments cannot affect it
			if b.fn.Locals[op.Place.Local].Kind != LocalTemp || !op.Place.IsLocal() {
				t := b.temp(op.Type, r.Pos())
				b.assign(Place{Local: t}, &Use{Op: op}, true, r.Pos())
				op = placeOp(Place{Local: t}, op.Type)
			}
		}
		out[i] = pending{op: op, ok: true}
	}
	return out
}

func (b *builder) assignOperandOrExpr(dst Place, p pending, e ast.Expr, t *types.Type, init bool) {
	if p.ok {
		b.assign(dst, &Use{Op: p.op}, init, e.Pos())
		return
	}
	b.assignExpr(dst, e, t, init)
}

// assignExpr lowers e directly into dst (avoiding a temporary for calls).
func (b *builder) assignExpr(dst Place, e ast.Expr, t *types.Type, init bool) {
	tv := b.tv(e)
	needCoerce := t != nil && !types.Identical(t, tv.Type) && !types.IsUntyped(tv.Type) && tv.Type.Kind != types.Invalid
	if tv.Mode == types.Value && !needCoerce && !b.isNil(e) {
		if bin, ok := types.Unparen(e).(*ast.BinaryExpr); !ok || (bin.Op != token.LAND && bin.Op != token.LOR) {
			rv := b.rvalue(e)
			b.assign(dst, rv, init, e.Pos())
			return
		}
	}
	op := b.exprTo(e, t)
	b.assign(dst, &Use{Op: op}, init, e.Pos())
}

// discard implements `_ = e`: e is evaluated but places are not moved.
func (b *builder) discard(p pending, pos token.Pos) {
	if !p.ok {
		// The read must appear in the IR so it is checked like any use.
		// Value temporaries are destroyed with the statement.
		op := b.exprRead(p.expr)
		if op.Kind != OpConst {
			b.emit(&Eval{Src: &Use{Op: op}, P: p.expr.Pos()})
		}
		return
	}
	op := p.op
	if op.Kind == OpMove || (op.Kind == OpConst && types.NeedsDrop(op.Type)) {
		t := b.temp(op.Type, pos)
		b.assign(Place{Local: t}, &Use{Op: op}, true, pos)
	}
}

func (b *builder) tupleDefine(lhs []*ast.Ident, rhs ast.Expr, isVar bool) {
	ta, isAssert := types.Unparen(rhs).(*ast.TypeAssertExpr)
	isAssert = isAssert && b.info.Asserts[ta] != nil && b.info.Asserts[ta].CommaOk
	if isAssert || b.isCommaOkMap(rhs) {
		lower := func(store func(i int, rv Rvalue, pos token.Pos)) {
			if isAssert {
				b.commaOk(ta, store)
			} else {
				b.commaOkMap(rhs, store)
			}
		}
		lower(func(i int, rv Rvalue, pos token.Pos) {
			n := lhs[i]
			if n.Name == "_" {
				return
			}
			if v, ok := b.info.Defs[n].(*types.Var); ok {
				id := b.newLocal(n.Name, v.Type, n.Pos(), LocalUser)
				b.vars[v] = id
				b.assign(Place{Local: id}, rv, true, n.Pos())
			} else {
				b.assign(b.varPlace(n), rv, false, n.Pos())
			}
		})
		return
	}
	tt := b.typeOf(rhs)
	if rt := b.commaRecvType(rhs); rt != nil {
		tt = rt
	}
	tmp := b.temp(tt, rhs.Pos())
	b.assign(Place{Local: tmp}, b.rvalue(rhs), true, rhs.Pos())
	for i, n := range lhs {
		src := Place{Local: tmp}.WithProj(Proj{Kind: ProjField, Field: i})
		if n.Name == "_" {
			continue // remains in the temporary and is destroyed with it
		}
		var dst Place
		init := true
		if v, ok := b.info.Defs[n].(*types.Var); ok {
			id := b.newLocal(n.Name, v.Type, n.Pos(), LocalUser)
			b.vars[v] = id
			dst = Place{Local: id}
		} else {
			dst = b.varPlace(n)
			init = false
		}
		b.assign(dst, &Use{Op: placeOp(src, tt.Elems[i])}, init, n.Pos())
	}
}

func (b *builder) assignStmt(s *ast.AssignStmt) {
	switch s.Tok {
	case token.DEFINE:
		var ids []*ast.Ident
		for _, l := range s.Lhs {
			ids = append(ids, l.(*ast.Ident))
		}
		if len(s.Rhs) == 1 && len(s.Lhs) > 1 {
			b.tupleDefine(ids, s.Rhs[0], false)
			return
		}
		target := func(i int) *types.Type {
			if ids[i].Name == "_" {
				return nil
			}
			return b.info.ObjectOf(ids[i]).(*types.Var).Type
		}
		ops := b.multiRHS(s.Rhs, target)
		for i, id := range ids {
			if id.Name == "_" {
				b.discard(ops[i], id.Pos())
				continue
			}
			if v, ok := b.info.Defs[id].(*types.Var); ok {
				lid := b.newLocal(id.Name, v.Type, id.Pos(), LocalUser)
				b.vars[v] = lid
				b.assignOperandOrExpr(Place{Local: lid}, ops[i], s.Rhs[i], v.Type, true)
			} else {
				v := b.info.Uses[id].(*types.Var)
				b.assignOperandOrExpr(b.varPlaceOf(v), ops[i], s.Rhs[i], v.Type, false)
			}
		}
	case token.ASSIGN:
		store := func(i int, rv Rvalue, pos token.Pos) {
			if id, ok := s.Lhs[i].(*ast.Ident); ok && id.Name == "_" {
				return
			}
			b.store(s.Lhs[i], rv, s.Lhs[i].Pos())
		}
		if ta, ok := types.Unparen(s.Rhs[0]).(*ast.TypeAssertExpr); ok && len(s.Lhs) == 2 && b.info.Asserts[ta] != nil && b.info.Asserts[ta].CommaOk {
			b.commaOk(ta, store)
			return
		}
		if len(s.Lhs) == 2 && len(s.Rhs) == 1 && b.isCommaOkMap(s.Rhs[0]) {
			b.commaOkMap(s.Rhs[0], store)
			return
		}
		if len(s.Rhs) == 1 && len(s.Lhs) > 1 {
			tt := b.typeOf(s.Rhs[0])
			if rt := b.commaRecvType(s.Rhs[0]); rt != nil {
				tt = rt
			}
			tmp := b.temp(tt, s.Rhs[0].Pos())
			b.assign(Place{Local: tmp}, b.rvalue(s.Rhs[0]), true, s.Rhs[0].Pos())
			for i, l := range s.Lhs {
				if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
					continue
				}
				src := Place{Local: tmp}.WithProj(Proj{Kind: ProjField, Field: i})
				b.store(l, &Use{Op: placeOp(src, tt.Elems[i])}, l.Pos())
			}
			return
		}
		if len(s.Lhs) == 1 {
			l, r := s.Lhs[0], s.Rhs[0]
			if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
				b.discard(pending{expr: r}, r.Pos())
				return
			}
			if call, ok := types.Unparen(r).(*ast.CallExpr); ok {
				if ci := b.info.Calls[call]; ci != nil && ci.Kind == types.CallBuiltin && ci.Name == "append" && b.samePlace(l, call.Args[0]) {
					if call.Ellipsis.IsValid() {
						src, cl := b.spreadSource(call)
						dst := b.placeM(l, pmInsert)
						b.emit(&AppendInPlace{Place: dst, Elems: []Operand{src}, Spread: true, Clone: cl, P: s.Pos()})
						return
					}
					dst := b.placeM(l, pmInsert)
					elemT := types.Under(b.typeOf(l)).Elem
					var elems []Operand
					for _, a := range call.Args[1:] {
						elems = append(elems, b.exprTo(a, elemT))
					}
					b.emit(&AppendInPlace{Place: dst, Elems: elems, P: s.Pos()})
					return
				}
			}
			if call, ok := types.Unparen(r).(*ast.CallExpr); ok {
				if ci := b.info.Calls[call]; ci != nil && ci.Kind == types.CallBuiltin && (ci.Name == "slices.Delete" || ci.Name == "slices.Insert") {
					// s = slices.Delete(s, i, j) / slices.Insert(s, i,
					// v...): an in-place update of s (0072 decision 12)
					b.sliceInPlace(l, call, ci, s.Pos())
					return
				}
			}
			if se, ok := types.Unparen(r).(*ast.SliceExpr); ok && b.info.Resizes[se] {
				// s = s[:hi] on plain elements: resized in place up to
				// the capacity (0066 decision 1)
				b.resize(b.mutPlace(l), se, s.Pos())
				return
			}
			if b.info.MaybeReslices[s] {
				// s.f = s.f[lo:hi] on a maybe field: re-sliced in place,
				// keeping its state (0052 decision 4b)
				se := types.Unparen(r).(*ast.SliceExpr)
				dst := b.mutPlace(l)
				args := []Operand{{Kind: OpRead, Place: dst, Type: b.typeOf(l)}}
				lo := constOp(constant.MakeInt64(0), types.TInt)
				if se.Low != nil {
					lo = b.expr(se.Low)
				}
				args = append(args, lo)
				if se.High != nil {
					args = append(args, b.expr(se.High))
				}
				b.assign(dst, &Builtin{Name: "reslice", Args: args, Type: b.typeOf(l)}, false, s.Pos())
				return
			}
			if ix, mi := b.mapIndex(l); mi != nil {
				b.mapStore(ix, mi, func() Operand { return b.exprTo(r, mi.Map.Elem) }, s.Pos())
				return
			}
			dst := b.mutPlace(l)
			b.assignExpr(dst, r, b.typeOf(l), false)
			return
		}
		if b.isSwap(s) {
			// p, q = q, p: an in-place exchange for any type (0030
			// decision 1); the places are evaluated left to right
			pa := b.mutPlace(s.Lhs[0])
			pb := b.mutPlace(s.Lhs[1])
			b.emit(&Swap{A: pa, B: pb, P: s.Pos()})
			return
		}
		ops := b.multiRHS(s.Rhs, func(i int) *types.Type { return b.typeOf(s.Lhs[i]) })
		for i, l := range s.Lhs {
			if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
				b.discard(ops[i], l.Pos())
				continue
			}
			b.store(l, &Use{Op: ops[i].op}, l.Pos())
		}
	default:
		op := types.OpAssign(s.Tok)
		l, r := s.Lhs[0], s.Rhs[0]
		t := b.typeOf(l)
		dst := b.placeM(l, pmInsert)
		var x, y Operand
		if types.IsString(t) {
			x = Operand{Kind: OpRead, Place: dst, Type: t}
			y = b.exprRead(r)
		} else {
			x = placeOp(dst, t)
			y = b.expr(r)
		}
		b.assign(dst, &BinOp{Op: op, X: x, Y: y, Type: t}, false, s.Pos())
	}
}

// isSwap recognizes the swap idiom p, q = q, p: two places of one type,
// exactly the right-hand operands swapped; map entries are not places.
func (b *builder) isSwap(s *ast.AssignStmt) bool {
	if s.Tok != token.ASSIGN || len(s.Lhs) != 2 || len(s.Rhs) != 2 {
		return false
	}
	for _, l := range s.Lhs {
		if id, ok := types.Unparen(l).(*ast.Ident); ok && id.Name == "_" {
			return false
		}
		if _, mi := b.mapIndex(l); mi != nil {
			return false
		}
	}
	return types.Identical(b.typeOf(s.Lhs[0]), b.typeOf(s.Lhs[1])) &&
		b.samePlace(s.Lhs[0], s.Rhs[1]) && b.samePlace(s.Lhs[1], s.Rhs[0])
}

// samePlace reports whether two expressions denote the same place
// syntactically (used to recognise in-place append).
func (b *builder) samePlace(x, y ast.Expr) bool {
	x, y = types.Unparen(x), types.Unparen(y)
	x, y = b.unq(x), b.unq(y)
	switch x := x.(type) {
	case *ast.Ident:
		yi, ok := y.(*ast.Ident)
		return ok && b.info.ObjectOf(x) != nil && b.info.ObjectOf(x) == b.info.ObjectOf(yi)
	case *ast.SelectorExpr:
		ys, ok := y.(*ast.SelectorExpr)
		return ok && x.Sel.Name == ys.Sel.Name && b.samePlace(x.X, ys.X)
	case *ast.StarExpr:
		ys, ok := y.(*ast.StarExpr)
		return ok && b.samePlace(x.X, ys.X)
	case *ast.IndexExpr:
		ys, ok := y.(*ast.IndexExpr)
		if !ok || !b.samePlace(x.X, ys.X) {
			return false
		}
		return b.sameValue(x.Index, ys.Index)
	}
	return false
}

// sameValue reports whether two side-effect-free expressions syntactically
// denote the same value (constants, places, composite literals of them and
// arithmetic on them: s[j], s[j-1] = s[j-1], s[j] is the swap idiom).
func (b *builder) sameValue(x, y ast.Expr) bool {
	x, y = types.Unparen(x), types.Unparen(y)
	xt, yt := b.tv(x), b.tv(y)
	if xt.Mode == types.Constant || yt.Mode == types.Constant {
		return xt.Mode == yt.Mode && constant.Compare(xt.Val, token.EQL, yt.Val)
	}
	switch x := x.(type) {
	case *ast.CompositeLit:
		yc, ok := y.(*ast.CompositeLit)
		if !ok || !types.Identical(xt.Type, yt.Type) || len(x.Elts) != len(yc.Elts) {
			return false
		}
		for i := range x.Elts {
			if !b.sameValue(x.Elts[i], yc.Elts[i]) {
				return false
			}
		}
		return true
	case *ast.BinaryExpr:
		yb, ok := y.(*ast.BinaryExpr)
		return ok && x.Op == yb.Op && b.sameValue(x.X, yb.X) && b.sameValue(x.Y, yb.Y)
	case *ast.UnaryExpr:
		yu, ok := y.(*ast.UnaryExpr)
		switch x.Op {
		case token.SUB, token.ADD, token.XOR, token.NOT:
			return ok && x.Op == yu.Op && b.sameValue(x.X, yu.X)
		}
		return false
	case *ast.KeyValueExpr:
		ykv, ok := y.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		if id, ok := x.Key.(*ast.Ident); ok && b.info.ObjectOf(id) == nil {
			yid, ok := ykv.Key.(*ast.Ident)
			return ok && yid.Name == id.Name && b.sameValue(x.Value, ykv.Value) // field name
		}
		return b.sameValue(x.Key, ykv.Key) && b.sameValue(x.Value, ykv.Value)
	}
	return b.samePlace(x, y)
}

func (b *builder) returnStmt(s *ast.ReturnStmt) {
	b.withTemps(s.Pos(), func() {
		if b.fn.Ret < 0 || len(s.Results) == 0 {
			return
		}
		ret := Place{Local: b.fn.Ret}
		if b.named != nil {
			// return x, y: evaluate the results, then assign the named
			// results (destroying their old values); the deferred calls
			// may still read and change them
			ret = Place{Local: b.temp(b.fn.RetType, s.Pos())}
			defer func() {
				if len(b.named) == 1 {
					b.assign(Place{Local: b.named[0]}, &Use{Op: placeOp(ret, b.fn.RetType)}, false, s.Pos())
					return
				}
				for i, id := range b.named {
					t := b.fn.Locals[id].Type
					b.assign(Place{Local: id}, &Use{Op: placeOp(ret.WithProj(Proj{Kind: ProjField, Field: i}), t)}, false, s.Pos())
				}
			}()
		}
		res := b.fn.Src.Results
		switch {
		case len(res) == 1:
			if fl, ok := types.Unparen(s.Results[0]).(*ast.FuncLit); ok && types.Under(res[0]).Kind == types.Fn {
				// a returned borrowing literal (an iterator): its
				// environment escapes the frame (0034 decision 1)
				mc := b.makeClosure(fl, false, res[0])
				mc.Escape = true
				mc.ByVal = escapeByVal(mc, b.info.Lits[fl])
				b.assign(ret, mc, true, s.Pos())
				break
			}
			if se, ok := types.Unparen(s.Results[0]).(*ast.SliceExpr); ok && b.info.Resizes[se] {
				// return s[:hi]: s resized in place, then moved (0066
				// decision 1)
				b.resize(b.mutPlace(se.X), se, s.Pos())
				b.assignExpr(ret, se.X, res[0], true)
				break
			}
			b.assignExpr(ret, s.Results[0], res[0], true)
		case len(s.Results) == 1:
			b.assign(ret, b.rvalue(s.Results[0]), true, s.Pos())
		default:
			var ops []Operand
			for i, r := range s.Results {
				ops = append(ops, b.exprTo(r, res[i]))
			}
			b.assign(ret, &Aggregate{Type: b.fn.RetType, Ops: ops}, true, s.Pos())
		}
	})
	b.exit(s.Pos())
}

// resize emits the in-place resize dst = dst[:hi] of an owned slice of
// elements that own nothing (0066 decision 1).
// sliceInPlace lowers s = slices.Delete(s, i, j) and s =
// slices.Insert(s, i, v...) (checker's sliceInPlace) as an in-place
// update of s: the bounds and values are evaluated first, in order.
func (b *builder) sliceInPlace(l ast.Expr, call *ast.CallExpr, ci *types.CallInfo, pos token.Pos) {
	dst := b.placeM(l, pmInsert)
	ins := &AppendInPlace{Place: dst, Op: "delete", P: pos}
	nidx := 2
	if ci.Name == "slices.Insert" {
		ins.Op, nidx = "insert", 1
	}
	for _, a := range call.Args[1 : 1+nidx] {
		ins.Elems = append(ins.Elems, b.exprTo(a, types.TInt))
	}
	for _, a := range call.Args[1+nidx:] {
		if call.Ellipsis.IsValid() {
			ins.Elems = append(ins.Elems, b.readDeref(a))
			ins.Spread = true
			continue
		}
		ins.Elems = append(ins.Elems, b.exprTo(a, ci.ElemTyp))
	}
	b.emit(ins)
}

func (b *builder) resize(dst Place, se *ast.SliceExpr, pos token.Pos) {
	t := b.fn.PlaceType(dst)
	args := []Operand{{Kind: OpRead, Place: dst, Type: t}}
	if se.High != nil {
		args = append(args, b.expr(se.High))
	}
	b.assign(dst, &Builtin{Name: "resize", Args: args, Type: t}, false, pos)
}

func (b *builder) cond(e ast.Expr) Operand {
	var op Operand
	b.withTemps(e.End(), func() {
		op = b.expr(e)
		if op.Kind != OpConst {
			// keep the condition in a temp that outlives the temp scope
			t := b.newLocalNoScope("", types.TBool, e.Pos(), LocalTemp)
			b.assign(Place{Local: t}, &Use{Op: op}, true, e.Pos())
			op = Operand{Kind: OpCopy, Place: Place{Local: t}, Type: types.TBool}
		}
	})
	return op
}

// initStmt lowers the init statement of if/switch; its temporaries live
// until the end of the whole statement.
func (b *builder) initStmt(s ast.Stmt) {
	b.extend = true
	b.stmt(s)
	b.extend = false
}

func (b *builder) ifStmt(s *ast.IfStmt) {
	b.pushScope()
	if s.Init != nil {
		b.initStmt(s.Init)
	}
	c := b.cond(s.Cond)
	thenB, join := b.newBlock(), b.newBlock()
	elseB := join
	if s.Else != nil {
		elseB = b.newBlock()
	}
	b.terminate(&If{Cond: c, Then: thenB.ID, Else: elseB.ID})
	b.cur = thenB
	b.stmt(s.Body)
	b.gotoBlock(join)
	if s.Else != nil {
		b.cur = elseB
		b.stmt(s.Else)
		b.gotoBlock(join)
	}
	b.cur = join
	b.popScope(s.End())
}

func (b *builder) forStmt(s *ast.ForStmt) {
	b.pushScope()
	if s.Init != nil {
		b.stmt(s.Init)
	}
	head, body, post, exit := b.newBlock(), b.newBlock(), b.newBlock(), b.newBlock()
	b.gotoBlock(head)
	b.cur = head
	if s.Cond != nil {
		c := b.cond(s.Cond)
		b.terminate(&If{Cond: c, Then: body.ID, Else: exit.ID})
	} else {
		b.gotoBlock(body)
	}
	b.cur = body
	b.pushLoop(s, &loopCtx{brk: exit.ID, cont: post.ID, depth: len(b.scopes)})
	b.stmt(s.Body)
	b.loops = b.loops[:len(b.loops)-1]
	b.gotoBlock(post)
	b.cur = post
	if s.Post != nil {
		b.stmt(s.Post)
	}
	b.gotoBlock(head)
	b.cur = exit
	b.popScope(s.End())
}

func (b *builder) rangeStmt(s *ast.RangeStmt) {
	if xt := b.typeOf(s.X); types.IsMap(xt) || xt.Kind == types.MutRef && types.IsMap(xt.Elem) {
		b.rangeMap(s)
		return
	}
	if xt := b.typeOf(s.X); types.IsChan(xt) || (xt.Kind == types.Ref || xt.Kind == types.MutRef) && types.IsChan(xt.Elem) {
		b.rangeChan(s)
		return
	}
	b.pushScope()
	xt := b.typeOf(s.X)
	u := types.Under(xt)
	pos := s.X.Pos()
	isIdent := func(e ast.Expr) bool {
		if e == nil {
			return false
		}
		id, ok := e.(*ast.Ident)
		return !ok || id.Name != "_"
	}
	var bound Operand // loop bound (int)
	var coll Place    // place of the collection, via a shared borrow
	var haveColl bool
	var elemT *types.Type
	idx := b.newLocal("", types.TInt, pos, LocalTemp)
	idxT := types.TInt
	if types.IsInteger(u) {
		idxT = xt
		b.fn.Locals[idx].Type = xt
	}
	b.withTemps(pos, func() {
		switch {
		case types.IsInteger(u):
			n := b.newLocal("", xt, pos, LocalTemp)
			b.assignExpr(Place{Local: n}, s.X, xt, true)
			bound = Operand{Kind: OpCopy, Place: Place{Local: n}, Type: xt}
		default:
			needBorrow := isIdent(s.Value) || types.IsString(u)
			if !needBorrow && (u.Kind == types.Slice || types.IsView(u) || types.IsMaybe(u)) {
				// index-only: evaluate len once, no borrow held
				n := b.newLocal("", types.TInt, pos, LocalTemp)
				b.assign(Place{Local: n}, &Builtin{Name: "len", Args: []Operand{b.exprRead(s.X)}, Type: types.TInt}, true, pos)
				bound = Operand{Kind: OpCopy, Place: Place{Local: n}, Type: types.TInt}
				return
			}
			if !needBorrow && u.Kind == types.Array {
				if op := b.exprRead(s.X); op.Kind != OpConst { // evaluate (and check) the operand
					b.emit(&Eval{Src: &Use{Op: op}, P: pos})
				}
				bound = constOp(constant.MakeInt64(u.Len), types.TInt)
				return
			}
			var src Place
			if b.tv(s.X).Mode == types.Variable {
				src = b.place(s.X)
			} else {
				t := b.newLocal("", xt, pos, LocalTemp)
				b.assignExpr(Place{Local: t}, s.X, xt, true)
				src = Place{Local: t}
			}
			if types.IsView(u) {
				// iterate through a shared reborrow of the view's target
				vt := types.NewView(u.Elem)
				r := b.newLocal("", vt, pos, LocalTemp)
				b.assign(Place{Local: r}, &SliceRef{Place: src.WithProj(Proj{Kind: ProjDeref}), Pos: pos}, true, pos)
				coll = Place{Local: r}.WithProj(Proj{Kind: ProjDeref})
				xt = types.ViewTarget(vt)
			} else {
				r := b.newLocal("", types.NewRef(xt), pos, LocalTemp)
				b.assign(Place{Local: r}, &Ref{Place: src, Pos: pos}, true, pos)
				coll = Place{Local: r}.WithProj(Proj{Kind: ProjDeref})
			}
			haveColl = true
			n := b.newLocal("", types.TInt, pos, LocalTemp)
			b.assign(Place{Local: n}, &Builtin{Name: "len", Args: []Operand{{Kind: OpRead, Place: coll, Type: xt}}, Type: types.TInt}, true, pos)
			bound = Operand{Kind: OpCopy, Place: Place{Local: n}, Type: types.TInt}
			if types.IsString(u) {
				elemT = types.TInt32
			} else {
				elemT = u.Elem
			}
		}
	})
	b.assign(Place{Local: idx}, &Use{Op: constOp(constant.MakeInt64(0), idxT)}, true, pos)
	head, body, post, exit := b.newBlock(), b.newBlock(), b.newBlock(), b.newBlock()
	b.gotoBlock(head)
	b.cur = head
	c := b.newLocalNoScope("", types.TBool, pos, LocalTemp)
	idxOp := Operand{Kind: OpCopy, Place: Place{Local: idx}, Type: idxT}
	b.assign(Place{Local: c}, &BinOp{Op: token.LSS, X: idxOp, Y: bound, Type: types.TBool}, true, pos)
	b.terminate(&If{Cond: Operand{Kind: OpCopy, Place: Place{Local: c}, Type: types.TBool}, Then: body.ID, Else: exit.ID})
	// size of the current rune for string ranges (outlives the body scope:
	// it is read by the post statement)
	step := constOp(constant.MakeInt64(1), idxT)
	var sz LocalID
	if haveColl && types.IsString(u) {
		sz = b.newLocal("", types.TInt, pos, LocalTemp)
	}
	b.cur = body
	b.pushScope()
	if haveColl && types.IsString(u) {
		b.assign(Place{Local: sz}, &Builtin{Name: "runelen", Args: []Operand{{Kind: OpRead, Place: coll, Type: xt}, idxOp}, Type: types.TInt}, true, pos)
		step = Operand{Kind: OpCopy, Place: Place{Local: sz}, Type: types.TInt}
	}
	bindVar := func(e ast.Expr, rv func() Rvalue) {
		if !isIdent(e) {
			return
		}
		var dst Place
		init := true
		if s.Tok == token.DEFINE {
			id := e.(*ast.Ident)
			v := b.info.Defs[id].(*types.Var)
			lid := b.newLocal(id.Name, v.Type, id.Pos(), LocalUser)
			b.vars[v] = lid
			dst = Place{Local: lid}
		} else {
			dst = b.mutPlace(e)
			init = false
		}
		b.assign(dst, rv(), init, e.Pos())
	}
	bindVar(s.Key, func() Rvalue { return &Use{Op: idxOp} })
	if haveColl {
		bindVar(s.Value, func() Rvalue {
			if types.IsString(u) {
				return &Builtin{Name: "runeat", Args: []Operand{{Kind: OpRead, Place: coll, Type: xt}, idxOp}, Type: types.TInt32}
			}
			return &Use{Op: Operand{Kind: OpCopy, Place: coll.WithProj(Proj{Kind: ProjIndex, Index: idx}), Type: elemT}}
		})
	}
	b.pushLoop(s, &loopCtx{brk: exit.ID, cont: post.ID, depth: len(b.scopes) - 1})
	b.stmt(s.Body)
	b.loops = b.loops[:len(b.loops)-1]
	b.popScope(s.Body.Rbrace)
	b.gotoBlock(post)
	b.cur = post
	b.assign(Place{Local: idx}, &BinOp{Op: token.ADD, X: idxOp, Y: step, Type: idxT}, false, pos)
	b.gotoBlock(head)
	b.cur = exit
	b.popScope(s.End())
}

func (b *builder) switchStmt(s *ast.SwitchStmt) {
	b.pushScope()
	if s.Init != nil {
		b.initStmt(s.Init)
	}
	var tag Operand
	hasTag := s.Tag != nil
	if hasTag {
		tt := b.typeOf(s.Tag)
		tv := b.tv(s.Tag)
		switch {
		case tv.Mode == types.Constant:
			tag = constOp(tv.Val, tt)
		case tv.Mode == types.Variable && !types.IsCopy(tt):
			// hold a shared borrow of the tag for the comparisons
			b.withTemps(s.Tag.End(), func() {
				p := b.place(s.Tag)
				r := b.newLocal("", types.NewRef(tt), s.Tag.Pos(), LocalTemp)
				b.assign(Place{Local: r}, &Ref{Place: p, Pos: s.Tag.Pos()}, true, s.Tag.Pos())
				tag = Operand{Kind: OpRead, Place: Place{Local: r}.WithProj(Proj{Kind: ProjDeref}), Type: tt}
			})
		default:
			t := b.newLocal("", tt, s.Tag.Pos(), LocalTemp)
			b.withTemps(s.Tag.End(), func() { b.assignExpr(Place{Local: t}, s.Tag, tt, true) })
			kind := OpCopy
			if !types.IsCopy(tt) {
				kind = OpRead
			}
			tag = Operand{Kind: kind, Place: Place{Local: t}, Type: tt}
		}
	}
	end := b.newBlock()
	var defaultClause *ast.CaseClause
	var defaultBody *Block
	clauses := s.Body.List
	bodies := make([]*Block, len(clauses))
	for i := range clauses {
		bodies[i] = b.newBlock()
	}
	for i, cl := range clauses {
		cc := cl.(*ast.CaseClause)
		if cc.List == nil {
			defaultClause, defaultBody = cc, bodies[i]
			continue
		}
		for _, e := range cc.List {
			var c Operand
			if hasTag {
				b.withTemps(e.End(), func() {
					var y Operand
					if types.IsString(tag.Type) || types.IsAggregate(tag.Type) {
						y = b.exprRead(e)
					} else {
						y = b.expr(e)
					}
					t := b.newLocalNoScope("", types.TBool, e.Pos(), LocalTemp)
					b.assign(Place{Local: t}, &BinOp{Op: token.EQL, X: tag, Y: y, Type: types.TBool}, true, e.Pos())
					c = Operand{Kind: OpCopy, Place: Place{Local: t}, Type: types.TBool}
				})
			} else {
				c = b.cond(e)
			}
			next := b.newBlock()
			b.terminate(&If{Cond: c, Then: bodies[i].ID, Else: next.ID})
			b.cur = next
		}
	}
	_ = defaultClause
	if defaultBody != nil {
		b.gotoBlock(defaultBody)
	} else {
		b.gotoBlock(end)
	}
	b.pushLoop(s, &loopCtx{brk: end.ID, cont: -1, depth: len(b.scopes)})
	sw := b.loops[len(b.loops)-1]
	for i, cl := range clauses {
		cc := cl.(*ast.CaseClause)
		b.cur = bodies[i]
		if i+1 < len(clauses) {
			sw.fall = bodies[i+1].ID
		}
		b.block(cc.Body, cc.End())
		b.gotoBlock(end)
	}
	b.loops = b.loops[:len(b.loops)-1]
	b.cur = end
	b.popScope(s.End())
}

func (b *builder) pushLoop(s ast.Stmt, l *loopCtx) {
	l.label = b.labelOf[s]
	b.loops = append(b.loops, l)
}

func (b *builder) branch(s *ast.BranchStmt) {
	if s.Tok == token.GOTO {
		b.gotoStmt(s)
		return
	}
	var target *loopCtx
	var dest BlockID
	for i := len(b.loops) - 1; i >= 0; i-- {
		l := b.loops[i]
		if s.Label != nil && l.label != s.Label.Name {
			continue
		}
		if s.Tok == token.FALLTHROUGH {
			target, dest = l, l.fall
			break
		}
		if s.Tok == token.BREAK {
			target, dest = l, l.brk
			break
		}
		if l.cont >= 0 {
			target, dest = l, l.cont
			break
		}
	}
	if target == nil {
		return
	}
	for i := len(b.scopes) - 1; i >= target.depth; i-- {
		b.cleanup(b.scopes[i], s.Pos())
	}
	b.terminate(&Goto{Target: dest})
}

// ---- defer ----

func (b *builder) collectDefers(body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.DeferStmt:
			if b.info.LoopDefers[n] && b.dlist < 0 {
				b.dlist = b.newLocal("", types.TDeferList, n.Pos(), LocalDefer)
				b.assign(Place{Local: b.dlist}, &Use{Op: zeroOp(types.TDeferList)}, true, n.Pos())
			}
		}
		return true
	})
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.DeferStmt:
			ci := b.info.Calls[n.Call]
			rec := &deferRec{call: n.Call, ci: ci, pos: n.Pos(), flag: -1, fn: -1, tag: len(b.defers) + 1}
			if b.dlist < 0 {
				rec.flag = b.newLocal("", types.TBool, n.Pos(), LocalDefer)
				b.assign(Place{Local: rec.flag}, &Use{Op: constOp(constant.MakeBool(false), types.TBool)}, true, n.Pos())
			}
			add := func(t *types.Type) {
				rec.args = append(rec.args, b.newLocal("", t, n.Pos(), LocalDefer))
			}
			if _, lit := types.Unparen(n.Call.Fun).(*ast.FuncLit); ci.Kind == types.CallValue && !lit {
				rec.fn = b.newLocal("", b.typeOf(n.Call.Fun), n.Pos(), LocalDefer)
			}
			switch ci.Kind {
			case types.CallValue:
				for _, p := range ci.Sig.Params {
					add(p)
				}
			case types.CallFunc:
				for _, p := range ci.Func.Params {
					add(p.Type)
				}
			case types.CallMethod:
				add(ci.Func.Recv.Type)
				for _, p := range ci.Func.Params {
					add(p.Type)
				}
			case types.CallSync:
				// defer wg.Done() of a counting WaitGroup (0060): the
				// receiver is borrowed at the defer statement
				add(types.NewRef(types.TCountWG))
				if ci.Name == "Add" {
					add(types.TInt)
				}
			default: // fmt / print; a run-time format gets a slot like an operand
				args := b.info.CallArgs(n.Call)
				if ci.Name == "Printf" && !ci.DynFormat {
					args = args[1:]
				}
				// the results of g in defer fmt.Println(g()) are owned by
				// the record; other operands are borrowed
				owned := b.info.MultiArgs[n.Call] != nil
				for _, a := range args {
					tv := b.tv(a)
					switch {
					case tv.Mode == types.Constant:
						rec.args = append(rec.args, -1)
					case types.IsCopy(tv.Type) || owned:
						add(tv.Type)
					default:
						add(types.NewRef(tv.Type))
					}
				}
			}
			b.defers = append(b.defers, rec)
			b.deferM[n] = rec
		}
		return true
	})
}

func (b *builder) deferStmt(s *ast.DeferStmt) {
	rec := b.deferM[s]
	b.withTemps(s.End(), func() {
		if rec.fn >= 0 {
			// a function value is evaluated (moved) at the defer statement
			b.assign(Place{Local: rec.fn}, &Use{Op: b.expr(s.Call.Fun)}, false, s.Pos())
		}
		switch rec.ci.Kind {
		case types.CallValue:
			for i, a := range b.operands(s.Call) {
				b.assign(Place{Local: rec.args[i]}, &Use{Op: b.argTo(a, rec.ci.Sig.Params[i])}, false, s.Pos())
			}
		case types.CallFunc, types.CallMethod:
			ops := b.callArgs(s.Call, rec.ci)
			for i, op := range ops {
				b.assign(Place{Local: rec.args[i]}, &Use{Op: op}, false, s.Pos())
			}
		case types.CallSync:
			recv := b.derefAll(b.placeOrTemp(rec.ci.Recv))
			b.assign(Place{Local: rec.args[0]}, &Ref{Place: recv, Pos: s.Pos()}, false, s.Pos())
			if rec.ci.Name == "Add" {
				b.assign(Place{Local: rec.args[1]}, &Use{Op: b.exprTo(s.Call.Args[0], types.TInt)}, false, s.Pos())
			}
		default:
			args := b.operands(s.Call)
			if rec.ci.Name == "Printf" && !rec.ci.DynFormat {
				args = args[1:]
			}
			for i, a := range args {
				id := rec.args[i]
				if id < 0 {
					continue
				}
				lt := b.fn.Locals[id].Type
				if lt.Kind == types.Ref && !types.IsCopy(b.typeOf(a)) {
					p := b.placeOrTemp(a)
					b.assign(Place{Local: id}, &Ref{Place: p, Pos: a.Pos()}, false, a.Pos())
				} else {
					b.assign(Place{Local: id}, &Use{Op: b.expr(a)}, false, a.Pos())
				}
			}
		}
	})
	if b.dlist >= 0 {
		// move the values into a new record of the run-time list
		var ops []Operand
		for _, id := range rec.slots() {
			ops = append(ops, placeOp(Place{Local: id}, b.fn.Locals[id].Type))
		}
		b.emit(&DeferPush{List: b.dlist, Tag: rec.tag, Args: ops, P: s.Pos()})
	} else {
		b.assign(Place{Local: rec.flag}, &Use{Op: constOp(constant.MakeBool(true), types.TBool)}, false, s.Pos())
	}
	b.lowered = append(b.lowered, rec)
}

// slots returns the locals holding a deferred call's values: the function
// value, if any, then the non-constant arguments.
func (rec *deferRec) slots() []LocalID {
	var ids []LocalID
	if rec.fn >= 0 {
		ids = append(ids, rec.fn)
	}
	for _, id := range rec.args {
		if id >= 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// runDefers runs the registered deferred calls recs in reverse order, each
// only if its flag is set. Only deferred calls whose defer statement was
// already lowered can have run, so only those are considered (a deferred
// literal's captures may not exist before its defer statement).
func (b *builder) runDefers(pos token.Pos, recs []*deferRec, unwinding bool) {
	if b.dlist >= 0 {
		b.drainDefers(pos, unwinding)
		return
	}
	for i := len(recs) - 1; i >= 0; i-- {
		rec := recs[i]
		then, join := b.newBlock(), b.newBlock()
		b.terminate(&If{Cond: Operand{Kind: OpCopy, Place: Place{Local: rec.flag}, Type: types.TBool}, Then: then.ID, Else: join.ID})
		b.cur = then
		b.assign(Place{Local: rec.flag}, &Use{Op: constOp(constant.MakeBool(false), types.TBool)}, false, pos)
		b.deferCall(rec, pos, unwinding)
		b.gotoBlock(join)
		b.cur = join
	}
}

// deferCall emits the execution of one deferred call from its slots.
func (b *builder) deferCall(rec *deferRec, pos token.Pos, unwinding bool) {
	{
		b.emit(&DeferMark{Begin: true, Unwinding: unwinding, P: rec.pos})
		switch rec.ci.Kind {
		case types.CallFunc, types.CallMethod, types.CallValue:
			var ops []Operand
			for _, a := range rec.args {
				ops = append(ops, placeOp(Place{Local: a}, b.fn.Locals[a].Type))
			}
			var call Rvalue
			var rt *types.Type
			// temporaries of the call end with it (a drain loop runs the
			// same code again: their loans must not reach the next round)
			var dead []LocalID
			if rec.fn >= 0 {
				call = &CallValue{Callee: Place{Local: rec.fn}, Args: ops, Sig: rec.ci.Sig, Pos: rec.pos}
				rt = rec.ci.Sig.Elem
			} else if rec.ci.Kind == types.CallValue {
				// The deferred literal is created now, at exit, so it
				// borrows its captures only for the duration of the call.
				fl := types.Unparen(rec.call.Fun).(*ast.FuncLit)
				ft := b.typeOf(rec.call.Fun)
				c := b.newLocalNoScope("", ft, rec.pos, LocalTemp)
				mc := b.makeClosure(fl, false, ft)
				mc.Deferred = true
				b.assign(Place{Local: c}, mc, true, rec.pos)
				call = &CallValue{Callee: Place{Local: c}, Args: ops, Sig: rec.ci.Sig, Pos: rec.pos}
				rt = rec.ci.Sig.Elem
				dead = append(dead, c)
			} else {
				call = &Call{Func: rec.ci.Func, Args: ops}
				rt = rec.ci.Func.Result()
			}
			if rt.Kind == types.Tuple && len(rt.Elems) == 0 {
				b.emit(&Eval{Src: call, P: rec.pos})
			} else {
				t := b.newLocalNoScope("", rt, rec.pos, LocalTemp)
				b.assign(Place{Local: t}, call, true, rec.pos)
				if types.NeedsDrop(rt) {
					b.emit(&Drop{Place: Place{Local: t}, P: rec.pos})
				}
				dead = append(dead, t)
			}
			for _, d := range dead {
				b.emit(&StorageDead{Local: d, P: rec.pos})
			}
		case types.CallSync:
			// a counting WaitGroup's method (0060)
			wt := b.fn.Locals[rec.args[0]].Type.Elem
			args := []Operand{{Kind: OpRead, Place: Place{Local: rec.args[0]}.WithProj(Proj{Kind: ProjDeref}), Type: wt}}
			if len(rec.args) > 1 {
				args = append(args, Operand{Kind: OpCopy, Place: Place{Local: rec.args[1]}, Type: types.TInt})
			}
			b.emit(&Eval{Src: &Builtin{Name: "cwg." + rec.ci.Name, Args: args, Type: types.TVoid}, P: rec.pos})
		default:
			args := b.info.CallArgs(rec.call)
			f := &Fmt{Name: rec.ci.Name}
			dyn := rec.ci.Name == "Printf" && rec.ci.DynFormat
			var owned []LocalID // operands the record owns (defer fmt.Println(g()))
			if rec.ci.Name == "Printf" && !dyn {
				f.Format, _ = types.ParseFormat(constant.StringVal(b.tv(args[0]).Val))
				args = args[1:]
			}
			for i, a := range args {
				id := rec.args[i]
				if id < 0 {
					tv := b.tv(a)
					f.Args = append(f.Args, constOp(tv.Val, tv.Type))
					continue
				}
				lt := b.fn.Locals[id].Type
				if lt.Kind != types.Ref && !types.IsCopy(lt) {
					owned = append(owned, id)
				}
				switch {
				case dyn && i == 0:
					// the run-time format: a string (borrowed) or ref[string] slot
					p := Place{Local: id}
					for t := lt; t.Kind == types.Ref || t.Kind == types.MutRef; t = t.Elem {
						p = p.WithProj(Proj{Kind: ProjDeref})
					}
					f.FormatOp = &Operand{Kind: OpRead, Place: p, Type: types.TString}
				case lt.Kind == types.Ref && !types.IsCopy(b.typeOf(a)):
					f.Args = append(f.Args, Operand{Kind: OpRead, Place: Place{Local: id}.WithProj(Proj{Kind: ProjDeref}), Type: lt.Elem})
				case !types.IsCopy(lt):
					f.Args = append(f.Args, Operand{Kind: OpRead, Place: Place{Local: id}, Type: lt})
				default:
					f.Args = append(f.Args, Operand{Kind: OpCopy, Place: Place{Local: id}, Type: lt})
				}
			}
			b.emit(&Eval{Src: f, P: rec.pos})
			for i := len(owned) - 1; i >= 0; i-- { // like temporaries: last first
				if id := owned[i]; types.NeedsDrop(b.fn.Locals[id].Type) {
					b.emit(&Drop{Place: Place{Local: id}, P: rec.pos})
				}
			}
		}
		if rec.fn >= 0 && b.dlist >= 0 {
			// destroy the function value now: the next record of this
			// defer statement is popped into the same slot
			b.assign(Place{Local: rec.fn}, &Use{Op: zeroOp(b.fn.Locals[rec.fn].Type)}, false, rec.pos)
		}
		b.emit(&DeferMark{Unwinding: unwinding, P: rec.pos})
	}
}

// ---- interfaces ----

// commaOk lowers v, ok := x.(T): ok is a type test and v refers to the
// dynamic value, or to a static zero value of T when the test fails.
func (b *builder) commaOk(ta *ast.TypeAssertExpr, store func(i int, rv Rvalue, pos token.Pos)) {
	ai := b.info.Asserts[ta]
	p := b.ifacePlace(ta.X)
	ok := b.temp(types.TBool, ta.Pos())
	b.assign(Place{Local: ok}, &TypeTest{Op: Operand{Kind: OpRead, Place: p, Type: b.fn.PlaceType(p)}, Target: ai.Target}, true, ta.Pos())
	store(0, &Ref{Place: p, Pos: ta.Pos(), Conv: &RefConv{Kind: ConvAssert, Type: ai.Target, Iface: ai.Iface, Mode: AssertZero}}, ta.Pos())
	store(1, &Use{Op: Operand{Kind: OpCopy, Place: Place{Local: ok}, Type: types.TBool}}, ta.Pos())
}

// typeSwitch lowers a type switch to a chain of type tests on the subject;
// clause bindings borrow the dynamic value (or the interface itself).
func (b *builder) typeSwitch(s *ast.TypeSwitchStmt) {
	b.pushScope()
	if s.Init != nil {
		b.initStmt(s.Init)
	}
	info := b.info.Switches[s]
	var x ast.Expr
	switch a := s.Assign.(type) {
	case *ast.AssignStmt:
		x = a.Rhs[0].(*ast.TypeAssertExpr).X
	case *ast.ExprStmt:
		x = a.X.(*ast.TypeAssertExpr).X
	}
	pos := x.Pos()
	xt := b.typeOf(x)
	var subj Place
	switch {
	case types.IsIface(xt) && b.tv(x).Mode == types.Variable:
		r := b.newLocal("", types.NewRef(xt), pos, LocalTemp)
		b.assign(Place{Local: r}, &Ref{Place: b.place(x), Pos: pos}, true, pos)
		subj = Place{Local: r}.WithProj(Proj{Kind: ProjDeref})
	case types.IsIface(xt):
		t := b.newLocal("", xt, pos, LocalTemp)
		b.assignExpr(Place{Local: t}, x, xt, true)
		subj = Place{Local: t}
	default: // ref[I] / mut[I]
		r := b.newLocal("", xt, pos, LocalTemp)
		b.assign(Place{Local: r}, &Use{Op: b.argTo(x, xt)}, true, pos)
		subj = Place{Local: r}.WithProj(Proj{Kind: ProjDeref})
	}
	it := info.Iface
	read := Operand{Kind: OpRead, Place: subj, Type: it}
	end := b.newBlock()
	clauses := s.Body.List
	bodies := make([]*Block, len(clauses))
	for i := range clauses {
		bodies[i] = b.newBlock()
	}
	var defaultBody *Block
	slots := false // a case *any: only it matches a lent any variable
	for _, cs := range info.Cases {
		for _, t := range cs {
			slots = slots || t != nil && t.AnySlot
		}
	}
	for i, cl := range clauses {
		cc := cl.(*ast.CaseClause)
		if cc.List == nil {
			defaultBody = bodies[i]
			continue
		}
		for _, t := range info.Cases[i] {
			c := b.newLocalNoScope("", types.TBool, cc.Pos(), LocalTemp)
			if t == nil {
				b.assign(Place{Local: c}, &Builtin{Name: "isnil", Args: []Operand{read}, Type: types.TBool}, true, cc.Pos())
			} else {
				b.assign(Place{Local: c}, &TypeTest{Op: read, Target: t, Slots: slots}, true, cc.Pos())
			}
			next := b.newBlock()
			b.terminate(&If{Cond: Operand{Kind: OpCopy, Place: Place{Local: c}, Type: types.TBool}, Then: bodies[i].ID, Else: next.ID})
			b.cur = next
		}
	}
	if defaultBody != nil {
		b.gotoBlock(defaultBody)
	} else {
		b.gotoBlock(end)
	}
	b.pushLoop(s, &loopCtx{brk: end.ID, cont: -1, depth: len(b.scopes)})
	for i, cl := range clauses {
		cc := cl.(*ast.CaseClause)
		b.cur = bodies[i]
		b.pushScope()
		if v := info.Vars[i]; v != nil {
			id := b.newLocal(v.Name, v.Type, v.Pos, LocalUser)
			b.vars[v] = id
			conv := &RefConv{Kind: ConvIface, Type: it}
			if cs := info.Cases[i]; len(cs) == 1 && cs[0] != nil && !cs[0].AnySlot {
				conv = &RefConv{Kind: ConvAssert, Type: cs[0], Iface: it, Mode: AssertUnchecked, Slots: slots}
			}
			b.assign(Place{Local: id}, &Ref{Mut: info.Mut, Place: subj, Pos: v.Pos, Conv: conv}, true, v.Pos)
		}
		b.stmtList(cc.Body)
		b.popScope(cc.End())
		b.gotoBlock(end)
	}
	b.loops = b.loops[:len(b.loops)-1]
	b.cur = end
	b.popScope(s.End())
}

// ---- method values (docs/design/0006-method-values.md) ----

// methodValue lowers x.M / &x.M to a closure over the receiver place.
func (b *builder) methodValue(e *ast.SelectorExpr, mv *types.MethodVal, t *types.Type) *MakeClosure {
	pm := pmRead
	if mv.Mut || mv.Owned {
		pm = pmMut
	}
	p := b.derefAll(b.placeOrTempM(e.X, pm))
	rt := b.fn.PlaceType(p)
	fn := b.methodThunk(mv, rt, e.Pos())
	mc := &MakeClosure{Fn: fn, Owned: mv.Owned, Type: t, Pos: e.Pos()}
	if mv.Owned {
		mc.Ops = []Operand{placeOp(p, rt)}
	} else {
		mc.Places = []Place{p}
		mc.Mut = []bool{mv.Mut}
		if mv.Func != nil && types.IsNilable(mv.Func.Recv.Type) && endsDeref(p) {
			mc.NilOK = []bool{true} // a nil box's method value (0058 decision 2)
		}
	}
	return mc
}

// methodThunk returns the lifted function of a method value: its single
// capture is the receiver (a pointer to it; for borrowing interface method
// values, a copy of the borrowed {data, vt} pair).
func (b *builder) methodThunk(mv *types.MethodVal, rt *types.Type, pos token.Pos) *Func {
	kind := "fm"
	if mv.Owned {
		kind = "fmown"
	}
	name := mv.Name() + "-" + kind
	switch {
	case mv.Func != nil && mv.Func.Pkg != nil:
		name = mv.Func.Pkg.Prefix + name
	case mv.Iface != nil && mv.Iface.Kind == types.Named && mv.Iface.Name.Pkg != nil:
		name = mv.Iface.Name.Pkg.Prefix + name
	}
	if fn, ok := b.prog.thunks[name]; ok {
		return fn
	}
	sig := mv.Sig
	src := &types.Func{Name: name, Owned: mv.Owned, Pos: pos}
	for _, p := range sig.Params {
		src.Params = append(src.Params, &types.Var{Name: "_", Type: p})
	}
	if !(sig.Elem.Kind == types.Tuple && len(sig.Elem.Elems) == 0) {
		if sig.Elem.Kind == types.Tuple {
			src.Results = sig.Elem.Elems
		} else {
			src.Results = []*types.Type{sig.Elem}
		}
	}
	nb := newBuilder(b.prog, b.info)
	fn := &Func{Name: name, Src: src, Ret: -1, RetType: src.Result(), Pos: pos, End: pos}
	b.prog.thunks[name] = fn
	nb.fn = fn
	nb.cur = nb.newBlock()
	nb.pushScope()
	var ct *types.Type
	switch {
	case mv.Owned:
		ct = types.NewRawRef(rt, true) // &env->c0
	case types.IsIface(rt):
		ct = types.NewRef(rt) // the borrowed pair itself
		if mv.Mut {
			ct = types.NewMutRef(rt)
		}
	default:
		ct = types.NewRawRef(rt, mv.Mut)
	}
	capID := nb.newLocal("recv", ct, pos, LocalParam)
	fn.Locals[capID].Capture = true
	fn.Params = append(fn.Params, capID)
	fn.Captures = append(fn.Captures, capID)
	var args []Operand
	for _, p := range sig.Params {
		id := nb.newLocal("", p, pos, LocalParam)
		fn.Params = append(fn.Params, id)
		args = append(args, placeOp(Place{Local: id}, p))
	}
	if len(src.Results) > 0 {
		fn.Ret = nb.newLocalNoScope("", fn.RetType, pos, LocalReturn)
	}
	recv := Place{Local: capID}.WithProj(Proj{Kind: ProjDeref})
	var call Rvalue
	if mv.Func == nil {
		if types.Under(mv.Iface).Methods[mv.Index].CallSite {
			args = append(args, nb.siteArg(pos))
		}
		call = &CallIface{Recv: recv, Iface: mv.Iface, Index: mv.Index, Mut: mv.Mut, Args: args, Sig: sig, Pos: pos}
	} else {
		m := mv.Func
		var op Operand
		switch m.RecvKind {
		case types.RecvValue:
			op = Operand{Kind: OpCopy, Place: recv, Type: rt}
		default:
			r := nb.temp(m.Recv.Type, pos)
			nb.assign(Place{Local: r}, &Ref{Mut: m.RecvKind == types.RecvMut, Place: recv, Pos: pos, NilOK: types.IsNilable(m.Recv.Type)}, true, pos)
			op = placeOp(Place{Local: r}, m.Recv.Type)
		}
		args = append([]Operand{op}, args...)
		if m.CallSite {
			args = append(args, nb.siteArg(pos))
		}
		call = &Call{Func: m, Args: args}
	}
	if fn.Ret >= 0 {
		nb.assign(Place{Local: fn.Ret}, call, true, pos)
	} else {
		nb.emit(&Eval{Src: call, P: pos})
	}
	nb.exit(pos)
	nb.finishLandings(pos)
	b.prog.Funcs = append(b.prog.Funcs, fn)
	return fn
}

// storeNamed moves the named results into the result local (at exit,
// after the deferred calls ran).
func (b *builder) storeNamed(pos token.Pos) {
	if b.named == nil {
		return
	}
	ret := Place{Local: b.fn.Ret}
	if len(b.named) == 1 {
		t := b.fn.Locals[b.named[0]].Type
		b.assign(ret, &Use{Op: placeOp(Place{Local: b.named[0]}, t)}, true, pos)
		return
	}
	var ops []Operand
	for _, id := range b.named {
		ops = append(ops, placeOp(Place{Local: id}, b.fn.Locals[id].Type))
	}
	b.assign(ret, &Aggregate{Type: b.fn.RetType, Ops: ops}, true, pos)
}

// siteArg is the hidden call-site argument of a call at pos of a
// CallSite function: the caller's own call site when it is a CallSite
// function too, else a reference to the static string "file.go:line".
func (b *builder) siteArg(pos token.Pos) Operand {
	rt := types.NewRef(types.TString)
	if b.site > 0 {
		return Operand{Kind: OpCopy, Place: Place{Local: b.site - 1}, Type: rt}
	}
	r := b.temp(rt, pos)
	b.assign(Place{Local: r}, &ConstRef{Op: Operand{Kind: OpConst, Const: constant.MakeString(""), Type: types.TString}, Site: pos}, true, pos)
	return placeOp(Place{Local: r}, rt)
}
