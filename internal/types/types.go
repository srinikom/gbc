// Package types defines GBC types, their ownership properties, and the type
// checker that resolves names and types over the go/ast produced by the
// frontend.
//
// Output invariant of the checker: every expression the IR builder visits has
// an entry in Info.Types with a concrete (non-untyped) type, every identifier
// use is resolved, and every unsupported construct has produced a diagnostic.
package types

import (
	"fmt"
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

type Kind int

const (
	Invalid Kind = iota
	Bool
	Int
	Int8
	Int16
	Int32
	Int64
	Uint
	Uintptr // docs/design/0072 decision 6: an unsigned integer of pointer size
	Uint8
	Uint16
	Uint32
	Uint64
	Float32 // docs/design/0056-float32.md
	Float64
	Complex64  // docs/design/0056-float32.md
	Complex128 // docs/design/0053-complex-numbers.md
	String
	UntypedInt
	UntypedFloat
	UntypedComplex
	UntypedRune
	UntypedString
	UntypedBool
	UntypedNil
	Named
	Struct
	Array
	Slice
	Box     // *T: owning, nil-able heap pointer
	Ref     // ref[T]: shared borrow
	MutRef  // mut[T]: exclusive borrow
	View    // view[T]: shared borrowed window of elements
	MutView // mutview[T]: exclusive borrowed window of elements
	Fn      // func(P...) R: borrowing callable (closure or function)
	OwnFn   // *func(P...) R: owning closure with a heap environment
	Iface   // interface: owned (boxed dynamic value) or borrowed via ref/mut
	Map     // map[K]V: owned hash map (Key, Elem)
	Chan    // chan T, chan<- T, <-chan T: owned channel handle (Elem, Dir)
	// WaitGroup is sync.WaitGroup: a local-only value holding the loans of
	// the goroutines it started (docs/design/0010-concurrency.md).
	WaitGroup
	// Synchronization (docs/design/0011-sync.md) and shared ownership
	// (docs/design/0012-shared-ownership.md). Elem is the protected or
	// shared type (the integer type of an atomic).
	Mutex   // mutex[T]: owns T, lock yields an exclusive guard
	RWMutex // rwmutex[T]: RLock yields shared guards, Lock an exclusive one
	Cell    // cell[T]: owns T, run-time checked Borrow/BorrowMut guards
	Guard   // lock or cell guard: a borrowing T* (Excl, Src); not spellable
	Atomic  // atomic.Int32/Int64/Uint32/Uint64/Bool
	Rc      // rc[T]: shared ownership, non-atomic counts
	Arc     // arc[T]: shared ownership, atomic counts
	Weak    // weak[T]: non-owning handle to an rc value
	Tuple   // multiple results; zero-length tuple is "no value"
	// DeferList is the run-time deferred-call list of a function with a
	// defer in a loop (docs/design/0022-defer-loops.md): compiler-internal,
	// it holds the loans of the recorded calls' arguments.
	DeferList
	// Maybe-owned slices (docs/design/0052-owning-struct-fields.md
	// decision 4b): a field of a borrowing struct holding either an owned
	// []T or a borrowed view (maybe[T, a], read-only) / mutview
	// (mutmaybe[T, a]); Elem, Life.
	Maybe
	MutMaybe
	// CountWG is sync.CountingWaitGroup: a counter with Add/Done/Wait
	// through shared access, holding no loans
	// (docs/design/0060-shared-waitgroup.md).
	CountWG
	// Once is once[T] (sync.Once is once[struct{}]): a value of T set at
	// most once, by the function given to Do, under a lock; read after
	// Do through Get (docs/design/0072-translator-corpus-gaps-4.md
	// decision 1).
	Once
	// StaticFn is a static function type func(static, P...) R: a code
	// pointer with no environment (a named function or a function
	// literal that captures nothing), Copy, Send and Sync, storable
	// anywhere (docs/design/0081-image.md, "Amends 0013 and 0048").
	StaticFn
)

// Type is a GBC type. Basic, named and tuple types are compared by identity
// or structure via Identical.
type Type struct {
	Kind    Kind
	Elem    *Type      // Array, Slice, Box, Ref, MutRef, View, MutView, Map (value)
	Key     *Type      // Map
	Len     int64      // Array
	Fields  []*Field   // Struct
	Elems   []*Type    // Tuple
	Params  []*Type    // Fn, OwnFn, StaticFn (result in Elem: TVoid, a type, or a tuple)
	Methods []*IMethod // Iface, sorted by name
	// Constraint interfaces (docs/design/0023-generics.md): a type set
	// (HasTerms: only these types), comparable, copyable. Such interfaces
	// may only be used as type parameter constraints.
	Terms          []*Term
	HasTerms       bool
	NeedComparable bool
	NeedCopyable   bool
	// NeedZeroable: the predeclared zeroable (0072 decision 9 (B)):
	// every type argument has a zero value (types.Zeroable).
	NeedZeroable bool
	// NeedCloneable marks an interface that embeds cloneable: its dynamic
	// types are cloneable and clone(i) is defined (0039). Unlike the
	// constraint markers it is an ordinary interface type.
	NeedCloneable bool
	Name          *TypeName
	// Raw marks a ref/mut of an interface represented as a plain pointer
	// to the interface variable (IR closure-capture parameters) instead of
	// a copy of the {data, vt} pair.
	Raw bool
	// AnySlot marks a mut[any] known to borrow an any variable itself,
	// not its dynamic value: the binding of a type switch's case *any
	// over a mut[any] (docs/design/0076-database-sql.md decision 1 (A),
	// "lend the slot"). *d is the variable; a mut[any] without the mark
	// is never stored into one with it.
	AnySlot bool
	// Life is the lifetime of a reference (Ref, MutRef, View, MutView);
	// nil when elided (docs/design/0008-lifetimes.md).
	Life *Lifetime
	// LifeArgs instantiates a borrowing struct (Named); nil when elided.
	LifeArgs []*Lifetime
	// LifeIface marks an interface value carrying a lifetime, I[a]
	// (docs/design/0052-owning-struct-fields.md decision 6): an owned
	// interface (Named or Iface) whose dynamic value may borrow for Life
	// (nil: elided, spelled I[_]).
	LifeIface bool
	// Dir restricts a channel type to sending or receiving.
	Dir ChanDir
	// Excl marks an exclusive guard; Src is the kind of value it
	// guards (Mutex, RWMutex or Cell).
	Excl bool
	Src  Kind
	// Variadic marks a function type whose last parameter is ...T; the
	// parameter's type is view[T] (docs/design/0019-variadics.md).
	Variadic bool
	// SyncMark marks a thread-safe borrowing function type func(sync,
	// P...) R: shared-callable, with Sync captures
	// (docs/design/0048-func-type-directives.md decision 3).
	SyncMark bool
	// Nilable marks a nil-able reference ref[T, nil] / mut[T, nil]
	// (docs/design/0058-nilable-receivers.md decision 1): a borrow that
	// may be nil; every use through it must be dominated by a nil test
	// (borrow/nilable.go).
	Nilable bool
}

// IsNilable reports whether t is a nil-able reference (0058).
func IsNilable(t *Type) bool {
	return t != nil && (t.Kind == Ref || t.Kind == MutRef) && t.Nilable
}

// ChanDir is the direction of a channel type.
type ChanDir int

const (
	ChanBoth ChanDir = iota
	ChanSend         // chan<- T
	ChanRecv         // <-chan T
)

// Lifetime is a named lifetime parameter of a function or a struct type.
// Lifetimes are erased after borrow checking.
type Lifetime struct {
	Name string
	Pos  token.Pos
	ID   int
}

// IsBorrowing reports whether tn declares lifetime parameters.
func (tn *TypeName) IsBorrowing() bool { return len(tn.LifeParams) > 0 }

// IfaceLife returns the interface type it carrying lifetime l (I[a],
// docs/design/0052-owning-struct-fields.md decision 6); l nil: elided.
func IfaceLife(it *Type, l *Lifetime) *Type {
	u := *it
	u.LifeIface, u.Life = true, l
	return &u
}

// Instance returns tn instantiated with lifetime arguments.
func (tn *TypeName) Instance(args []*Lifetime) *Type {
	if args == nil {
		return tn.Type()
	}
	return &Type{Kind: Named, Name: tn, LifeArgs: args}
}

// Borrows reports whether values of t hold borrowed references: reference
// types, borrowing structs, and aggregates/tuples containing them.
func Borrows(t *Type) bool {
	if t == nil {
		return false
	}
	if t.LifeIface {
		return true // I[a] (0052 decision 6)
	}
	switch t.Kind {
	case Ref, MutRef, View, MutView, Fn, WaitGroup, Guard, DeferList, Maybe, MutMaybe:
		return true
	case Named:
		return t.Name.IsBorrowing()
	case Array, Box:
		// a box of a borrowing struct holds its loans (0052 decision 5)
		return Borrows(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if Borrows(f.Type) {
				return true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if Borrows(e) {
				return true
			}
		}
	}
	return false
}

// Lifetimes reports the named lifetimes appearing in t (into set) and
// whether any borrowing position of t has an elided lifetime.
func Lifetimes(t *Type, set map[*Lifetime]bool) (elided bool) {
	if t == nil {
		return false
	}
	if t.LifeIface {
		// I[a] (0052 decision 6): one position
		if t.Life == nil {
			return true
		}
		set[t.Life] = true
		return false
	}
	switch t.Kind {
	case Ref, MutRef, View, MutView, Maybe, MutMaybe:
		if t.Life != nil {
			set[t.Life] = true
		} else {
			elided = true
		}
		if Lifetimes(t.Elem, set) {
			elided = true
		}
	case Fn, Guard:
		elided = true
	case Named:
		if t.Name.IsBorrowing() {
			if t.LifeArgs == nil {
				return true
			}
			for _, l := range t.LifeArgs {
				set[l] = true
			}
		}
	case Array, Box:
		return Lifetimes(t.Elem, set)
	case Struct:
		for _, f := range t.Fields {
			if Lifetimes(f.Type, set) {
				elided = true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if Lifetimes(e, set) {
				elided = true
			}
		}
	}
	return elided
}

// IsSlotAny reports whether t is the unnamed empty interface any (no
// lifetime): the type of a variable a mut[any] argument lends itself,
// not its dynamic value (docs/design/0076-database-sql.md decision 1
// (A)). A named empty interface or an any[a] keeps lending its value.
func IsSlotAny(t *Type) bool {
	return t != nil && t.Kind == Iface && len(t.Methods) == 0 && !t.NeedCloneable && !t.HasTerms && !t.NeedComparable && !t.NeedCopyable && !t.NeedZeroable && !t.LifeIface
}

// NewSlotRef returns the type of a borrow of an any variable itself
// (Type.AnySlot): a mut[any] whose *d is the variable.
func NewSlotRef(t *Type) *Type {
	return &Type{Kind: MutRef, Elem: t, AnySlot: true}
}

// NewRawRef returns a ref/mut[t] that is a pointer to t even when t is an
// interface (see Type.Raw).
func NewRawRef(t *Type, mut bool) *Type {
	k := Ref
	if mut {
		k = MutRef
	}
	return &Type{Kind: k, Elem: t, Raw: true}
}

// IMethod is a method of an interface type.
type IMethod struct {
	Name string
	Sig  *Type // kind Fn
	Mut  bool  // mutating: declared with the leading `mut` marker
	Pos  token.Pos
	// CallSite, Helper: //gbc:callsite and //gbc:helper on a method of
	// a standard-library interface (testing.TB), as on functions
	// (Func.CallSite): calls through the interface pass the call site.
	CallSite, Helper bool
}

// IsIface reports whether t is an (owned) interface type.
func IsIface(t *Type) bool {
	u := Under(t)
	return u != nil && u.Kind == Iface
}

// IsIfaceRef reports whether t is ref[I] or mut[I] for an interface I.
// IsErrorType reports whether t is the predeclared error interface.
func IsErrorType(t *Type) bool {
	return t != nil && t.Kind == Named && t.Name != nil && Object(t.Name) == universe.Lookup("error")
}

// IsErrorish reports whether t is error, ref[error] or mut[error]: the
// types whose values compare by identity (docs/design/0014-stdlib.md).
func IsErrorish(t *Type) bool {
	if t != nil && !t.Raw && (t.Kind == Ref || t.Kind == MutRef) {
		t = t.Elem
	}
	return IsErrorType(t)
}

func IsIfaceRef(t *Type) bool {
	return t != nil && !t.Raw && (t.Kind == Ref || t.Kind == MutRef) && IsIface(t.Elem)
}

// MethodIndex returns the index of the named method of an interface type.
func (t *Type) MethodIndex(name string) int {
	for i, m := range Under(t).Methods {
		if m.Name == name {
			return i
		}
	}
	return -1
}

type Field struct {
	Name     string
	Type     *Type
	Pos      token.Pos
	Index    int
	Embedded bool // an embedded field (docs/design/0021-embedding.md)
	// Tag is the field's struct tag, unquoted ("" if none): part of the
	// struct type's identity, as in Go (docs/design/0038-type-descriptors.md
	// decision 1); read by reflect.
	Tag string
}

// TypeName is a declared (named) type.
type TypeName struct {
	Name       string
	Underlying *Type
	Methods    map[string]*Func
	Pos        token.Pos
	ID         int
	Spec       *ast.TypeSpec
	LifeParams []*Lifetime // borrowing struct: declared lifetime parameters
	Pkg        *Package    // declaring package (nil: predeclared)
	typ        *Type

	// Generics (docs/design/0023-generics.md): Alias binds a type
	// parameter name to its type argument in an instance's scope; Generic
	// is set on a generic type (instances have Origin, TArgs, TScope);
	// Archetype marks a type standing for a type parameter in a
	// definition check, Bound its constraint.
	Alias     *Type
	Generic   *GenericType
	Origin    *TypeName
	TArgs     []*Type
	TScope    *Scope
	Archetype bool
	Bound     *Constraint

	// Local: declared in a function body (docs/design/0033 decision 1).
	// Name is unique in the package ("Person·2" when the source name is
	// taken); GoName prints the source name, as Go does.
	Local bool
	// LocalTArgs: the type arguments of the generic function instance
	// declaring a local type; %T prints them (main.both[int]), as Go does.
	LocalTArgs []*Type

	resolved bool
	cyclic   bool // contains itself by value (invalid)
}

// QualName is the type's name, qualified by its package outside main.
func (tn *TypeName) QualName() string {
	if tn.Name == "__gbc_syncMap" && tn.Pkg != nil && tn.Pkg.Hidden {
		return "sync.Map" // the prelude's (0072 decision 5)
	}
	return qualify(tn.Pkg, tn.Name)
}

func (tn *TypeName) Type() *Type {
	if tn.Alias != nil {
		return tn.Alias
	}
	if tn.typ == nil {
		tn.typ = &Type{Kind: Named, Name: tn}
	}
	return tn.typ
}

// HasDrop reports whether the type declares a user destructor.
func (tn *TypeName) HasDrop() bool { _, ok := tn.Methods["Drop"]; return ok }

var (
	Typ = map[Kind]*Type{}

	TBool = basic(Bool)
	// TDeferList is the type of a function's deferred-call list (0022).
	TDeferList  = &Type{Kind: DeferList}
	TInt        = basic(Int)
	TInt8       = basic(Int8)
	TInt16      = basic(Int16)
	TInt32      = basic(Int32)
	TInt64      = basic(Int64)
	TUint       = basic(Uint)
	TUintptr    = basic(Uintptr)
	TUint8      = basic(Uint8)
	TUint16     = basic(Uint16)
	TUint32     = basic(Uint32)
	TUint64     = basic(Uint64)
	TFloat32    = basic(Float32)
	TFloat64    = basic(Float64)
	TComplex64  = basic(Complex64)
	TComplex128 = basic(Complex128)
	TString     = basic(String)
	TUInt       = basic(UntypedInt)
	TUFloat     = basic(UntypedFloat)
	TUComplex   = basic(UntypedComplex)
	TURune      = basic(UntypedRune)
	TUString    = basic(UntypedString)
	TUBool      = basic(UntypedBool)
	TUNil       = basic(UntypedNil)
	TInvalid    = basic(Invalid)
	// TAny is the empty interface any (the type of recover()).
	TAny  = &Type{Kind: Iface}
	TVoid = &Type{Kind: Tuple}
)

func basic(k Kind) *Type { t := &Type{Kind: k}; Typ[k] = t; return t }

func NewSlice(e *Type) *Type          { return &Type{Kind: Slice, Elem: e} }
func NewArray(e *Type, n int64) *Type { return &Type{Kind: Array, Elem: e, Len: n} }
func NewBox(e *Type) *Type            { return &Type{Kind: Box, Elem: e} }
func NewRef(e *Type) *Type            { return &Type{Kind: Ref, Elem: e} }
func NewMutRef(e *Type) *Type         { return &Type{Kind: MutRef, Elem: e} }
func NewView(e *Type) *Type           { return &Type{Kind: View, Elem: e} }
func NewMutView(e *Type) *Type        { return &Type{Kind: MutView, Elem: e} }

// NewMaybe returns maybe[e] (mut: mutmaybe[e]) with lifetime l.
func NewMaybe(e *Type, mut bool, l *Lifetime) *Type {
	k := Maybe
	if mut {
		k = MutMaybe
	}
	return &Type{Kind: k, Elem: e, Life: l}
}

// IsMaybe reports whether t is maybe[T, a] or mutmaybe[T, a] (0052
// decision 4b).
func IsMaybe(t *Type) bool             { return t != nil && (t.Kind == Maybe || t.Kind == MutMaybe) }
func NewMap(k, v *Type) *Type          { return &Type{Kind: Map, Key: k, Elem: v} }
func NewChan(e *Type, d ChanDir) *Type { return &Type{Kind: Chan, Elem: e, Dir: d} }

// TWaitGroup is sync.WaitGroup.
var TWaitGroup = &Type{Kind: WaitGroup}

// TSyncOnce is sync.Once: once[struct{}] (0072 decision 1).
var TSyncOnce = &Type{Kind: Once, Elem: &Type{Kind: Struct}}

// TCountWG is sync.CountingWaitGroup (0060).
var TCountWG = &Type{Kind: CountWG}

// NewGuard returns the guard type of a mutex, rwmutex or cell of e.
func NewGuard(e *Type, src Kind, excl bool) *Type {
	return &Type{Kind: Guard, Elem: e, Src: src, Excl: excl}
}

// NewWrap returns mutex/rwmutex/cell/rc/arc/weak[e] (kind k).
func NewWrap(k Kind, e *Type) *Type { return &Type{Kind: k, Elem: e} }

// NewAtomic returns the atomic type over integer or boolean type e.
func NewAtomic(e *Type) *Type { return &Type{Kind: Atomic, Elem: e} }

// IsShared reports whether t is an rc or arc handle.
func IsShared(t *Type) bool {
	u := Under(t)
	return u != nil && (u.Kind == Rc || u.Kind == Arc)
}

// DerefShared reports whether dereferencing a value of kind t yields
// read-only data: shared references, rc/arc handles, shared guards.
func DerefShared(t *Type) bool {
	switch t.Kind {
	case Ref, View, Rc, Arc:
		return true
	case Guard:
		return !t.Excl
	}
	return false
}

// AutoDeref reports whether selectors, indexing and method calls
// dereference values of t automatically.
func AutoDeref(t *Type) bool {
	switch t.Kind {
	case Box, Ref, MutRef, Rc, Arc, Guard:
		return true
	}
	return false
}

// IsChan reports whether t is a channel type.
func IsChan(t *Type) bool {
	u := Under(t)
	return u != nil && u.Kind == Chan
}

// Send reports whether values of t may be transferred to a goroutine
// that can outlive the current function: they hold no borrow
// (docs/design/0010-concurrency.md).
func Send(t *Type) bool { return !Borrows(t) && sendSync(t, true, map[*TypeName]bool{}) }

// Sync reports whether ref[t] may be used by several goroutines at once
// (docs/design/0011-sync.md): everything except cells and non-atomic
// shared handles, unless a mutex protects them.
func Sync(t *Type) bool { return sendSync(t, false, map[*TypeName]bool{}) }

// sendSync computes Send (send) or Sync (!send) structurally, ignoring
// borrows (Send's caller checks them).
func sendSync(t *Type, send bool, seen map[*TypeName]bool) bool {
	if t == nil {
		return true
	}
	switch t.Kind {
	case Named:
		if seen[t.Name] {
			return true
		}
		seen[t.Name] = true
		return sendSync(t.Name.Underlying, send, seen)
	case Rc, Weak:
		return false
	case Cell:
		return send && sendSync(t.Elem, true, seen)
	case Arc:
		return sendSync(t.Elem, true, seen) && sendSync(t.Elem, false, seen)
	case Mutex:
		return sendSync(t.Elem, true, seen)
	case RWMutex, Once:
		// a once cell is written by one goroutine and read by many
		return sendSync(t.Elem, true, seen) && sendSync(t.Elem, false, seen)
	case Guard:
		// a guard is a reference to the protected value
		if t.Excl {
			return sendSync(t.Elem, send, seen)
		}
		return sendSync(t.Elem, false, seen)
	case Maybe:
		// owned or a shared view: shared access reads the elements
		return sendSync(t.Elem, send, seen) && sendSync(t.Elem, false, seen)
	case MutMaybe:
		return sendSync(t.Elem, send, seen)
	case Ref, View:
		if IsIfaceRef(t) {
			// a borrowed interface hides its dynamic type, so it is
			// neither Send nor Sync, as Rust's &dyn Tr without + Sync
			// (docs/design/0051-borrowed-interface-send.md); ref[I, sync]
			// is lent only from a Sync value (&(dyn Tr + Sync), 0048
			// decision 5)
			return t.SyncMark
		}
		// a shared reference is Send iff the referent is Sync
		return sendSync(t.Elem, false, seen)
	case MutRef, MutView, Array, Slice, Box, Chan:
		if IsIfaceRef(t) {
			return false // as for ref[I] (0051)
		}
		return sendSync(t.Elem, send, seen)
	case Map:
		return sendSync(t.Key, send, seen) && sendSync(t.Elem, send, seen)
	case Struct:
		for _, f := range t.Fields {
			if !sendSync(f.Type, send, seen) {
				return false
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if !sendSync(e, send, seen) {
				return false
			}
		}
	}
	return true
}
func NewFunc(params []*Type, result *Type, owned bool) *Type {
	k := Fn
	if owned {
		k = OwnFn
	}
	return &Type{Kind: k, Params: params, Elem: result}
}

// IsFunc reports whether t is a function value type.
func IsFunc(t *Type) bool {
	t = Under(t)
	return t != nil && (t.Kind == Fn || t.Kind == OwnFn || t.Kind == StaticFn)
}

// IsStaticFn reports whether t's underlying type is a static function
// type func(static, ...) (docs/design/0081-image.md, "Amends 0013 and
// 0048").
func IsStaticFn(t *Type) bool {
	t = Under(t)
	return t != nil && t.Kind == StaticFn
}

// SameSignature reports whether two function types have identical
// parameter and result types.
func SameSignature(a, b *Type) bool {
	if len(a.Params) != len(b.Params) || a.Variadic != b.Variadic || !Identical(a.Elem, b.Elem) {
		return false
	}
	for i := range a.Params {
		if !Identical(a.Params[i], b.Params[i]) {
			return false
		}
	}
	return true
}

func NewTuple(ts ...*Type) *Type {
	if len(ts) == 1 {
		return ts[0]
	}
	return &Type{Kind: Tuple, Elems: ts}
}

// Under returns the underlying type of a named type.
func Under(t *Type) *Type {
	for t != nil && t.Kind == Named {
		t = t.Name.Underlying
	}
	return t
}

func Identical(a, b *Type) bool { return identical(a, b, true) }

// IdenticalIgnoreTags is Identical ignoring struct tags (Go's
// conversion rule; docs/design/0038-type-descriptors.md decision 1).
func IdenticalIgnoreTags(a, b *Type) bool { return identical(a, b, false) }

func identical(a, b *Type, tags bool) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Named:
		// I[a] is not I: a lifetime-free interface never holds a
		// borrowing value (0052 decision 6)
		return a.Name == b.Name && a.LifeIface == b.LifeIface
	case Array:
		return a.Len == b.Len && identical(a.Elem, b.Elem, tags)
	case Ref:
		return a.SyncMark == b.SyncMark && a.Nilable == b.Nilable && identical(a.Elem, b.Elem, tags) // ref[I, sync] (0048 decision 5)
	case MutRef:
		return a.Nilable == b.Nilable && identical(a.Elem, b.Elem, tags) // mut[T, nil] (0058)
	case Slice, Box, View, MutView, Mutex, RWMutex, Once, Cell, Atomic, Rc, Arc, Weak, Maybe, MutMaybe:
		return identical(a.Elem, b.Elem, tags)
	case Guard:
		return a.Excl == b.Excl && a.Src == b.Src && identical(a.Elem, b.Elem, tags)
	case Map:
		return identical(a.Key, b.Key, tags) && identical(a.Elem, b.Elem, tags)
	case Chan:
		return a.Dir == b.Dir && identical(a.Elem, b.Elem, tags)
	case Fn, OwnFn, StaticFn:
		return a.SyncMark == b.SyncMark && SameSignature(a, b)
	case Iface:
		if len(a.Methods) != len(b.Methods) || a.NeedCloneable != b.NeedCloneable || a.LifeIface != b.LifeIface {
			return false
		}
		for i, m := range a.Methods {
			n := b.Methods[i]
			if m.Name != n.Name || m.Mut != n.Mut || !SameSignature(m.Sig, n.Sig) {
				return false
			}
		}
		return true
	case Struct:
		if len(a.Fields) != len(b.Fields) {
			return false
		}
		for i := range a.Fields {
			if a.Fields[i].Name != b.Fields[i].Name || tags && a.Fields[i].Tag != b.Fields[i].Tag || !identical(a.Fields[i].Type, b.Fields[i].Type, tags) {
				return false
			}
		}
		return true
	case Tuple:
		if len(a.Elems) != len(b.Elems) {
			return false
		}
		for i := range a.Elems {
			if !identical(a.Elems[i], b.Elems[i], tags) {
				return false
			}
		}
		return true
	}
	return true // basic kinds
}

func (t *Type) String() string { return t.str((*TypeName).QualName) }

// str renders t with named types written by q.
func (t *Type) str(q func(*TypeName) string) string {
	if t == nil {
		return "<nil>"
	}
	if t.LifeIface {
		// I[a] / I[_] (0052 decision 6)
		u := *t
		u.LifeIface, u.Life = false, nil
		l := "_"
		if t.Life != nil {
			l = t.Life.Name
		}
		return u.str(q) + "[" + l + "]"
	}
	switch t.Kind {
	case Invalid:
		return "invalid type"
	case Bool:
		return "bool"
	case Int:
		return "int"
	case Int8:
		return "int8"
	case Int16:
		return "int16"
	case Int32:
		return "int32"
	case Int64:
		return "int64"
	case Uint:
		return "uint"
	case Uintptr:
		return "uintptr"
	case Uint8:
		return "uint8"
	case Uint16:
		return "uint16"
	case Uint32:
		return "uint32"
	case Uint64:
		return "uint64"
	case Float32:
		return "float32"
	case Float64:
		return "float64"
	case Complex64:
		return "complex64"
	case Complex128:
		return "complex128"
	case String:
		return "string"
	case UntypedInt:
		return "untyped int"
	case UntypedFloat:
		return "untyped float"
	case UntypedComplex:
		return "untyped complex"
	case UntypedRune:
		return "untyped rune"
	case UntypedString:
		return "untyped string"
	case UntypedBool:
		return "untyped bool"
	case UntypedNil:
		return "untyped nil"
	case Named:
		if len(t.LifeArgs) > 0 {
			var as []string
			for _, l := range t.LifeArgs {
				as = append(as, l.Name)
			}
			qn := q(t.Name)
			if t.Name.Origin != nil && strings.HasSuffix(qn, "]") {
				// a generic instance: Iter[int, a] (0026)
				return strings.TrimSuffix(qn, "]") + ", " + strings.Join(as, ", ") + "]"
			}
			return qn + "[" + strings.Join(as, ", ") + "]"
		}
		return q(t.Name)
	case Array:
		return fmt.Sprintf("[%d]%s", t.Len, t.Elem)
	case Slice:
		return "[]" + t.Elem.str(q)
	case Map:
		return "map[" + t.Key.str(q) + "]" + t.Elem.str(q)
	case Chan:
		switch t.Dir {
		case ChanSend:
			return "chan<- " + t.Elem.str(q)
		case ChanRecv:
			return "<-chan " + t.Elem.str(q)
		}
		if t.Elem.Kind == Chan && t.Elem.Dir == ChanRecv {
			return "chan (" + t.Elem.str(q) + ")"
		}
		return "chan " + t.Elem.str(q)
	case WaitGroup:
		return "sync.WaitGroup"
	case CountWG:
		return "sync.CountingWaitGroup"
	case DeferList:
		return "deferred calls"
	case Once:
		if u := t.Elem; u != nil && u.Kind == Struct && len(u.Fields) == 0 {
			return "sync.Once"
		}
		return "once[" + t.Elem.str(q) + "]"
	case Mutex, RWMutex, Cell, Rc, Arc, Weak:
		return map[Kind]string{Mutex: "mutex", RWMutex: "rwmutex", Cell: "cell", Rc: "rc", Arc: "arc", Weak: "weak"}[t.Kind] + "[" + t.Elem.str(q) + "]"
	case Guard:
		name := "guard"
		switch {
		case t.Src == Cell && t.Excl:
			name = "cellmut"
		case t.Src == Cell:
			name = "cellref"
		case !t.Excl:
			name = "rguard"
		}
		return name + "[" + t.Elem.str(q) + "]"
	case Atomic:
		switch t.Elem.Kind {
		case Bool:
			return "atomic.Bool"
		case Int32:
			return "atomic.Int32"
		case Int64:
			return "atomic.Int64"
		case Uint32:
			return "atomic.Uint32"
		}
		return "atomic.Uint64"
	case Box:
		return "*" + t.Elem.str(q)
	case Ref, MutRef, View, MutView, Maybe, MutMaybe:
		ctor := map[Kind]string{Ref: "ref", MutRef: "mut", View: "view", MutView: "mutview", Maybe: "maybe", MutMaybe: "mutmaybe"}[t.Kind]
		if t.Life != nil {
			return ctor + "[" + t.Elem.str(q) + ", " + t.Life.Name + "]"
		}
		if t.SyncMark {
			return ctor + "[" + t.Elem.str(q) + ", sync]"
		}
		if t.Nilable {
			return ctor + "[" + t.Elem.str(q) + ", nil]"
		}
		return ctor + "[" + t.Elem.str(q) + "]"
	case Fn, OwnFn, StaticFn:
		ps := paramStrings(t, q)
		if t.SyncMark {
			ps = append([]string{"sync"}, ps...)
		}
		if t.Kind == StaticFn {
			ps = append([]string{"static"}, ps...)
		}
		s := "func(" + strings.Join(ps, ", ") + ")"
		if t.Kind == OwnFn {
			s = "*" + s
		}
		if t.Elem != nil && !(t.Elem.Kind == Tuple && len(t.Elem.Elems) == 0) {
			s += " " + t.Elem.str(q)
		}
		return s
	case Struct:
		var parts []string
		for _, f := range t.Fields {
			p := f.Name + " " + f.Type.str(q)
			if f.Tag != "" {
				p += " " + strconv.Quote(f.Tag)
			}
			parts = append(parts, p)
		}
		return "struct{" + strings.Join(parts, "; ") + "}"
	case Iface:
		if len(t.Methods) == 0 && !t.NeedCloneable {
			return "any"
		}
		var parts []string
		if t.NeedCloneable {
			parts = append(parts, "cloneable")
		}
		for _, m := range t.Methods {
			parts = append(parts, m.str(q))
		}
		return "interface{" + strings.Join(parts, "; ") + "}"
	case Tuple:
		var parts []string
		for _, e := range t.Elems {
			parts = append(parts, e.str(q))
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	return "?"
}

// String renders a method as written in an interface.
func (m *IMethod) String() string { return m.str((*TypeName).QualName) }

func (m *IMethod) str(q func(*TypeName) string) string {
	var ps []string
	if m.Mut {
		ps = append(ps, "mut")
	}
	ps = append(ps, paramStrings(m.Sig, q)...)
	s := m.Name + "(" + strings.Join(ps, ", ") + ")"
	if r := m.Sig.Elem; r != nil && !(r.Kind == Tuple && len(r.Elems) == 0) {
		s += " " + r.str(q)
	}
	return s
}

// ---- classification predicates ----

func IsInteger(t *Type) bool {
	t = Under(t)
	return t != nil && (t.Kind >= Int && t.Kind <= Uint64 || t.Kind == UntypedInt || t.Kind == UntypedRune)
}
func IsUnsigned(t *Type) bool {
	t = Under(t)
	return t != nil && t.Kind >= Uint && t.Kind <= Uint64
}
func IsFloat(t *Type) bool {
	t = Under(t)
	return t != nil && (t.Kind == Float32 || t.Kind == Float64 || t.Kind == UntypedFloat)
}

// IsComplex reports whether t is complex64, complex128 or an untyped complex
// constant (docs/design/0053-complex-numbers.md).
func IsComplex(t *Type) bool {
	t = Under(t)
	return t != nil && (t.Kind == Complex64 || t.Kind == Complex128 || t.Kind == UntypedComplex)
}
func IsNumeric(t *Type) bool { return IsInteger(t) || IsFloat(t) || IsComplex(t) }
func IsString(t *Type) bool {
	t = Under(t)
	return t != nil && (t.Kind == String || t.Kind == UntypedString)
}
func IsBoolean(t *Type) bool {
	t = Under(t)
	return t != nil && (t.Kind == Bool || t.Kind == UntypedBool)
}
func IsUntyped(t *Type) bool { return t != nil && t.Kind >= UntypedInt && t.Kind <= UntypedNil }
func IsBasic(t *Type) bool {
	t = Under(t)
	return t != nil && t.Kind >= Bool && t.Kind <= String
}

// IsRef reports whether t is a reference type (ref, mut, view, mutview,
// borrowing func):
// non-owning, checked by the borrow checker, never stored in aggregates.
func IsRef(t *Type) bool {
	return t != nil && (t.Kind == Ref || t.Kind == MutRef || t.Kind == View || t.Kind == MutView || t.Kind == Fn)
}

// IsView reports whether t is view[T] or mutview[T].
func IsView(t *Type) bool { return t != nil && (t.Kind == View || t.Kind == MutView) }

// SharedRef reports whether t is a shared (read-only) reference type.
func SharedRef(t *Type) bool { return t != nil && (t.Kind == Ref || t.Kind == View) }

// ViewTarget returns the type of the elements a view designates when it is
// dereferenced in the IR (*v): a slice of its element type.
func ViewTarget(t *Type) *Type { return NewSlice(t.Elem) }

// Default returns the default type of an untyped constant type.
func Default(t *Type) *Type {
	switch t.Kind {
	case UntypedInt:
		return TInt
	case UntypedFloat:
		return TFloat64
	case UntypedComplex:
		return TComplex128
	case UntypedRune:
		return TInt32
	case UntypedString:
		return TString
	case UntypedBool:
		return TBool
	}
	return t
}

// IsCopy reports whether values of t are implicitly copied on assignment.
// Copy types: scalars, ref[T], and arrays/structs of Copy types without Drop.
func IsCopy(t *Type) bool {
	switch t.Kind {
	case Named:
		if t.Name.HasDrop() {
			return false
		}
		return IsCopy(t.Name.Underlying)
	case Bool, Int, Int8, Int16, Int32, Int64, Uint, Uintptr, Uint8, Uint16, Uint32, Uint64, Float32, Float64, Complex64, Complex128,
		UntypedInt, UntypedFloat, UntypedComplex, UntypedRune, UntypedBool:
		return true
	case Ref, View:
		return true
	case StaticFn:
		return true // a code pointer (0081)
	case Array:
		return IsCopy(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if !IsCopy(f.Type) {
				return false
			}
		}
		return true
	case Tuple:
		for _, e := range t.Elems {
			if !IsCopy(e) {
				return false
			}
		}
		return true
	}
	return false
}

// OwnsNothing reports whether values of t own nothing and borrow
// nothing: Copy types without references (numbers, bools, and structs
// and arrays of them). A slice of such elements can be resized up to
// its capacity (0066 decision 1).
func OwnsNothing(t *Type) bool {
	switch t.Kind {
	case Named:
		return !t.Name.HasDrop() && OwnsNothing(t.Name.Underlying)
	case Bool, Int, Int8, Int16, Int32, Int64, Uint, Uintptr, Uint8, Uint16, Uint32, Uint64, Float32, Float64, Complex64, Complex128:
		return true
	case Array:
		return OwnsNothing(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if !OwnsNothing(f.Type) {
				return false
			}
		}
		return true
	}
	return false
}

// HasUserDrop reports whether destroying a value of t runs a user Drop
// method (of t or of a field/element).
func HasUserDrop(t *Type) bool { return hasUserDrop(t, nil) }

// hasUserDrop is HasUserDrop; seen holds the named types being examined,
// so a recursive type (a box of itself) is visited once.
func hasUserDrop(t *Type, seen map[*TypeName]bool) bool {
	if t.LifeIface {
		// I[a]: its dynamic value may have a Drop using the loans
		// (0052 decision 6; as Rust's drop check of Box<dyn I + 'a>)
		return true
	}
	switch t.Kind {
	case WaitGroup, Guard:
		return true // destruction waits / unlocks (uses the loans)
	case Named:
		if t.Name.HasDrop() {
			return true
		}
		if seen[t.Name] {
			return false // already being examined further up
		}
		if seen == nil {
			seen = map[*TypeName]bool{}
		}
		seen[t.Name] = true
		return hasUserDrop(t.Name.Underlying, seen)
	case Array, Mutex, RWMutex, Once, Cell, Box:
		// a box of a borrowing struct destroys it (0052 decision 5)
		return hasUserDrop(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if hasUserDrop(f.Type, seen) {
				return true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if hasUserDrop(e, seen) {
				return true
			}
		}
	}
	return false
}

// NeedsDrop reports whether destroying a value of t has an effect.
func NeedsDrop(t *Type) bool {
	switch t.Kind {
	case Named:
		return t.Name.HasDrop() || NeedsDrop(t.Name.Underlying)
	case String, Slice, Box, OwnFn, Iface, Map, Chan, WaitGroup, Guard, Rc, Arc, Weak, Maybe, MutMaybe:
		return true
	case Array, Mutex, RWMutex, Once, Cell:
		return NeedsDrop(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if NeedsDrop(f.Type) {
				return true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if NeedsDrop(e) {
				return true
			}
		}
	}
	return false
}

// Zeroable reports whether t has a zero value (used by var declarations,
// make, new and take). References and types with Drop have none.
func Zeroable(t *Type) bool {
	if IsNilable(t) {
		return true // nil (0058)
	}
	switch t.Kind {
	case Named:
		if t.Name.Archetype && t.Name.Bound != nil && t.Name.Bound.Zeroable {
			return true // a type parameter constrained by zeroable (0072 decision 9)
		}
		return !t.Name.HasDrop() && Zeroable(t.Name.Underlying)
	case Ref, MutRef, View, MutView, Fn, Tuple, Guard:
		return false
	case Array, Mutex, RWMutex, Once, Cell:
		return Zeroable(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if !Zeroable(f.Type) {
				return false
			}
		}
	}
	return true
}

// Cloneable reports whether clone(x) is defined for t.
// NotCloneableWhy explains why Cloneable(t) is false, for diagnostics.
func NotCloneableWhy(t *Type) string {
	return notCloneableWhy(t, map[*TypeName]bool{})
}

func notCloneableWhy(t *Type, seen map[*TypeName]bool) string {
	if t.LifeIface {
		return t.String() + " holds references"
	}
	switch t.Kind {
	case Named:
		if seen[t.Name] {
			return ""
		}
		seen[t.Name] = true
		if t.Name.HasDrop() {
			return t.String() + " has a Drop method"
		}
		if t.Name.IsBorrowing() {
			return t.String() + " holds references"
		}
		return notCloneableWhy(t.Name.Underlying, seen)
	case MutRef:
		return "it holds an exclusive reference"
	case Iface:
		if !t.NeedCloneable {
			return "interface " + t.String() + " is not cloneable"
		}
	case Fn, OwnFn:
		return "it holds a func value"
	case Tuple, WaitGroup, CountWG, Mutex, RWMutex, Once, Cell, Guard, Atomic, Maybe, MutMaybe:
		return "it holds a " + t.String()
	case Array, Slice, Box, View, MutView:
		return notCloneableWhy(t.Elem, seen)
	case Map:
		if w := notCloneableWhy(t.Key, seen); w != "" {
			return w
		}
		return notCloneableWhy(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if w := notCloneableWhy(f.Type, seen); w != "" {
				return w
			}
		}
	}
	return ""
}

func Cloneable(t *Type) bool { return cloneable(t, map[*TypeName]bool{}) }

// stdCloneableParam reports whether tn is a type parameter of the
// standard library constrained by an interface that embeds cloneable:
// clone(x) is allowed on it there (every type argument is checked to be
// cloneable), so maps.Copy and maps.Insert can clone values of any
// cloneable type (docs/design/0071-maps-rest.md decisions 2-3). User code
// keeps 0039's rule (an open question there): T is not cloneable.
func stdCloneableParam(tn *TypeName) bool {
	return tn.Archetype && tn.Bound != nil && tn.Bound.Cloneable && tn.Pkg != nil && tn.Pkg.Std
}

// cloneable is Cloneable with a guard for types that contain themselves
// through slices, boxes or maps (a revisited type is assumed cloneable:
// whether it is depends only on its other components).
func cloneable(t *Type, seen map[*TypeName]bool) bool {
	if t.LifeIface {
		return false // I[a] holds borrowed data (0052 decision 6)
	}
	switch t.Kind {
	case Named:
		if seen[t.Name] {
			return true
		}
		seen[t.Name] = true
		if stdCloneableParam(t.Name) {
			return true
		}
		return !t.Name.HasDrop() && !t.Name.IsBorrowing() && cloneable(t.Name.Underlying, seen)
	case Iface:
		return t.NeedCloneable // 0039: a cloneable interface's dynamic types are
	case MutRef, Tuple, Fn, OwnFn, WaitGroup, CountWG, Mutex, RWMutex, Once, Cell, Guard, Atomic, Maybe, MutMaybe:
		return false
	case Chan, Rc, Arc, Weak:
		return true // another handle to the same channel / shared value
	case Array, Slice, Box, View, MutView:
		return cloneable(t.Elem, seen)
	case Map:
		return cloneable(t.Key, seen) && cloneable(t.Elem, seen)
	case Struct:
		for _, f := range t.Fields {
			if !cloneable(f.Type, seen) {
				return false
			}
		}
	}
	return true
}

// Comparable reports whether == is defined (scalars and strings only in v1;
// boxes and slices may be compared to nil, handled separately).
func Comparable(t *Type) bool {
	u := Under(t)
	return IsBasic(u) || IsUntyped(u)
}

// ComparableValue reports whether == and != are defined on values of
// type t: booleans, numbers and strings, and arrays and structs of
// those without Drop (the map-key set; docs/design/0063-translator-
// corpus-gaps-2.md decision 6).
func ComparableValue(t *Type) bool {
	return Comparable(t) || IsAggregate(t) && Hashable(t)
}

// IsAggregate reports whether t's underlying type is an array or a
// struct.
func IsAggregate(t *Type) bool {
	if t.Kind == Named && t.Name.Archetype {
		return false // a type parameter
	}
	u := Under(t)
	return u != nil && (u.Kind == Array || u.Kind == Struct)
}

// NotComparableWhy names the part of array or struct type t that is not
// comparable: "field f has type []int", "element type map[K]V", "T has
// a destructor"; "" when t is comparable.
func NotComparableWhy(t *Type) string {
	if t.Kind == Named && t.Name.HasDrop() {
		return t.String() + " has a destructor"
	}
	u := Under(t)
	switch {
	case u == nil:
		return ""
	case u.Kind == Array:
		if Hashable(u.Elem) {
			return ""
		}
		if IsAggregate(u.Elem) {
			if why := NotComparableWhy(u.Elem); why != "" {
				return "element type " + u.Elem.String() + ": " + why
			}
		}
		return "element type " + u.Elem.String()
	case u.Kind == Struct:
		for _, f := range u.Fields {
			if Hashable(f.Type) {
				continue
			}
			if IsAggregate(f.Type) {
				if why := NotComparableWhy(f.Type); why != "" {
					return "field " + f.Name + " (type " + f.Type.String() + "): " + why
				}
			}
			return "field " + f.Name + " has type " + f.Type.String()
		}
	}
	return ""
}

// Hashable reports whether t can be a map key: booleans, numbers, strings,
// and arrays/structs of hashable types without Drop.
func Hashable(t *Type) bool {
	switch t.Kind {
	case Named:
		return !t.Name.HasDrop() && Hashable(t.Name.Underlying)
	case Array:
		return Hashable(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if !Hashable(f.Type) {
				return false
			}
		}
		return true
	}
	return IsBasic(t)
}

// IsMap reports whether t is a map type.
func IsMap(t *Type) bool {
	u := Under(t)
	return u != nil && u.Kind == Map
}

func IsOrdered(t *Type) bool { return IsInteger(t) || IsFloat(t) || IsString(t) }

// StructOf returns the struct type underlying t, or nil.
func StructOf(t *Type) *Type {
	u := Under(t)
	if u != nil && u.Kind == Struct {
		return u
	}
	return nil
}

// FieldIndex finds a field by name.
func (t *Type) FieldIndex(name string) int {
	for i, f := range t.Fields {
		if f.Name == name {
			return i
		}
	}
	return -1
}

// paramStrings renders the parameter types of a function type, the last
// as ...T when it is variadic.
func paramStrings(t *Type, q func(*TypeName) string) []string {
	var ps []string
	for i, p := range t.Params {
		if t.Variadic && i == len(t.Params)-1 && p.Elem != nil {
			ps = append(ps, "..."+p.Elem.str(q))
			continue
		}
		ps = append(ps, p.str(q))
	}
	return ps
}

// WithOwned returns the function type t as a borrowing (owned=false) or
// owning closure type, keeping its variadic flag.
func WithOwned(t *Type, owned bool) *Type {
	f := NewFunc(t.Params, t.Elem, owned)
	f.Variadic = t.Variadic
	f.SyncMark = t.SyncMark
	return f
}
