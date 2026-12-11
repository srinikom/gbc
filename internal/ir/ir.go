// Package ir defines GBC's typed, control-flow-graph intermediate
// representation and the lowering from the checked AST.
//
// Invariants (checked by the borrow checker, relied on by codegen):
//   - Every function body is a list of basic blocks with explicit
//     terminators. Short-circuit operators, loops, switch and defer are
//     lowered to explicit control flow.
//   - Every memory access is expressed on a Place (local + projections), and
//     operands say whether they Copy, Move, or Read (non-consuming, shared
//     access) the place.
//   - Borrows are explicit Ref rvalues; method auto-borrows, mut->ref
//     coercions and implicit reborrows of mut arguments are already
//     materialized.
//   - Cleanup is explicit: Drop statements are emitted at every scope exit
//     (block end, break, continue, return) in reverse declaration order, and
//     StorageDead marks the end of a local's storage.
//   - Local and block IDs are dense and stable for a given input.
package ir

import (
	"fmt"
	"go/constant"
	"go/token"
	"strings"

	"gbc/internal/types"
)

type LocalID int
type BlockID int

type LocalKind int

const (
	LocalUser LocalKind = iota
	LocalParam
	LocalTemp
	LocalReturn
	LocalDefer // deferred-call argument or flag; guarded by a runtime flag
)

type Local struct {
	ID   LocalID
	Name string
	Type *types.Type
	Pos  token.Pos
	Kind LocalKind
	// Capture marks a closure parameter standing for a captured variable
	// (type ref[T]/mut[T]; uses of the variable are *param).
	Capture bool
	// Entry names the map entry (source text "m[k]") a MapRef temporary
	// points at, for diagnostics.
	Entry string
	// Slot names the any variable (source text "*d") a case *any slot
	// temporary points at, for diagnostics (0076 decision 1 (A)).
	Slot string
	// Global names the package-level variable a GlobalRef temporary
	// points at, for diagnostics; Registry: it is a //gbc:registry
	// (docs/design/0059-package-init-order.md).
	Global   string
	Registry bool
	// Named marks a named result (docs/design/0020-named-results.md).
	Named bool
	// Closure is the borrowing closure a user variable is bound to when
	// the variable is never assigned again (shared.go, 0032).
	Closure *MakeClosure
	// NoEnv: a user variable bound once to a named function (no
	// captures; safe to share between goroutines).
	NoEnv bool
}

// Display returns a user-facing name for diagnostics.
func (l *Local) Display() string {
	if l.Name != "" && l.Kind != LocalTemp {
		return l.Name
	}
	return "temporary value"
}

type ProjKind int

const (
	ProjField ProjKind = iota
	ProjDeref
	ProjIndex
)

type Proj struct {
	Kind  ProjKind
	Field int
	Index LocalID // ProjIndex: local holding the index
}

type Place struct {
	Local LocalID
	Proj  []Proj
}

func (p Place) WithProj(pr Proj) Place {
	np := make([]Proj, len(p.Proj), len(p.Proj)+1)
	copy(np, p.Proj)
	return Place{Local: p.Local, Proj: append(np, pr)}
}

func (p Place) IsLocal() bool { return len(p.Proj) == 0 }

type OpKind int

const (
	OpCopy  OpKind = iota // copy a Copy-type value
	OpMove                // move ownership out of the place
	OpRead                // non-consuming shared read (print, compare, concat, len)
	OpConst               // constant or zero value (Const == nil means zero)
)

type Operand struct {
	Kind  OpKind
	Place Place
	Const constant.Value
	Type  *types.Type
}

// ---- rvalues ----

type Rvalue interface{ isRvalue() }

type Use struct{ Op Operand }

type BinOp struct {
	Op   token.Token
	X, Y Operand
	Type *types.Type // result type
}

type UnOp struct {
	Op   token.Token
	X    Operand
	Type *types.Type
}

// Ref borrows a place (&x or mut(x)). With Conv, the borrow produces a
// borrowed interface (ref[I]/mut[I] of a concrete or interface place) or the
// result of a type assertion on an interface place (ref[T]/mut[T] of the
// dynamic value); the loan covers Place either way.
type Ref struct {
	Mut   bool
	Place Place
	Pos   token.Pos
	Conv  *RefConv
	// NilOK: the result is a nil-able reference (0058) and the last
	// projection of Place, a dereference, passes a nil pointer through
	// instead of panicking (&*p of a nil box or nil-able reference is
	// nil).
	NilOK bool
}

type RefConvKind int

const (
	ConvIface  RefConvKind = iota // borrow as interface Type
	ConvAssert                    // assert the dynamic value of an interface place is Type
	// ConvLendSlot lends an any variable itself as a mut[any] argument
	// (docs/design/0076-database-sql.md decision 1 (A)): the borrow's
	// dynamic type is any, its data the variable's address.
	ConvLendSlot
	// ConvSlotVar: the any variable a mut[any] marked AnySlot (a case
	// *any binding) borrows, as a raw pointer to the variable.
	ConvSlotVar
)

type AssertMode int

const (
	AssertPanic     AssertMode = iota // x.(T): panic on mismatch
	AssertZero                        // v, ok := x.(T): refer to a zero value on mismatch
	AssertUnchecked                   // type switch clause: already tested
)

type RefConv struct {
	Kind  RefConvKind
	Type  *types.Type // target interface (ConvIface) or asserted type (ConvAssert)
	Iface *types.Type // ConvAssert: static interface type of the place (messages)
	Mode  AssertMode
	// Plain: ConvAssert written x.(T), not x.(*T): a failure names T as
	// Go does (0072 decision 7j)
	Plain bool
	// Slots: ConvAssert binding a case of a type switch that has a case
	// *any (TypeTest.Slots)
	Slots bool
	// Value: an argument borrowed implicitly for a ...ref[any] parameter
	// (0032 decision 6): formatted like the value, not like a box.
	Value bool
}

// CallIface calls method Index of the interface value in Recv (an
// interface-typed place: an owned interface or *r of a borrowed one).
// Mutating methods are an exclusive use of Recv, others read it.
type CallIface struct {
	Recv  Place
	Iface *types.Type
	Index int
	Mut   bool
	Args  []Operand
	Sig   *types.Type
	Pos   token.Pos
}

// TypeTest reports whether the interface value Op holds dynamic type Target
// (or, for an interface Target, a type implementing it).
type TypeTest struct {
	Op     Operand
	Target *types.Type
	// Slots: a case of a type switch that has a case *any, which alone
	// matches a lent any variable (0076 decision 1 (A)); elsewhere a test
	// of an empty interface reads through a lent variable to its value.
	Slots bool
}

// SliceRef borrows the elements Lo..Hi of a slice or array place (or of a
// view's target, *v) as a view (s[a:b]) or mutview (mut(s[a:b])). Nil
// bounds default to 0 and the length. The loan covers the whole place.
type SliceRef struct {
	Mut    bool
	Place  Place
	Lo, Hi *Operand
	Pos    token.Pos
}

// MapMode selects what a MapRef does when the key is missing.
type MapMode int

const (
	MapZero      MapMode = iota // shared lookup: point at a zero value
	MapPanic                    // mutable lookup: panic
	MapInsertKey                // insert the key (moved) with a zero value
)

// MapRef looks up Key in the map at Map and yields a pointer to the value
// (type ref/mut[V] with Raw set): a shared or exclusive loan on Map.
type MapRef struct {
	Mut  bool
	Map  Place
	Key  Operand // read (MapZero, MapPanic) or moved (MapInsert)
	Mode MapMode
	Pos  token.Pos
}

// MapEntry yields a reference to the key (Key) or value of the live entry
// at position Index of the map at Map (range loops). Map is always *r for
// a reference r held by the loop; the result inherits r's loans and is a
// read of Map.
type MapEntry struct {
	Map   Place
	Index Operand
	Key   bool
	Mut   bool
}

// MakeClosure creates a closure value for a lifted function literal.
// Borrowing closures borrow each captured place (Mut: exclusively);
// owning closures move/copy the Ops into a heap environment.
type MakeClosure struct {
	Deferred bool // created at function exit for a deferred literal
	Fn       *Func
	Owned    bool
	Places   []Place
	Mut      []bool
	Ops      []Operand
	Type     *types.Type
	Pos      token.Pos
	// Spawn marks the literal of wg.Go (docs/design/0010-concurrency.md):
	// its environment is heap-allocated and freed by the goroutine, and
	// ByVal[i] captures Places[i] by value (copied, or moved for
	// non-Copy reference types) instead of borrowing it.
	Spawn bool
	ByVal []bool
	// Escape marks a borrowing literal returned by its function (an
	// iterator, docs/design/0034-iterators.md decision 1): like Spawn, its
	// environment is heap-allocated with ByVal captures; the func value
	// owns the block (gbc_fnval.drop), and whoever holds the value
	// releases it (a func local at the end of its storage).
	Escape bool
	// Sync marks a borrowing literal converted to a thread-safe function
	// type func(sync, ...) (0048 decision 3d): the borrow checker checks
	// that it captures nothing exclusively and only thread-safe places.
	// An owning literal converted to *func(sync, ...) (Owned, 0078
	// decision 3) has Mut[i] set for each capture (Ops[i]) its body
	// writes, mutably borrows, takes, moves or calls exclusively.
	Sync bool
	// NilOK[i] (when set): Places[i] ends with a dereference that passes
	// a nil pointer through (a borrowing method value of a nil-able
	// receiver method on a nil box, 0058 decision 2).
	NilOK []bool
}

// FuncValue is a named function used as a value (no environment).
type FuncValue struct {
	Func *types.Func
	Type *types.Type
}

// CallValue calls a function value stored in Callee. The call is an
// exclusive use of the callee (it may update captured state), unless
// Shared.
type CallValue struct {
	// Shared: the callee is a shared-callable closure (0032): the call
	// reads it instead of using it exclusively.
	Shared bool
	Callee Place
	Args   []Operand
	Sig    *types.Type
	Pos    token.Pos
}

// FnBorrow borrows a function value (a func reborrow, or a *func viewed as
// func) for the lifetime of the result; the borrow is exclusive, except
// for a thread-safe function value (Shared, 0048), which is only ever
// called through shared uses.
type FnBorrow struct {
	Place  Place
	Pos    token.Pos
	Shared bool
}

// Call calls a function or method; for methods Args[0] is the receiver.
type Call struct {
	Func *types.Func
	Args []Operand
	// Self: a recursive closure's call of itself (0032 decision 3): the
	// first Self arguments are the closure's own capture parameters,
	// passed through (an exclusive or shared use of each captured
	// variable for the duration of the call).
	Self int
}

// Builtin is a builtin operation. Names: len, cap, append, make, clone,
// min, max, strindex, substr, runeat, runelen, conv, newbox.
type Builtin struct {
	Name string
	Args []Operand
	Type *types.Type // result type
	Elem *types.Type // generic built-ins (slices.Index...): the element type
}

// GenericCalls reports whether a sort/slices built-in calls a function
// argument (which may panic), and GenericMayPanic whether it may panic.
func GenericCalls(name string) bool {
	switch name {
	case "sort.SliceStable", "slices.SortStableFunc", "slices.ContainsFunc", "slices.IndexFunc":
		return true
	}
	return false
}

func GenericMayPanic(name string) bool {
	return GenericCalls(name) || name == "slices.Max" || name == "slices.Min"
}

// Aggregate builds a struct, array or slice value. Missing struct fields are
// OpConst zero operands.
type Aggregate struct {
	Type *types.Type
	Ops  []Operand
}

// GlobalRef yields a reference (type ref/mut[T], Raw) to a package-level
// variable (docs/design/0013-packages.md). It carries no loan: globals
// live for the whole program. Mut is used only by initializers.
type GlobalRef struct {
	Var *types.Var
	Mut bool
}

// ConstRef yields a shared reference to static storage holding the
// constant Op (&"literal"); like GlobalRef it carries no loan.
type ConstRef struct {
	Op Operand
	// Site, when valid, is a call position (types.Func.CallSite, M52
	// T3): the referenced string is its "file.go:line", resolved by
	// codegen with Program.Lines.
	Site token.Pos
}

// Take moves a value out of a place and leaves its zero value behind.
type Take struct{ Place Place }

// Fmt formats operands (all OpRead/OpCopy/OpConst). Name is a fmt function
// or "print"/"println" (builtin, stderr).
type Fmt struct {
	Name   string
	Format []types.Verb // Printf/Sprintf only
	Args   []Operand
	// Formatted at run time (docs/design/0019-variadics.md): FormatOp is
	// a non-constant format (Printf/Sprintf), Spread a view or slice of
	// interface values passed with ... (replacing Args).
	FormatOp *Operand
	Spread   *Operand
}

func (Use) isRvalue()         {}
func (BinOp) isRvalue()       {}
func (UnOp) isRvalue()        {}
func (Ref) isRvalue()         {}
func (SliceRef) isRvalue()    {}
func (MakeClosure) isRvalue() {}
func (FuncValue) isRvalue()   {}
func (MapRef) isRvalue()      {}
func (MapEntry) isRvalue()    {}
func (CallValue) isRvalue()   {}
func (FnBorrow) isRvalue()    {}
func (Call) isRvalue()        {}
func (Builtin) isRvalue()     {}
func (Aggregate) isRvalue()   {}
func (Take) isRvalue()        {}
func (GlobalRef) isRvalue()   {}
func (ConstRef) isRvalue()    {}
func (Fmt) isRvalue()         {}

// AllArgs returns every operand of a fmt call: the operands, then the
// run-time format and the spread view, if any.
func (r *Fmt) AllArgs() []Operand {
	ops := append([]Operand(nil), r.Args...)
	if r.FormatOp != nil {
		ops = append(ops, *r.FormatOp)
	}
	if r.Spread != nil {
		ops = append(ops, *r.Spread)
	}
	return ops
}
func (CallIface) isRvalue() {}
func (TypeTest) isRvalue()  {}
func (DeferTop) isRvalue()  {}

// DeferTop is the tag of the most recent record of the deferred-call list
// List (an int; 0 when the list is empty, whose storage is then freed).
// docs/design/0022-defer-loops.md.
type DeferTop struct{ List LocalID }

// ---- statements ----

type Stmt interface{ Pos() token.Pos }

// Assign evaluates Src and stores it in Dst. If Init is false and Dst's type
// needs cleanup, the old value is destroyed after Src is evaluated.
type Assign struct {
	Dst  Place
	Src  Rvalue
	Init bool
	P    token.Pos
}

// Eval evaluates an rvalue with no result (void call, print).
type Eval struct {
	Src Rvalue
	P   token.Pos
}

// Drop destroys the value in a place (scope exit).
type Drop struct {
	Place Place
	P     token.Pos
}

// FnRelease frees the heap environment a func local may own (the closure
// of a returned literal, MakeClosure.Escape) in a landing block; it
// touches no loans. On normal paths StorageDead does the same.
type FnRelease struct {
	Local LocalID
	P     token.Pos
}

// StorageDead ends the storage of a local: no borrow of it may be live.
type StorageDead struct {
	Local LocalID
	P     token.Pos
}

// DeferMark brackets the execution of one deferred call (Begin before
// the call, !Begin after it). Unwinding marks calls run by a landing block
// while a panic is in flight (docs/design/0009-panics.md): the panic is
// set aside during the call, may be recovered by it, and is replaced by a
// panic the call raises.
type DeferMark struct {
	Begin     bool
	Unwinding bool
	P         token.Pos
}

// DeferPush records a deferred call in the function's run-time list List
// (docs/design/0022-defer-loops.md): a record tagged Tag holding Args,
// each moved or copied in. List holds the arguments' loans from now on.
type DeferPush struct {
	List LocalID
	Tag  int
	Args []Operand
	P    token.Pos
}

// DeferPop removes the most recent record of List (whose tag the drain
// loop just read with DeferTop) and moves its values into Dsts, which it
// initializes.
type DeferPop struct {
	List LocalID
	Dsts []LocalID
	P    token.Pos
}

// AppendInPlace implements p = append(p, elems...) as a mutation of p.
type AppendInPlace struct {
	Place  Place
	Elems  []Operand
	Spread bool // append(p, src...): Elems is the one source (slice, view or string), read
	Clone  bool // append(p, clone(src)...): each element of the source cloned (0066 decision 2)
	// Op: "" appends; "delete" is p = slices.Delete(p, i, j) (Elems: i,
	// j), "insert" p = slices.Insert(p, i, v...) (Elems: i, then the
	// values moved in, or with Spread the one Copy source); both check
	// their bounds first and may panic (0072 decision 12)
	Op string
	P  token.Pos
}

// Swap exchanges the values in places A and B (p, q = q, p for two
// places of one type, docs/design/0030-generic-stdlib.md decision 1): an
// in-place update of both, for any type; nothing moves out and nothing is
// destroyed. A and B may denote the same place (s[i], s[j] with i == j).
type Swap struct {
	A, B Place
	P    token.Pos
}

// MapInsert stores Map[Key] = Val, moving both in; an existing value is
// destroyed and the new key dropped. An exclusive update of Map.
type MapInsert struct {
	Map      Place
	Key, Val Operand
	P        token.Pos
}

// MapDelete removes Key (read) from the map at Map, destroying the entry.
type MapDelete struct {
	Map Place
	Key Operand
	P   token.Pos
}

// Go starts a goroutine (docs/design/0010-concurrency.md). It calls Func
// (a function or method; the receiver is Args[0]) or, when Func is nil,
// the closure Callee (moved) with Args; every operand is moved or copied
// into the goroutine. With WG >= 0 the goroutine is scoped: Callee is a
// spawn closure (MakeClosure.Spawn) whose loans the sync.WaitGroup local
// WG holds from now on.
type Go struct {
	Func   *types.Func
	Callee Operand
	Args   []Operand
	Sig    *types.Type // callee signature
	WG     LocalID
	P      token.Pos
}

// WGWait waits for the goroutines of the sync.WaitGroup local WG; the
// loans it held end.
type WGWait struct {
	WG LocalID
	P  token.Pos
}

// SelectCase is one communication of a Select. Chan reads the channel;
// a send moves Val (a temporary) into it, a receive stores into the
// temporaries Recv (the value) and OK (-1 when not needed).
type SelectCase struct {
	Send bool
	Chan Operand
	Val  Operand
	Recv LocalID
	OK   LocalID
}

// Select blocks until one case can proceed (or takes the default when
// Default is set), performs it and stores its index in Index (-1: the
// default). Send values of the other cases stay in their temporaries,
// which are destroyed with the statement.
type Select struct {
	Cases   []SelectCase
	Default bool
	Index   LocalID
	P       token.Pos
}

func (s *Go) Pos() token.Pos            { return s.P }
func (s *WGWait) Pos() token.Pos        { return s.P }
func (s *Select) Pos() token.Pos        { return s.P }
func (s *MapInsert) Pos() token.Pos     { return s.P }
func (s *DeferMark) Pos() token.Pos     { return s.P }
func (s *DeferPush) Pos() token.Pos     { return s.P }
func (s *DeferPop) Pos() token.Pos      { return s.P }
func (s *MapDelete) Pos() token.Pos     { return s.P }
func (s *Assign) Pos() token.Pos        { return s.P }
func (s *Eval) Pos() token.Pos          { return s.P }
func (s *Drop) Pos() token.Pos          { return s.P }
func (s *StorageDead) Pos() token.Pos   { return s.P }
func (s *FnRelease) Pos() token.Pos     { return s.P }
func (s *AppendInPlace) Pos() token.Pos { return s.P }
func (s *Swap) Pos() token.Pos          { return s.P }

// ---- terminators ----

type Terminator interface{ Succs() []BlockID }

type Goto struct{ Target BlockID }
type If struct {
	Cond       Operand
	Then, Else BlockID
}
type Return struct{ P token.Pos }

// Panic raises a panic with value Msg (moved when it is an owned
// interface, read otherwise) and transfers control to the block's unwind
// target (docs/design/0009-panics.md).
type Panic struct {
	Msg Operand
	P   token.Pos
}

// Resume ends a landing block: the function returns to its caller with
// the panic still in flight (or recovered), returning zero results.
type Resume struct{ P token.Pos }

func (t *Goto) Succs() []BlockID   { return []BlockID{t.Target} }
func (t *If) Succs() []BlockID     { return []BlockID{t.Then, t.Else} }
func (t *Return) Succs() []BlockID { return nil }
func (t *Panic) Succs() []BlockID  { return nil }
func (t *Resume) Succs() []BlockID { return nil }

type Block struct {
	ID    BlockID
	Stmts []Stmt
	Term  Terminator
	// Unwind is the landing block a panic raised by any statement of this
	// block (or its Panic terminator) transfers control to; -1 for landing
	// blocks themselves.
	Unwind BlockID
	// Landing marks blocks of the cleanup code run while unwinding.
	Landing bool
}

type Func struct {
	Name    string
	Src     *types.Func
	Locals  []*Local
	Params  []LocalID // receiver first
	Ret     LocalID   // -1 when the function has no result
	RetType *types.Type
	Blocks  []*Block
	Pos     token.Pos
	End     token.Pos
	// Captures lists the capture parameters of a lifted function literal
	// (a prefix of Params, in types.Func.Captures order).
	Captures []LocalID
	// SyncChecks: local variables converted to a thread-safe function
	// type (0048 decision 3d); the borrow checker checks the closure each
	// is bound to.
	SyncChecks []SyncCheck
}

// SyncCheck is a conversion of the function value in Place (a user
// variable) to a thread-safe function type at Pos.
type SyncCheck struct {
	Place Place
	Pos   token.Pos
}

func (f *Func) Local(id LocalID) *Local { return f.Locals[id] }

// PlaceType returns the type of a place.
func (f *Func) PlaceType(p Place) *types.Type {
	t := f.Locals[p.Local].Type
	for _, pr := range p.Proj {
		t = ProjType(t, pr)
	}
	return t
}

// ProjType returns the type after applying one projection.
func ProjType(t *types.Type, pr Proj) *types.Type {
	switch pr.Kind {
	case ProjField:
		if t.Kind == types.Tuple {
			return t.Elems[pr.Field]
		}
		return types.StructOf(t).Fields[pr.Field].Type
	case ProjDeref:
		if types.IsView(t) {
			return types.ViewTarget(t)
		}
		return t.Elem
	case ProjIndex:
		return types.Under(t).Elem
	}
	return nil
}

type Program struct {
	Funcs []*Func // includes lifted function literals
	// Lines, if set, gives the source file and line a position is
	// reported at in the generated C (#line directives: Go input, M47 T8,
	// docs/design/0040-go-source-mode.md). Nil: no #line directives.
	Lines func(token.Pos) (file string, line int)
	// Files, if set, gives the source file a position is in: the
	// generated C has one file per Go file (docs/design/0041 decision 1).
	// Nil: one C file per package.
	Files func(token.Pos) string
	// GoNames: the program was translated from Go input, so %T and
	// run-time type names use Go's spelling of inferred types
	// (types.GoSourceName, docs/design/0024-go-compat-gaps.md).
	GoNames bool
	// ModInfo is the build information runtime/debug.ReadBuildInfo
	// parses (Go's modinfo text), set by the driver for programs that
	// import runtime/debug; "" otherwise (docs/design/0068 decision 5).
	ModInfo string
	// TZData: the program imports time/tzdata; the code generator links
	// in the time-zone database (docs/design/0068 decision 4).
	TZData bool
	Main   *Func
	// Inits are the packages' initialization functions in order
	// (docs/design/0013-packages.md); Globals the package-level variables
	// in initialization order.
	Inits   []*Func
	Globals []*types.Var
	Info    *types.Info
	lits    map[*types.Func]*Func
	// shared-callable closures (shared.go)
	closureOf map[*types.Var]*MakeClosure
	noEnv     map[*types.Var]bool
	scanned   map[*types.Func]bool
	assigned  map[*types.Var]bool
	// thunks: lifted functions of method values, by name
	thunks map[string]*Func
}

// ---- printing (for debugging and golden tests) ----

func (f *Func) PlaceString(p Place) string {
	s := fmt.Sprintf("_%d", p.Local)
	if l := f.Locals[p.Local]; l.Name != "" {
		s = fmt.Sprintf("%s_%d", l.Name, p.Local)
	}
	t := f.Locals[p.Local].Type
	for _, pr := range p.Proj {
		switch pr.Kind {
		case ProjField:
			if t.Kind == types.Tuple {
				s = fmt.Sprintf("%s.%d", s, pr.Field)
			} else {
				s = fmt.Sprintf("%s.%s", s, types.StructOf(t).Fields[pr.Field].Name)
			}
		case ProjDeref:
			s = "(*" + s + ")"
		case ProjIndex:
			s = fmt.Sprintf("%s[_%d]", s, pr.Index)
		}
		t = ProjType(t, pr)
	}
	return s
}

func (f *Func) OperandString(o Operand) string {
	switch o.Kind {
	case OpCopy:
		return "copy " + f.PlaceString(o.Place)
	case OpMove:
		return "move " + f.PlaceString(o.Place)
	case OpRead:
		return "read " + f.PlaceString(o.Place)
	}
	if o.Const == nil {
		return "zero(" + o.Type.String() + ")"
	}
	return o.Const.ExactString()
}

func (f *Func) ops(os []Operand) string {
	var parts []string
	for _, o := range os {
		parts = append(parts, f.OperandString(o))
	}
	return strings.Join(parts, ", ")
}

func (f *Func) RvalueString(r Rvalue) string {
	switch r := r.(type) {
	case *Use:
		return f.OperandString(r.Op)
	case *BinOp:
		return fmt.Sprintf("%s %s %s", f.OperandString(r.X), r.Op, f.OperandString(r.Y))
	case *UnOp:
		return fmt.Sprintf("%s%s", r.Op, f.OperandString(r.X))
	case *Ref:
		s := "&" + f.PlaceString(r.Place)
		if r.Mut {
			s = "mut " + f.PlaceString(r.Place)
		}
		if r.Conv != nil {
			if r.Conv.Kind == ConvIface {
				s += " as " + r.Conv.Type.String()
			} else if r.Conv.Kind == ConvLendSlot {
				s += " as slot"
			} else if r.Conv.Kind == ConvSlotVar {
				s += " slot var"
			} else {
				s += fmt.Sprintf(".(%s)/%d", r.Conv.Type, r.Conv.Mode)
			}
		}
		return s
	case *CallIface:
		return fmt.Sprintf("icall %s.%s(%s)", f.PlaceString(r.Recv), types.Under(r.Iface).Methods[r.Index].Name, f.ops(r.Args))
	case *TypeTest:
		return fmt.Sprintf("typetest %s is %s", f.OperandString(r.Op), r.Target)
	case *DeferTop:
		return fmt.Sprintf("defer top _%d", r.List)
	case *SliceRef:
		bound := func(o *Operand) string {
			if o == nil {
				return ""
			}
			return f.OperandString(*o)
		}
		s := fmt.Sprintf("view %s[%s:%s]", f.PlaceString(r.Place), bound(r.Lo), bound(r.Hi))
		if r.Mut {
			s = "mut" + s
		}
		return s
	case *MakeClosure:
		var parts []string
		if r.Owned {
			return fmt.Sprintf("closure own %s{%s}", r.Fn.Name, f.ops(r.Ops))
		}
		for i, p := range r.Places {
			k := "&"
			if r.Mut[i] {
				k = "mut "
			}
			parts = append(parts, k+f.PlaceString(p))
		}
		return fmt.Sprintf("closure %s{%s}", r.Fn.Name, strings.Join(parts, ", "))
	case *FuncValue:
		return "funcval " + r.Func.FullName()
	case *MapRef:
		k := "&"
		if r.Mut {
			k = "mut "
		}
		return fmt.Sprintf("mapref/%d %s%s[%s]", r.Mode, k, f.PlaceString(r.Map), f.OperandString(r.Key))
	case *MapEntry:
		what := "val"
		if r.Key {
			what = "key"
		}
		return fmt.Sprintf("mapentry %s %s[#%s]", what, f.PlaceString(r.Map), f.OperandString(r.Index))
	case *CallValue:
		return fmt.Sprintf("call %s(%s)", f.PlaceString(r.Callee), f.ops(r.Args))
	case *FnBorrow:
		return "fnborrow " + f.PlaceString(r.Place)
	case *Call:
		return fmt.Sprintf("%s(%s)", r.Func.FullName(), f.ops(r.Args))
	case *Builtin:
		return fmt.Sprintf("%s(%s)", r.Name, f.ops(r.Args))
	case *Aggregate:
		return fmt.Sprintf("%s{%s}", r.Type, f.ops(r.Ops))
	case *Take:
		return "take " + f.PlaceString(r.Place)
	case *ConstRef:
		return "constref " + f.OperandString(r.Op)
	case *GlobalRef:
		if r.Mut {
			return "globalref mut " + r.Var.QualName()
		}
		return "globalref " + r.Var.QualName()
	case *Fmt:
		return fmt.Sprintf("fmt.%s(%s)", r.Name, f.ops(r.AllArgs()))
	}
	return "?"
}

func (f *Func) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s:\n", f.Name)
	for _, l := range f.Locals {
		fmt.Fprintf(&b, "  local _%d %s: %s (kind %d)\n", l.ID, l.Name, l.Type, l.Kind)
	}
	for _, bl := range f.Blocks {
		switch {
		case bl.Landing:
			fmt.Fprintf(&b, " bb%d (landing):\n", bl.ID)
		case bl.Unwind >= 0:
			fmt.Fprintf(&b, " bb%d (unwind bb%d):\n", bl.ID, bl.Unwind)
		default:
			fmt.Fprintf(&b, " bb%d:\n", bl.ID)
		}
		for _, s := range bl.Stmts {
			switch s := s.(type) {
			case *Assign:
				init := ""
				if s.Init {
					init = " (init)"
				}
				fmt.Fprintf(&b, "    %s = %s%s\n", f.PlaceString(s.Dst), f.RvalueString(s.Src), init)
			case *Eval:
				fmt.Fprintf(&b, "    %s\n", f.RvalueString(s.Src))
			case *Drop:
				fmt.Fprintf(&b, "    drop %s\n", f.PlaceString(s.Place))
			case *StorageDead:
				fmt.Fprintf(&b, "    dead _%d\n", s.Local)
			case *FnRelease:
				fmt.Fprintf(&b, "    release _%d\n", s.Local)
			case *AppendInPlace:
				op := s.Op
				if op == "" {
					op = "append"
				}
				fmt.Fprintf(&b, "    %s %s <- %s\n", op, f.PlaceString(s.Place), f.ops(s.Elems))
			case *Swap:
				fmt.Fprintf(&b, "    swap %s, %s\n", f.PlaceString(s.A), f.PlaceString(s.B))
			case *MapInsert:
				fmt.Fprintf(&b, "    %s[%s] <- %s\n", f.PlaceString(s.Map), f.OperandString(s.Key), f.OperandString(s.Val))
			case *MapDelete:
				fmt.Fprintf(&b, "    delete %s[%s]\n", f.PlaceString(s.Map), f.OperandString(s.Key))
			case *Go:
				callee := f.OperandString(s.Callee)
				if s.Func != nil {
					callee = s.Func.FullName()
				}
				wg := ""
				if s.WG >= 0 {
					wg = fmt.Sprintf(" (scoped _%d)", s.WG)
				}
				fmt.Fprintf(&b, "    go %s(%s)%s\n", callee, f.ops(s.Args), wg)
			case *WGWait:
				fmt.Fprintf(&b, "    wait _%d\n", s.WG)
			case *DeferPush:
				fmt.Fprintf(&b, "    defer push _%d tag %d (%s)\n", s.List, s.Tag, f.ops(s.Args))
			case *DeferPop:
				fmt.Fprintf(&b, "    defer pop _%d -> %v\n", s.List, s.Dsts)
			case *Select:
				var cs []string
				for _, c := range s.Cases {
					if c.Send {
						cs = append(cs, fmt.Sprintf("%s <- %s", f.OperandString(c.Chan), f.OperandString(c.Val)))
					} else {
						cs = append(cs, fmt.Sprintf("_%d, _%d = <-%s", c.Recv, c.OK, f.OperandString(c.Chan)))
					}
				}
				if s.Default {
					cs = append(cs, "default")
				}
				fmt.Fprintf(&b, "    _%d = select { %s }\n", s.Index, strings.Join(cs, "; "))
			case *DeferMark:
				what := "end"
				if s.Begin {
					what = "begin"
				}
				if s.Unwinding {
					what += " (unwinding)"
				}
				fmt.Fprintf(&b, "    deferred call %s\n", what)
			}
		}
		switch t := bl.Term.(type) {
		case *Goto:
			fmt.Fprintf(&b, "    goto bb%d\n", t.Target)
		case *If:
			fmt.Fprintf(&b, "    if %s goto bb%d else bb%d\n", f.OperandString(t.Cond), t.Then, t.Else)
		case *Return:
			fmt.Fprintf(&b, "    return\n")
		case *Panic:
			fmt.Fprintf(&b, "    panic %s\n", f.OperandString(t.Msg))
		case *Resume:
			fmt.Fprintf(&b, "    resume\n")
		case nil:
			fmt.Fprintf(&b, "    <no terminator>\n")
		}
	}
	return b.String()
}
