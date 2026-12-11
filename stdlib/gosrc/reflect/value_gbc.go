//go:build gbc

package reflect

// Externs (runtime/gbc_std.h) over the compiler's descriptors. A type
// handle p is the address of a type's reflection data (never 0 here); a
// borrowed any is a value's address and type. The callers below check
// kinds, bounds and nil first: the externs assume them.

func typeOf(i ref[any]) uint64
func tKind(p uint64) Kind
func tName(p uint64) string
func tPkg(p uint64) string
func tString(p uint64) string
func tSize(p uint64) int
func tLen(p uint64) int
func tElem(p uint64) uint64
func tKey(p uint64) uint64
func tFieldName(p uint64, i int) string
func tFieldTag(p uint64, i int) string
func tFieldType(p uint64, i int) uint64
func tFieldOffset(p uint64, i int) int
func tFieldFlags(p uint64, i int) int

func vKind(v ref[any]) Kind
func vType(v ref[any]) uint64
func vNil[a lifetime](v ref[any, a]) ref[any, a]
func vIface[a lifetime](v ref[any, a]) ref[any, a]
func vField[a lifetime](v ref[any, a], i int) ref[any, a]
func vIndex[a lifetime](v ref[any, a], i int) ref[any, a]
func vElem[a lifetime](v ref[any, a]) ref[any, a]
func vLen(v ref[any]) int
func vCap(v ref[any]) int
func vIsNil(v ref[any]) bool
func vIsZero(v ref[any]) bool
func vEqual(x ref[any], y ref[any]) int
func vInt(v ref[any]) int64
func vUint(v ref[any]) uint64
func vFloat(v ref[any]) float64
func vBool(v ref[any]) bool
func vString(v ref[any]) string
func vMapNext(v ref[any], i int) int
func vMapKey[a lifetime](v ref[any, a], i int) ref[any, a]
func vMapVal[a lifetime](v ref[any, a], i int) ref[any, a]
func vMapFind[a lifetime](v ref[any, a], k ref[any]) ref[any, a]

// A Type describes a GBC type: a handle to the static descriptor the
// compiler emits. Unlike Go's, it is a struct, not an interface: the zero
// Type is the nil Type, and Types are compared with Equal or == (the
// same: a struct of numbers, docs/design/0063-translator-corpus-gaps-2.md
// decision 6). ptr counts pointer levels above the descriptor: the
// pointer MutValueOf makes (Go's reflect.ValueOf(&x)) has type *T with
// no *T descriptor (docs/design/0057-reflect-mutvalue.md decision 2).
type Type struct {
	p   uint64
	ptr int
}

func (t Type) check(m ref[string]) uint64 {
	if t.p == 0 {
		panic("reflect: " + *m + " of nil Type")
	}
	return t.p
}

func (t Type) mustBe(m ref[string], k Kind) uint64 {
	p := t.check(m)
	if t.Kind() != k {
		panic("reflect: " + *m + " of non-" + k.String() + " type " + t.String())
	}
	return p
}

// TypeOf returns the dynamic type of i (the nil Type for a nil any).
func TypeOf(i ref[any]) Type { return Type{p: typeOf(i)} }

// IsNil reports whether t is the nil Type (Go: t == nil).
func (t Type) IsNil() bool { return t.p == 0 }

// Equal reports whether t and u are the same type (Go: t == u).
func (t Type) Equal(u Type) bool { return t.p == u.p && t.ptr == u.ptr }

// Kind returns the specific kind of this type.
func (t Type) Kind() Kind {
	p := t.check(&"Kind")
	if t.ptr > 0 {
		return Pointer
	}
	return tKind(p)
}

// Name returns the type's name within its package for a defined type
// ("" for other types).
func (t Type) Name() string {
	p := t.check(&"Name")
	if t.ptr > 0 {
		return ""
	}
	return tName(p)
}

// PkgPath returns a defined type's package path ("" for other types).
func (t Type) PkgPath() string {
	p := t.check(&"PkgPath")
	if t.ptr > 0 {
		return ""
	}
	return tPkg(p)
}

// String returns a string representation of the type.
func (t Type) String() string {
	s := tString(t.check(&"String"))
	for i := 0; i < t.ptr; i++ {
		s = "*" + s
	}
	return s
}

// Size returns the number of bytes a value of the type occupies.
func (t Type) Size() int {
	p := t.check(&"Size")
	if t.ptr > 0 {
		return 8
	}
	return tSize(p)
}

// Elem returns an array, slice or pointer type's element type, or a map
// type's value type.
func (t Type) Elem() Type {
	p := t.check(&"Elem")
	if t.ptr > 0 {
		return Type{p: p, ptr: t.ptr - 1}
	}
	switch tKind(p) {
	case Array, Slice, Pointer, Map:
		return Type{p: tElem(p)}
	}
	panic("reflect: Elem of invalid type " + tString(p))
}

// Key returns a map type's key type.
func (t Type) Key() Type { return Type{p: tKey(t.mustBe(&"Key", Map))} }

// Len returns an array type's length.
func (t Type) Len() int { return tLen(t.mustBe(&"Len", Array)) }

// NumField returns a struct type's field count.
func (t Type) NumField() int { return tLen(t.mustBe(&"NumField", Struct)) }

// A StructField describes a single field in a struct.
type StructField struct {
	Name      string
	PkgPath   string // "" for an exported field
	Type      Type
	Tag       StructTag
	Offset    int
	Index     []int
	Anonymous bool
}

// IsExported reports whether the field is exported.
func (f ref[StructField]) IsExported() bool { return len(f.PkgPath) == 0 }

// Field returns a struct type's i'th field.
func (t Type) Field(i int) StructField {
	p := t.mustBe(&"Field", Struct)
	if i < 0 || i >= tLen(p) {
		panic("reflect: Field index out of bounds")
	}
	fl := tFieldFlags(p, i)
	pkg := ""
	if fl&1 == 0 {
		pkg = tPkg(p)
	}
	return StructField{Name: tFieldName(p, i), PkgPath: pkg, Type: Type{p: tFieldType(p, i)}, Tag: StructTag(tFieldTag(p, i)), Offset: tFieldOffset(p, i), Index: []int{i}, Anonymous: fl&2 != 0}
}

// FieldByName returns the struct field with the given name (fields of
// embedded structs are not searched).
func (t Type) FieldByName(name ref[string]) (StructField, bool) {
	p := t.mustBe(&"FieldByName", Struct)
	for i := 0; i < tLen(p); i++ {
		if tFieldName(p, i) == *name {
			return t.Field(i), true
		}
	}
	return StructField{}, false
}

// Value flags.
const (
	flagStickyRO = 1 // obtained through an unexported field
	// an unexported embedded field: its own fields are exported or not
	// by their names (Go's flagEmbedRO)
	flagEmbedRO = 2
	flagRO      = flagStickyRO | flagEmbedRO
)

// ro is the read-only flag of a value reached from one with flags f
// other than through a field or a pointer (Go's flag.ro).
func ro(f int) int {
	if f&flagRO != 0 {
		return flagStickyRO
	}
	return 0
}

// A Value is a read-only view of a GBC value: a borrow of it with its
// lifetime a. Values made from it (fields, elements, map entries,
// pointees) borrow the same value. The invalid Value (IsValid false)
// borrows nothing.
type Value[a lifetime] struct {
	v    ref[any, a]
	flag int
}

// ValueOf returns a Value reflecting the borrowed value: in Go input,
// reflect.ValueOf(x) borrows x.
func ValueOf[a lifetime](i ref[any, a]) Value[a] { return Value[a]{v: vIface(i)} }

// Indirect returns the value that v points to: v.Elem() for a pointer
// (the invalid Value for a nil pointer), else v.
func Indirect[a lifetime](v Value[a]) Value[a] {
	if v.Kind() != Pointer {
		return v
	}
	return v.Elem()
}

func (v Value[a]) kindName() string {
	k := vKind(v.v)
	if k == Invalid {
		return "zero"
	}
	return k.String()
}

func (v Value[a]) mustBe(m ref[string], k Kind) {
	if vKind(v.v) != k {
		panic("reflect: call of reflect.Value." + *m + " on " + v.kindName() + " Value")
	}
}

// IsValid reports whether v represents a value.
func (v Value[a]) IsValid() bool { return vKind(v.v) != Invalid }

// Kind returns v's Kind (Invalid for the invalid Value).
func (v Value[a]) Kind() Kind { return vKind(v.v) }

// Type returns v's type.
func (v Value[a]) Type() Type {
	if vKind(v.v) == Invalid {
		panic("reflect: call of reflect.Value.Type on zero Value")
	}
	return Type{p: vType(v.v)}
}

// CanSet reports false: a Value is read-only.
func (v Value[a]) CanSet() bool { return false }

// CanAddr reports false: a Value is read-only.
func (v Value[a]) CanAddr() bool { return false }

// CanInterface reports whether Interface can be used without panicking.
func (v Value[a]) CanInterface() bool {
	if vKind(v.v) == Invalid {
		panic("reflect: call of reflect.Value.CanInterface on zero Value")
	}
	return v.flag&flagRO == 0
}

// Interface returns v's current value as a borrowed any (GBC: Go's
// Interface returns an owned copy; clone the asserted value to own one).
func (v Value[a]) Interface() ref[any, a] {
	if vKind(v.v) == Invalid {
		panic("reflect: call of reflect.Value.Interface on zero Value")
	}
	if v.flag&flagRO != 0 {
		panic("reflect.Value.Interface: cannot return value obtained from unexported field or method")
	}
	return vIface(v.v)
}

// Elem returns the value that the interface v contains or that the
// pointer v points to (the invalid Value for nil).
func (v Value[a]) Elem() Value[a] {
	switch vKind(v.v) {
	case Interface:
		return Value[a]{v: vIface(v.v), flag: ro(v.flag)}
	case Pointer:
		if vIsNil(v.v) {
			return Value[a]{v: vNil(v.v)}
		}
		return Value[a]{v: vElem(v.v), flag: v.flag}
	}
	panic("reflect: call of reflect.Value.Elem on " + v.kindName() + " Value")
}

// IsNil reports whether v (a chan, func, interface, map, pointer or
// slice) is nil.
func (v Value[a]) IsNil() bool {
	switch vKind(v.v) {
	case Chan, Func, Interface, Map, Pointer, Slice:
		return vIsNil(v.v)
	}
	panic("reflect: call of reflect.Value.IsNil on " + v.kindName() + " Value")
}

// IsZero reports whether v is the zero value for its type.
func (v Value[a]) IsZero() bool {
	if vKind(v.v) == Invalid {
		panic("reflect: call of reflect.Value.IsZero on zero Value")
	}
	return vIsZero(v.v)
}

// Equal reports whether v is equal to u: Go's == of the values they
// hold (interfaces compared by their dynamic values; two invalid Values
// are equal). It panics for a type that is not comparable, as Go's
// does, and for a comparable type GBC keeps no == for (a pointer
// reflects its pointee, 0005).
func (v Value[a]) Equal(u Value) bool {
	r := vEqual(vIface(v.v), vIface(u.v))
	if r < 0 {
		panic("reflect.Value.Equal: values of type " + v.Type().String() + " are not comparable")
	}
	return r == 1
}

// Len returns v's length (array, map, slice or string).
func (v Value[a]) Len() int {
	switch vKind(v.v) {
	case Array, Map, Slice, String:
		return vLen(v.v)
	}
	panic("reflect: call of reflect.Value.Len on " + v.kindName() + " Value")
}

// Cap returns v's capacity (array or slice).
func (v Value[a]) Cap() int {
	switch vKind(v.v) {
	case Array, Slice:
		return vCap(v.v)
	}
	panic("reflect: call of reflect.Value.Cap on " + v.kindName() + " Value")
}

// Index returns v's i'th element (array or slice).
func (v Value[a]) Index(i int) Value[a] {
	switch vKind(v.v) {
	case Array:
		if i < 0 || i >= vLen(v.v) {
			panic("reflect: array index out of range")
		}
	case Slice:
		if i < 0 || i >= vLen(v.v) {
			panic("reflect: slice index out of range")
		}
	default:
		panic("reflect: call of reflect.Value.Index on " + v.kindName() + " Value")
	}
	return Value[a]{v: vIndex(v.v, i), flag: ro(v.flag)}
}

// NumField returns the number of fields in the struct v.
func (v Value[a]) NumField() int {
	v.mustBe(&"NumField", Struct)
	return tLen(vType(v.v))
}

// Field returns the i'th field of the struct v.
func (v Value[a]) Field(i int) Value[a] {
	v.mustBe(&"Field", Struct)
	p := vType(v.v)
	if i < 0 || i >= tLen(p) {
		panic("reflect: Field index out of range")
	}
	fl := v.flag & flagStickyRO
	if ff := tFieldFlags(p, i); ff&1 == 0 {
		if ff&2 != 0 {
			fl |= flagEmbedRO
		} else {
			fl |= flagStickyRO
		}
	}
	return Value[a]{v: vField(v.v, i), flag: fl}
}

// FieldByName returns the struct field with the given name (the invalid
// Value if there is none; fields of embedded structs are not searched).
func (v Value[a]) FieldByName(name ref[string]) Value[a] {
	v.mustBe(&"FieldByName", Struct)
	p := vType(v.v)
	for i := 0; i < tLen(p); i++ {
		if tFieldName(p, i) == *name {
			return v.Field(i)
		}
	}
	return Value[a]{v: vNil(v.v)}
}

// Int returns v's value (a signed integer kind).
func (v Value[a]) Int() int64 {
	switch vKind(v.v) {
	case Int, Int8, Int16, Int32, Int64:
		return vInt(v.v)
	}
	panic("reflect: call of reflect.Value.Int on " + v.kindName() + " Value")
}

// Uint returns v's value (an unsigned integer kind).
func (v Value[a]) Uint() uint64 {
	switch vKind(v.v) {
	case Uint, Uint8, Uint16, Uint32, Uint64:
		return vUint(v.v)
	}
	panic("reflect: call of reflect.Value.Uint on " + v.kindName() + " Value")
}

// Float returns v's value (a float kind; a float32 is widened exactly).
func (v Value[a]) Float() float64 {
	switch vKind(v.v) {
	case Float32, Float64:
		return vFloat(v.v)
	}
	panic("reflect: call of reflect.Value.Float on " + v.kindName() + " Value")
}

// Bool returns v's value (a bool).
func (v Value[a]) Bool() bool {
	v.mustBe(&"Bool", Bool)
	return vBool(v.v)
}

// String returns a string v's value; for another kind, "<T Value>".
func (v Value[a]) String() string {
	switch vKind(v.v) {
	case Invalid:
		return "<invalid Value>"
	case String:
		return vString(v.v)
	}
	return "<" + tString(vType(v.v)) + " Value>"
}

// MapIndex returns the value of key in the map v (the invalid Value if
// it is absent or key is not of the map's key type).
func (v Value[a]) MapIndex(key Value) Value[a] {
	v.mustBe(&"MapIndex", Map)
	return Value[a]{v: vMapFind(v.v, key.v), flag: ro(v.flag | key.flag)}
}

// A MapIter iterates over a map's entries (Value.MapRange).
type MapIter[a lifetime] struct {
	m Value[a]
	i int
}

// MapRange returns an iterator over the map v.
func (v Value[a]) MapRange() MapIter[a] {
	v.mustBe(&"MapRange", Map)
	return MapIter[a]{m: v, i: -1}
}

// Next advances the iterator; it reports false when there are no more
// entries.
func (it mut[MapIter[a]]) Next() bool {
	if it.i == -2 {
		panic("reflect: MapIter.Next called on exhausted iterator")
	}
	it.i = vMapNext(it.m.v, it.i+1)
	if it.i < 0 {
		it.i = -2
		return false
	}
	return true
}

// Key returns the current entry's key.
func (it ref[MapIter[a]]) Key() Value[a] {
	if it.i < 0 {
		panic("reflect: MapIter.Key called before Next")
	}
	return Value[a]{v: vMapKey(it.m.v, it.i), flag: ro(it.m.flag)}
}

// Value returns the current entry's value.
func (it ref[MapIter[a]]) Value() Value[a] {
	if it.i < 0 {
		panic("reflect: MapIter.Value called before Next")
	}
	return Value[a]{v: vMapVal(it.m.v, it.i), flag: ro(it.m.flag)}
}
