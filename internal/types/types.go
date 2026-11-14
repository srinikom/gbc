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
	Uint8
	Uint16
	Uint32
	Uint64
	Float64
	String
	UntypedInt
	UntypedFloat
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
	Tuple // multiple results; zero-length tuple is "no value"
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
	Params  []*Type    // Fn, OwnFn (result in Elem: TVoid, a type, or a tuple)
	Methods []*IMethod // Iface, sorted by name
	Name    *TypeName
	// Raw marks a ref/mut of an interface represented as a plain pointer
	// to the interface variable (IR closure-capture parameters) instead of
	// a copy of the {data, vt} pair.
	Raw bool
	// Life is the lifetime of a reference (Ref, MutRef, View, MutView);
	// nil when elided (docs/design/0008-lifetimes.md).
	Life *Lifetime
	// LifeArgs instantiates a borrowing struct (Named); nil when elided.
	LifeArgs []*Lifetime
	// Dir restricts a channel type to sending or receiving.
	Dir ChanDir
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
	switch t.Kind {
	case Ref, MutRef, View, MutView, Fn, WaitGroup:
		return true
	case Named:
		return t.Name.IsBorrowing()
	case Array:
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
	switch t.Kind {
	case Ref, MutRef, View, MutView:
		if t.Life != nil {
			set[t.Life] = true
		} else {
			elided = true
		}
		if Lifetimes(t.Elem, set) {
			elided = true
		}
	case Fn:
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
	case Array:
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
}

// IsIface reports whether t is an (owned) interface type.
func IsIface(t *Type) bool {
	u := Under(t)
	return u != nil && u.Kind == Iface
}

// IsIfaceRef reports whether t is ref[I] or mut[I] for an interface I.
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
	Name  string
	Type  *Type
	Pos   token.Pos
	Index int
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
	typ        *Type

	resolved bool
	cyclic   bool // contains itself by value (invalid)
}

func (tn *TypeName) Type() *Type {
	if tn.typ == nil {
		tn.typ = &Type{Kind: Named, Name: tn}
	}
	return tn.typ
}

// HasDrop reports whether the type declares a user destructor.
func (tn *TypeName) HasDrop() bool { _, ok := tn.Methods["Drop"]; return ok }

var (
	Typ = map[Kind]*Type{}

	TBool    = basic(Bool)
	TInt     = basic(Int)
	TInt8    = basic(Int8)
	TInt16   = basic(Int16)
	TInt32   = basic(Int32)
	TInt64   = basic(Int64)
	TUint    = basic(Uint)
	TUint8   = basic(Uint8)
	TUint16  = basic(Uint16)
	TUint32  = basic(Uint32)
	TUint64  = basic(Uint64)
	TFloat64 = basic(Float64)
	TString  = basic(String)
	TUInt    = basic(UntypedInt)
	TUFloat  = basic(UntypedFloat)
	TURune   = basic(UntypedRune)
	TUString = basic(UntypedString)
	TUBool   = basic(UntypedBool)
	TUNil    = basic(UntypedNil)
	TInvalid = basic(Invalid)
	// TAny is the empty interface any (the type of recover()).
	TAny  = &Type{Kind: Iface}
	TVoid = &Type{Kind: Tuple}
)

func basic(k Kind) *Type { t := &Type{Kind: k}; Typ[k] = t; return t }

func NewSlice(e *Type) *Type           { return &Type{Kind: Slice, Elem: e} }
func NewArray(e *Type, n int64) *Type  { return &Type{Kind: Array, Elem: e, Len: n} }
func NewBox(e *Type) *Type             { return &Type{Kind: Box, Elem: e} }
func NewRef(e *Type) *Type             { return &Type{Kind: Ref, Elem: e} }
func NewMutRef(e *Type) *Type          { return &Type{Kind: MutRef, Elem: e} }
func NewView(e *Type) *Type            { return &Type{Kind: View, Elem: e} }
func NewMutView(e *Type) *Type         { return &Type{Kind: MutView, Elem: e} }
func NewMap(k, v *Type) *Type          { return &Type{Kind: Map, Key: k, Elem: v} }
func NewChan(e *Type, d ChanDir) *Type { return &Type{Kind: Chan, Elem: e, Dir: d} }

// TWaitGroup is sync.WaitGroup.
var TWaitGroup = &Type{Kind: WaitGroup}

// IsChan reports whether t is a channel type.
func IsChan(t *Type) bool {
	u := Under(t)
	return u != nil && u.Kind == Chan
}

// Send reports whether values of t may be transferred to a goroutine
// that can outlive the current function: they hold no borrow
// (docs/design/0010-concurrency.md).
func Send(t *Type) bool { return !Borrows(t) }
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
	return t != nil && (t.Kind == Fn || t.Kind == OwnFn)
}

// SameSignature reports whether two function types have identical
// parameter and result types.
func SameSignature(a, b *Type) bool {
	if len(a.Params) != len(b.Params) || !Identical(a.Elem, b.Elem) {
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

func Identical(a, b *Type) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Named:
		return a.Name == b.Name
	case Array:
		return a.Len == b.Len && Identical(a.Elem, b.Elem)
	case Slice, Box, Ref, MutRef, View, MutView:
		return Identical(a.Elem, b.Elem)
	case Map:
		return Identical(a.Key, b.Key) && Identical(a.Elem, b.Elem)
	case Chan:
		return a.Dir == b.Dir && Identical(a.Elem, b.Elem)
	case Fn, OwnFn:
		return SameSignature(a, b)
	case Iface:
		if len(a.Methods) != len(b.Methods) {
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
			if a.Fields[i].Name != b.Fields[i].Name || !Identical(a.Fields[i].Type, b.Fields[i].Type) {
				return false
			}
		}
		return true
	case Tuple:
		if len(a.Elems) != len(b.Elems) {
			return false
		}
		for i := range a.Elems {
			if !Identical(a.Elems[i], b.Elems[i]) {
				return false
			}
		}
		return true
	}
	return true // basic kinds
}

func (t *Type) String() string {
	if t == nil {
		return "<nil>"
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
	case Uint8:
		return "uint8"
	case Uint16:
		return "uint16"
	case Uint32:
		return "uint32"
	case Uint64:
		return "uint64"
	case Float64:
		return "float64"
	case String:
		return "string"
	case UntypedInt:
		return "untyped int"
	case UntypedFloat:
		return "untyped float"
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
			return t.Name.Name + "[" + strings.Join(as, ", ") + "]"
		}
		return t.Name.Name
	case Array:
		return fmt.Sprintf("[%d]%s", t.Len, t.Elem)
	case Slice:
		return "[]" + t.Elem.String()
	case Map:
		return "map[" + t.Key.String() + "]" + t.Elem.String()
	case Chan:
		switch t.Dir {
		case ChanSend:
			return "chan<- " + t.Elem.String()
		case ChanRecv:
			return "<-chan " + t.Elem.String()
		}
		if t.Elem.Kind == Chan && t.Elem.Dir == ChanRecv {
			return "chan (" + t.Elem.String() + ")"
		}
		return "chan " + t.Elem.String()
	case WaitGroup:
		return "sync.WaitGroup"
	case Box:
		return "*" + t.Elem.String()
	case Ref, MutRef, View, MutView:
		ctor := map[Kind]string{Ref: "ref", MutRef: "mut", View: "view", MutView: "mutview"}[t.Kind]
		if t.Life != nil {
			return ctor + "[" + t.Elem.String() + ", " + t.Life.Name + "]"
		}
		return ctor + "[" + t.Elem.String() + "]"
	case Fn, OwnFn:
		var ps []string
		for _, p := range t.Params {
			ps = append(ps, p.String())
		}
		s := "func(" + strings.Join(ps, ", ") + ")"
		if t.Kind == OwnFn {
			s = "*" + s
		}
		if t.Elem != nil && !(t.Elem.Kind == Tuple && len(t.Elem.Elems) == 0) {
			s += " " + t.Elem.String()
		}
		return s
	case Struct:
		var parts []string
		for _, f := range t.Fields {
			parts = append(parts, f.Name+" "+f.Type.String())
		}
		return "struct{" + strings.Join(parts, "; ") + "}"
	case Iface:
		if len(t.Methods) == 0 {
			return "any"
		}
		var parts []string
		for _, m := range t.Methods {
			parts = append(parts, m.String())
		}
		return "interface{" + strings.Join(parts, "; ") + "}"
	case Tuple:
		var parts []string
		for _, e := range t.Elems {
			parts = append(parts, e.String())
		}
		return "(" + strings.Join(parts, ", ") + ")"
	}
	return "?"
}

// String renders a method as written in an interface.
func (m *IMethod) String() string {
	var ps []string
	if m.Mut {
		ps = append(ps, "mut")
	}
	for _, p := range m.Sig.Params {
		ps = append(ps, p.String())
	}
	s := m.Name + "(" + strings.Join(ps, ", ") + ")"
	if r := m.Sig.Elem; r != nil && !(r.Kind == Tuple && len(r.Elems) == 0) {
		s += " " + r.String()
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
	return t != nil && (t.Kind == Float64 || t.Kind == UntypedFloat)
}
func IsNumeric(t *Type) bool { return IsInteger(t) || IsFloat(t) }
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
	case Bool, Int, Int8, Int16, Int32, Int64, Uint, Uint8, Uint16, Uint32, Uint64, Float64,
		UntypedInt, UntypedFloat, UntypedRune, UntypedBool:
		return true
	case Ref, View:
		return true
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

// HasUserDrop reports whether destroying a value of t runs a user Drop
// method (of t or of a field/element).
func HasUserDrop(t *Type) bool {
	switch t.Kind {
	case WaitGroup:
		return true // destruction waits for the goroutines (uses their loans)
	case Named:
		return t.Name.HasDrop() || HasUserDrop(t.Name.Underlying)
	case Array:
		return HasUserDrop(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if HasUserDrop(f.Type) {
				return true
			}
		}
	case Tuple:
		for _, e := range t.Elems {
			if HasUserDrop(e) {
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
	case String, Slice, Box, OwnFn, Iface, Map, Chan, WaitGroup:
		return true
	case Array:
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
	switch t.Kind {
	case Named:
		return !t.Name.HasDrop() && Zeroable(t.Name.Underlying)
	case Ref, MutRef, View, MutView, Fn, Tuple:
		return false
	case Array:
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
func Cloneable(t *Type) bool {
	switch t.Kind {
	case Named:
		return !t.Name.HasDrop() && !t.Name.IsBorrowing() && Cloneable(t.Name.Underlying)
	case MutRef, Tuple, Fn, OwnFn, Iface, WaitGroup:
		return false
	case Chan:
		return true // another handle to the same channel
	case Array, Slice, Box, View, MutView:
		return Cloneable(t.Elem)
	case Map:
		return Cloneable(t.Key) && Cloneable(t.Elem)
	case Struct:
		for _, f := range t.Fields {
			if !Cloneable(f.Type) {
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

func IsOrdered(t *Type) bool { return IsNumeric(t) || IsString(t) }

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
