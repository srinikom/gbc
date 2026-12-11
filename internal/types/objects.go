package types

import (
	"go/ast"
	"go/constant"
	"go/token"
)

// Object is a named language entity: *Var, *Const, *TypeName, *Func,
// *Builtin or *PkgName.
type Object interface{ objName() string }

// Var is a local variable, parameter or receiver.
type Var struct {
	Name   string
	Type   *Type
	Pos    token.Pos
	ID     int
	Param  bool
	Result bool  // a named result (docs/design/0020-named-results.md)
	Owner  *Func // function (or function literal) declaring the variable

	// Package-level variables (docs/design/0013-packages.md).
	Global bool
	Pkg    *Package
	spec   *globalSpec
	// NoValue: a local declared with var and no value (var f T).
	NoValue bool
	// Registry: a //gbc:registry global, written only during package
	// initialization by its registration functions
	// (docs/design/0059-package-init-order.md decision 4).
	Registry bool
	// FnPtr: a package-level variable of function type (or holding
	// function values) whose initializer stores only named functions and
	// capture-free literals: every function value in it is a plain code
	// pointer with no environment, callable through a shared reference
	// (docs/design/0013-packages.md, M91 amendment; the human's decision,
	// 2026-12-06).
	FnPtr bool
	// LockedFn: an exported standard-library global mutex[F] of a
	// function type (flag.Usage), set by other packages only to named
	// functions and capture-free literals (checkLockedFnUses;
	// docs/design/0072-translator-corpus-gaps-4.md decision 7a); or a
	// user package's global mutex[F], exported or not, every use of
	// which, in its own package too, is one of those forms (a function
	// hook, docs/design/0074-globals-written-after-start.md decision 4).
	LockedFn bool
	// Sentinel: a global of type error initialized by errors.New or
	// fmt.Errorf; using it by value makes a copy with the same identity
	// (docs/design/0014-stdlib.md).
	Sentinel bool
}

// QualName is the variable's name, qualified by its package outside main.
func (v *Var) QualName() string { return qualify(v.Pkg, v.Name) }

type Const struct {
	Name string
	Type *Type
	Val  constant.Value
	Pos  token.Pos
}

// RecvKind describes how a method takes its receiver.
type RecvKind int

const (
	RecvNone  RecvKind = iota
	RecvValue          // (x T): copy or move
	RecvRef            // (x ref[T])
	RecvMut            // (x mut[T])
)

type Func struct {
	Name     string
	Recv     *Var
	RecvKind RecvKind
	RecvBase *TypeName
	// GoValue: a ref receiver lowered from a Go value receiver
	// (/*gbc:value*/ in the receiver list): in the value's method set for
	// fmt's String and Error, as in Go (the call only borrows the value).
	GoValue bool
	Params  []*Var
	Results []*Type
	Decl    *ast.FuncDecl
	Pos     token.Pos
	ID      int

	// Function literals (closures).
	Lit      *ast.FuncLit
	Parent   *Func  // enclosing function
	Captures []*Var // captured variables of enclosing functions, in first-use order
	Owned    bool   // &func literal: captures are moved into a heap environment
	Deferred bool   // literal called directly by a defer statement (may call recover)
	// Self: the variable a recursive closure is assigned to (var f T;
	// f = func...{ f(...) }); calls of it in the body are CallSelf, and it
	// is not a capture (docs/design/0032-shared-closures.md decision 3).
	Self *Var

	// Lifes are the lifetimes in scope in the signature and body: declared
	// type parameters and those introduced by the receiver type.
	Lifes map[string]*Lifetime

	// ResultVars are the named results (docs/design/0020-named-results.md),
	// nil when the results are unnamed.
	ResultVars []*Var

	// Variadic: the last parameter was declared ...T and has type view[T]
	// (docs/design/0019-variadics.md).
	Variadic bool

	Pkg  *Package // declaring package
	Init bool     // a package's func init() or its variable initializer
	// Registers: the registries (Var.Registry) this registration
	// function writes (0059 decision 4), in declaration order.
	Registers []*Var
	Extern    bool // stdlib function implemented in the C runtime (gbc_std_<pkg>_<name>)

	// Call sites (M52 T3; 0040 "Call sites"): a CallSite function
	// receives a hidden argument, the position ("file.go:line") of the
	// call, like Rust's #[track_caller]. It is declared by a
	// //gbc:callsite comment in the standard library, which also
	// declares Site, a ref[string] variable named callsite in the body;
	// any declared function that calls a Helper function (//gbc:helper:
	// testing's Helper methods) becomes a CallSite function too, and
	// passes its own call site on to the CallSite functions it calls.
	CallSite bool
	Site     *Var
	Helper   bool

	// Static (M99 T12, docs/design/0078-os-net-http-slog-coverage.md
	// decision 8): //gbc:static name: why, on a standard-library
	// function, names a parameter whose argument the function keeps in a
	// package-level variable; the borrow checker rejects an argument that
	// holds a borrow of a local ("why" explains it). Keyed by parameter
	// name.
	Static map[string]string

	// Generics (docs/design/0023-generics.md). Generic is set on a generic
	// function (never lowered: only its instances are); an instance has
	// Origin, TArgs and TScope (the scope binding the type parameters).
	// Archetype instances (type arguments standing for "any type
	// satisfying the constraint") are checked but never compiled.
	Generic   *GenericFunc
	Origin    *Func
	TArgs     []*Type
	TScope    *Scope
	Archetype bool
	InstPos   token.Pos     // where the instance was first requested
	Source    *ast.FuncDecl // an instance's generic declaration

	refs refSet // package-level variables and functions the body names
}

// HasNamedLifetimes reports whether a parameter or result names a
// lifetime (docs/design/0008-lifetimes.md).
func (f *Func) HasNamedLifetimes() bool {
	set := map[*Lifetime]bool{}
	for _, p := range f.Params {
		Lifetimes(p.Type, set)
	}
	for _, r := range f.Results {
		Lifetimes(r, set)
	}
	return len(set) > 0
}

// RecvSharesLifetimes reports whether f's receiver is mut[S[...]] for a
// borrowing struct S with several lifetimes that names one of them in
// two positions: the method may then exchange data between those
// positions, which the borrow checker learns only from a direct call
// (docs/design/0049-per-field-lifetimes.md).
func (f *Func) RecvSharesLifetimes() bool {
	if f.Recv == nil || f.Recv.Type == nil || f.Recv.Type.Kind != MutRef {
		return false
	}
	e := f.Recv.Type.Elem
	if e == nil || e.Kind != Named || len(e.LifeArgs) < 2 {
		return false
	}
	seen := map[*Lifetime]bool{}
	for _, l := range e.LifeArgs {
		if seen[l] {
			return true
		}
		seen[l] = true
	}
	return false
}

// Body returns the function body.

func (f *Func) Body() *ast.BlockStmt {
	if f.Lit != nil {
		return f.Lit.Body
	}
	return f.Decl.Body
}

// Sig returns the function's type as a value of kind Fn.
func (f *Func) Sig() *Type {
	var ps []*Type
	for _, p := range f.Params {
		ps = append(ps, p.Type)
	}
	t := NewFunc(ps, f.Result(), false)
	t.Variadic = f.Variadic
	return t
}

// encloses reports whether f is a strict ancestor of g.
func (f *Func) encloses(g *Func) bool {
	for p := g.Parent; p != nil; p = p.Parent {
		if p == f {
			return true
		}
	}
	return false
}

// Result returns the call's result type: TVoid, the single result, or a tuple.
func (f *Func) Result() *Type {
	switch len(f.Results) {
	case 0:
		return TVoid
	case 1:
		return f.Results[0]
	}
	return &Type{Kind: Tuple, Elems: f.Results}
}

// FullName is a stable, human readable name (Type.Method or func).
func (f *Func) FullName() string {
	if f.RecvBase != nil {
		return f.RecvBase.QualName() + "." + f.Name
	}
	return qualify(f.Pkg, f.Name)
}

type Builtin struct{ Name string }

type PkgName struct {
	Name, Path string
	Pkg        *Package // a package of the program (nil: compiler-provided)
}

func (o *Var) objName() string      { return o.Name }
func (o *Const) objName() string    { return o.Name }
func (o *TypeName) objName() string { return o.Name }
func (o *Func) objName() string     { return o.Name }
func (o *Builtin) objName() string  { return o.Name }
func (o *PkgName) objName() string  { return o.Name }

type Scope struct {
	parent *Scope
	objs   map[string]Object
}

func NewScope(parent *Scope) *Scope { return &Scope{parent: parent, objs: map[string]Object{}} }

func (s *Scope) Lookup(name string) Object {
	for ; s != nil; s = s.parent {
		if o, ok := s.objs[name]; ok {
			return o
		}
	}
	return nil
}

func (s *Scope) Insert(name string, o Object) Object {
	if prev, ok := s.objs[name]; ok {
		return prev
	}
	s.objs[name] = o
	return nil
}

var universe *Scope

func init() {
	universe = NewScope(nil)
	for name, t := range map[string]*Type{
		"bool": TBool, "int": TInt, "int8": TInt8, "int16": TInt16, "int32": TInt32, "int64": TInt64,
		"uint": TUint, "uintptr": TUintptr, "uint8": TUint8, "uint16": TUint16, "uint32": TUint32, "uint64": TUint64,
		"float32": TFloat32, "float64": TFloat64, "complex64": TComplex64, "complex128": TComplex128, "string": TString, "byte": TUint8, "rune": TInt32,
	} {
		universe.Insert(name, &TypeName{Name: name, Underlying: t, typ: t, resolved: true})
	}
	errIface := &Type{Kind: Iface, Methods: []*IMethod{{Name: "Error", Sig: NewFunc(nil, TString, false)}}}
	universe.Insert("error", &TypeName{Name: "error", Underlying: errIface, resolved: true})
	universe.Insert("any", &TypeName{Name: "any", Underlying: TAny, typ: TAny, resolved: true})
	cmpIface := &Type{Kind: Iface, NeedComparable: true}
	universe.Insert("comparable", &TypeName{Name: "comparable", Underlying: cmpIface, typ: cmpIface, resolved: true})
	copyIface := &Type{Kind: Iface, NeedCopyable: true}
	universe.Insert("copyable", &TypeName{Name: "copyable", Underlying: copyIface, typ: copyIface, resolved: true})
	zeroIface := &Type{Kind: Iface, NeedZeroable: true}
	universe.Insert("zeroable", &TypeName{Name: "zeroable", Underlying: zeroIface, typ: zeroIface, resolved: true})
	cloneIface := &Type{Kind: Iface, NeedCloneable: true}
	universe.Insert("cloneable", &TypeName{Name: "cloneable", Underlying: cloneIface, typ: cloneIface, resolved: true})
	universe.Insert("true", &Const{Name: "true", Type: TUBool, Val: constant.MakeBool(true)})
	universe.Insert("false", &Const{Name: "false", Type: TUBool, Val: constant.MakeBool(false)})
	universe.Insert("nil", &Const{Name: "nil", Type: TUNil})
	for _, b := range []string{"len", "cap", "append", "make", "new", "panic", "print", "println",
		"mut", "ref", "take", "clone", "min", "max", "copy", "view", "mutview", "maybe", "mutmaybe", "delete", "split", "recover", "close", "clear",
		"mutex", "rwmutex", "once", "cell", "rc", "arc", "weak", "complex", "real", "imag"} {
		universe.Insert(b, &Builtin{Name: b})
	}
}

// Mode classifies an expression.
type Mode int

const (
	NoValue  Mode = iota
	Value         // rvalue
	Variable      // addressable place
	Constant
	TypeExpr
	BuiltinMode
	PackageMode
	FuncMode
)

// TV records the checked type and mode of an expression.
type TV struct {
	Mode Mode
	Type *Type
	Val  constant.Value
}

type CallKind int

const (
	CallFunc CallKind = iota
	CallMethod
	CallBuiltin
	CallConversion
	CallFmt   // fmt.Println and friends
	CallValue // call of a function value (closure or func variable)
	CallIface // interface method call (dynamic dispatch)
	CallWG    // wg.Go(func() {...}) or wg.Wait() on a sync.WaitGroup local
	// CallSync is a method of a mutex, rwmutex, cell, atomic or weak
	// value (Recv, Name, ElemTyp: the receiver's underlying type), or a
	// guard's Unlock/RUnlock/Release (ElemTyp: the guard type).
	CallSync
	// CallSelf is a recursive closure's call of itself (Func: the
	// literal, Sig: its type; 0032 decision 3).
	CallSelf
)

type CallInfo struct {
	Kind    CallKind
	Func    *Func
	Name    string   // builtin or fmt function name
	Recv    ast.Expr // receiver expression for methods
	Conv    *Type    // target type for conversions
	ElemTyp *Type    // make/new element type
	Sig     *Type    // CallValue, CallIface: the callee's function type
	Iface   *Type    // CallIface: the static interface type
	Index   int      // CallIface: method index in Under(Iface).Methods
	Mut     bool     // CallIface: mutating method
	WG      *Var     // CallWG: the WaitGroup variable
	Params  []*Type  // sort/slices built-ins: the parameter types (generic.go)
	// Spread: the call passes s... (a variadic function or fmt; 0019).
	Spread bool
	// DynFormat: fmt.Printf-like call whose format is not a constant.
	DynFormat bool
	// Wrap: for fmt.Errorf, the index of the %w operand after the format
	// (-1: none; docs/design/0028-error-wrapping.md).
	Wrap int
}

// MultiArg describes the argument of f(g()) when g has several results:
// the operands of f are the identifiers Args, each denoting the variable
// in Vars that holds one result of Call until the end of the statement.
type MultiArg struct {
	Call ast.Expr // g(...), as written (possibly parenthesized)
	Type *Type    // its result tuple
	Args []*ast.Ident
	Vars []*Var
}

// CallArgs returns the operands of call e: its arguments, or the results
// of its only argument f(g()) (MultiArgs).
func (info *Info) CallArgs(e *ast.CallExpr) []ast.Expr {
	if m := info.MultiArgs[e]; m != nil {
		args := make([]ast.Expr, len(m.Args))
		for i, a := range m.Args {
			args[i] = a
		}
		return args
	}
	return e.Args
}

// RecvInfo describes a channel receive <-ch (docs/design/0010-concurrency.md).
type RecvInfo struct {
	Chan    *Type // the channel type (underlying, references stripped)
	CommaOk bool  // v, ok := <-ch
}

// MethodVal describes a method value x.M (docs/design/0006).
type MethodVal struct {
	Func  *Func // concrete method, or nil for an interface method
	Iface *Type // interface type (interface method values)
	Index int   // interface method index
	Mut   bool  // the receiver is borrowed exclusively
	Owned bool  // &x.M: the receiver moves into the closure
	Sig   *Type // kind Fn
}

// Name returns a readable name of the method.
func (mv *MethodVal) Name() string {
	if mv.Func != nil {
		return mv.Func.FullName()
	}
	return mv.Iface.String() + "." + Under(mv.Iface).Methods[mv.Index].Name
}

// AssertInfo describes a type assertion x.(T) (docs/design/0005).
type AssertInfo struct {
	Iface   *Type // static interface type of x
	Target  *Type // asserted type (boxes stripped: x.(*T) is x.(T))
	Mut     bool  // result is mut[Target] (x is mut[I])
	CommaOk bool  // v, ok := x.(T)
}

// TypeSwitchInfo describes a type switch.
type TypeSwitchInfo struct {
	Iface *Type
	Mut   bool
	Cases [][]*Type // per clause; a nil entry is the nil case; nil list is default; an AnySlot type is case *any over a mut[any] (the variable itself)
	Vars  []*Var    // per clause binding (nil without a binding)
}

// Info is the output of type checking.
type Info struct {
	Types map[ast.Expr]TV
	Defs  map[*ast.Ident]Object
	Uses  map[*ast.Ident]Object
	Calls map[*ast.CallExpr]*CallInfo
	// MultiArgs: calls f(g()) whose only argument has several results
	// (docs/design/0024-go-compat-gaps.md).
	MultiArgs map[*ast.CallExpr]*MultiArg
	Fields    map[*ast.SelectorExpr]int // field index for field selections
	Implicit  map[ast.Node]*Var         // vars declared without an identifier (unused today)
	Asserts   map[*ast.TypeAssertExpr]*AssertInfo
	Switches  map[*ast.TypeSwitchStmt]*TypeSwitchInfo
	ErrorsNew *Func // prelude constructor behind errors.New / fmt.Errorf
	ErrorWrap *Func // prelude constructor behind fmt.Errorf with %w (0028)
	// Prelude support for error identity (docs/design/0014-stdlib.md).
	ErrorCopy    *Func     // copy of a sentinel error
	ErrorsIs     *Func     // errors.Is
	ErrorsUnwrap *Func     // errors.Unwrap (0028)
	ErrorsAsWalk *Func     // the chain walk of errors.As[T] (0028)
	ErrorString  *TypeName // dynamic type of errors.New values
	WrapError    *TypeName // dynamic type of fmt.Errorf values with %w (0028)
	SyncMap      *TypeName // sync.Map, declared by the prelude (0072 decision 5)
	SyncMapUsed  bool      // a package names sync.Map: keys of more types get == (codegen)
	// RuntimeErrorNew makes the error recovered from a runtime error.
	RuntimeErrorNew *Func
	// fmt.Fprint* (docs/design/0015-stdlib-io.md): write the formatted
	// text to a ref[writer] / mut[mutWriter].
	Fprint, FprintMut *Func
	// FmtValues: the prelude functions fmt.Name stands for as a value
	// (0032 decision 4)
	FmtValues  map[string]*Func
	MethodVals map[*ast.SelectorExpr]*MethodVal
	MapIndex   map[*ast.IndexExpr]*MapIndex
	Recvs      map[*ast.UnaryExpr]*RecvInfo
	Funcs      []*Func                // in source order, including methods
	Lits       map[*ast.FuncLit]*Func // function literals
	// BorrowTemps: &e inserted for a ...ref[I] argument whose operand is
	// a temporary (a call result, nil): the IR materializes it in a
	// temporary of this type for the statement and borrows that (0032
	// decision 5).
	BorrowTemps map[*ast.UnaryExpr]*Type
	// LitIndex: the index of each element of a slice or array literal
	// with keyed elements (0033 decision 2), in source order.
	LitIndex map[*ast.CompositeLit][]int64
	// FuncPrologue: declarations generated for a function (the records of
	// deferred calls in range-over-func loop bodies, rangefunc.go),
	// lowered at the start of its body
	FuncPrologue map[*Func][]ast.Stmt
	// ValueBorrows: every &e inserted for a ...ref[I] argument.
	ValueBorrows map[*ast.UnaryExpr]bool
	// LoopDefers holds the defer statements that may run more than once
	// per call (in a for/range loop or a loop formed by goto); their
	// functions keep a run-time deferred-call list (0022).
	LoopDefers map[*ast.DeferStmt]bool
	FuncVals   map[*ast.Ident]*Func // named functions used as values
	TypeNames  []*TypeName          // in source order
	Main       *Func
	// Packages of the program in initialization order (main last).
	Packages []*Package
	// SyncConvs: function literals and local variables converted to a
	// thread-safe function type func(sync, ...) (0048 decision 3d); the
	// borrow checker checks their environments.
	SyncConvs map[ast.Expr]bool
	// MaybeReslices: assignments s.f = s.f[lo:hi] re-slicing a maybe
	// field in place, keeping its state (0052 decision 4b).
	MaybeReslices map[*ast.AssignStmt]bool
	// Resizes: re-slices s[:hi] of an owned slice of plain elements that
	// resize s in place up to its capacity (s = s[:hi], return s[:hi];
	// docs/design/0066-translator-corpus-gaps-3.md decision 1).
	Resizes map[*ast.SliceExpr]bool
	// SpreadClones: append(dst, clone(src)...) of elements that are not
	// Copy: each element of src is cloned into dst, src is only read
	// (0066 decision 2).
	SpreadClones map[*ast.CallExpr]bool
}

// MapIndex describes a map index expression m[k] (docs/design/0007-maps.md).
type MapIndex struct {
	Map     *Type // the map type (underlying)
	KeyRef  bool  // the key has type ref[K]/mut[K] (lookups only, or Copy K)
	CommaOk bool  // v, ok := m[k] or r, ok := &m[k]
}

func (in *Info) TypeOf(e ast.Expr) *Type {
	if tv, ok := in.Types[e]; ok {
		return tv.Type
	}
	return nil
}

// ObjectOf returns the object an identifier defines or uses.
func (in *Info) ObjectOf(id *ast.Ident) Object {
	if o := in.Defs[id]; o != nil {
		return o
	}
	return in.Uses[id]
}

// universeCloneable is the predeclared cloneable marker (0039).
func universeCloneable() *TypeName {
	tn, _ := universe.Lookup("cloneable").(*TypeName)
	return tn
}
