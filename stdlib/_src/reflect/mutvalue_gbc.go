//go:build gbc

package reflect

// Writes (docs/design/0057-reflect-mutvalue.md): a MutValue is an
// exclusive borrow of the place it reflects, affine (it holds a mut, so
// it is not Copy). Navigation consumes it or goes through Reborrow, so
// at most one usable MutValue of a place exists at a time; setters take
// it by mut and check at run time as Go's reflect does before they call
// the externs (runtime/gbc_std.h, "reflect's write path"), which destroy
// what they overwrite.

func tFlags(p uint64) int
func tCanClone(p uint64) bool
func tHasVt(p uint64) bool
func mNil[a lifetime](v mut[any, a]) mut[any, a]
func mRe[a lifetime](v mut[any, a]) mut[any, a]
func mIface[a lifetime](v mut[any, a]) mut[any, a]
func mField[a lifetime](v mut[any, a], i int) mut[any, a]
func mIndex[a lifetime](v mut[any, a], i int) mut[any, a]
func mElem[a lifetime](v mut[any, a]) mut[any, a]
func mSetInt(v mut[any], n int64)
func mSetUint(v mut[any], n uint64)
func mSetFloat(v mut[any], f float64)
func mSetBool(v mut[any], b bool)
func mSetString(v mut[any], s string)
func mSetBytes(v mut[any], b []byte)
func mZero(v mut[any])
func mSetLen(v mut[any], n int)
func mSetCap(v mut[any], n int)
func mMove(v mut[any], x any)
func mSetBox(v mut[any], x any)
func mSetIface(v mut[any], x any)
func mClone(v mut[any], x ref[any])
func mCloneIface(v mut[any], x ref[any])
func mAppend(v mut[any], x any, iface bool)
func mSetMap(v mut[any], k any, e any, iface bool)
func mDelMap(v mut[any], k any)
func mTake(v mut[any]) any
func mTakeIface(v mut[any]) any
func newZero(p uint64) any
func newSlice(p uint64, n int, c int) any
func newMap(p uint64, n int) any

// Type flags (GBC_RT_*).
const (
	rtZero   = 1 // the zero value is all zero bytes, no user Drop: creatable
	rtRO     = 2 // a shared reference
	rtEmptyI = 4 // the empty interface
	rtRef    = 8 // a reference (ref or mut)
)

// MutValue flags, beside flagStickyRO and flagEmbedRO (Value's).
const (
	flagAddr    = 4  // addressable (Go's flagAddr)
	flagNoWrite = 8  // reached through a reference: never written
	flagPtrView = 16 // the pointer MutValueOf made: v is the lent variable, Elem the value
)

// A MutValue is a mutable view of a GBC value: an exclusive borrow of it
// with its lifetime a. It is not Copy: navigation (Elem, Field,
// FieldByName, Index) consumes it and returns a MutValue of the place
// inside, with the same lifetime; Reborrow lends it for a shorter one.
// The invalid MutValue (IsValid false) borrows nothing.
type MutValue[a lifetime] struct {
	v    mut[any, a]
	flag int
}

// MutValueOf returns Go's reflect.ValueOf(&x) for the value x that i
// borrows: a pointer (Kind Pointer, Type *T) whose Elem is x,
// addressable and settable. mut(a) of an interface variable lends the
// value a holds; for a nil interface the result is the invalid MutValue.
func MutValueOf[a lifetime](i mut[any, a]) MutValue[a] {
	if vKind(vIface(i)) == Invalid {
		return MutValue[a]{v: mIface(i)}
	}
	// the variable itself, so that Take can leave an any variable nil
	// (0075 decision 1 (B)); Elem and Type look through it
	return MutValue[a]{v: i, flag: flagPtrView}
}

// Reborrow returns a MutValue of the same place that borrows v: v
// cannot be used while the result, or anything made from it, is live.
func (v mut[MutValue[a]]) Reborrow() MutValue {
	return MutValue{v: mRe(v.v), flag: v.flag}
}

// Value returns a read-only Value of v's place that borrows v (shared).
// For the pointer MutValueOf made, it is the value itself.
func (v ref[MutValue[a]]) Value() Value {
	return Value{v: vIface(v.v), flag: v.flag & flagRO}
}

func (v ref[MutValue[a]]) kind() Kind {
	if v.flag&flagPtrView != 0 {
		return Pointer
	}
	return vKind(v.v)
}

func (v ref[MutValue[a]]) kindName() string {
	k := v.kind()
	if k == Invalid {
		return "zero"
	}
	return k.String()
}

func (v ref[MutValue[a]]) mustBe(m ref[string], k Kind) {
	if v.kind() != k {
		panic("reflect: call of reflect.Value." + *m + " on " + v.kindName() + " Value")
	}
}

// assignable panics as Go's mustBeAssignable does, and for a place
// reached through a reference (GBC never writes through one).
func (v ref[MutValue[a]]) assignable(m ref[string]) {
	if v.kind() == Invalid {
		panic("reflect: call of reflect.Value." + *m + " on zero Value")
	}
	if v.flag&flagRO != 0 {
		panic("reflect: reflect.Value." + *m + " using value obtained using unexported field")
	}
	if v.flag&flagAddr == 0 {
		panic("reflect: reflect.Value." + *m + " using unaddressable value")
	}
	if v.flag&flagNoWrite != 0 {
		panic("reflect: reflect.Value." + *m + " using a value reached through a reference (GBC does not write through borrows)")
	}
}

// IsValid reports whether v represents a value.
func (v ref[MutValue[a]]) IsValid() bool { return v.kind() != Invalid }

// Kind returns v's Kind (Invalid for the invalid MutValue).
func (v ref[MutValue[a]]) Kind() Kind { return v.kind() }

// Type returns v's type.
func (v ref[MutValue[a]]) Type() Type {
	if v.kind() == Invalid {
		panic("reflect: call of reflect.Value.Type on zero Value")
	}
	if v.flag&flagPtrView != 0 {
		return Type{p: vType(vIface(v.v)), ptr: 1}
	}
	return Type{p: vType(v.v)}
}

// CanAddr reports whether v is addressable (Go's rules).
func (v ref[MutValue[a]]) CanAddr() bool { return v.flag&flagAddr != 0 }

// CanSet reports whether v can be changed: addressable, not obtained
// through an unexported field and (GBC) not reached through a reference.
func (v ref[MutValue[a]]) CanSet() bool {
	return v.flag&(flagAddr|flagRO|flagNoWrite) == flagAddr
}

// CanInterface reports whether Interface can be used without panicking.
func (v ref[MutValue[a]]) CanInterface() bool {
	if v.kind() == Invalid {
		panic("reflect: call of reflect.Value.CanInterface on zero Value")
	}
	return v.flag&flagRO == 0
}

// Interface returns v's current value as an any borrowing v (shared).
func (v ref[MutValue[a]]) Interface() ref[any] {
	if v.kind() == Invalid {
		panic("reflect: call of reflect.Value.Interface on zero Value")
	}
	if v.flag&flagRO != 0 {
		panic("reflect.Value.Interface: cannot return value obtained from unexported field or method")
	}
	return vIface(v.v)
}

// IsNil reports whether v (a chan, func, interface, map, pointer or
// slice) is nil.
func (v ref[MutValue[a]]) IsNil() bool {
	switch v.kind() {
	case Pointer:
		if v.flag&flagPtrView != 0 {
			return false
		}
		return vIsNil(v.v)
	case Chan, Func, Interface, Map, Slice:
		return vIsNil(v.v)
	}
	panic("reflect: call of reflect.Value.IsNil on " + v.kindName() + " Value")
}

// IsZero reports whether v is the zero value for its type.
func (v ref[MutValue[a]]) IsZero() bool {
	if v.kind() == Invalid {
		panic("reflect: call of reflect.Value.IsZero on zero Value")
	}
	if v.flag&flagPtrView != 0 {
		return false
	}
	return vIsZero(v.v)
}

// Len returns v's length (array, map, slice or string).
func (v ref[MutValue[a]]) Len() int {
	switch v.kind() {
	case Array, Map, Slice, String:
		return vLen(v.v)
	}
	panic("reflect: call of reflect.Value.Len on " + v.kindName() + " Value")
}

// Cap returns v's capacity (array or slice).
func (v ref[MutValue[a]]) Cap() int {
	switch v.kind() {
	case Array, Slice:
		return vCap(v.v)
	}
	panic("reflect: call of reflect.Value.Cap on " + v.kindName() + " Value")
}

// NumField returns the number of fields in the struct v.
func (v ref[MutValue[a]]) NumField() int {
	v.mustBe(&"NumField", Struct)
	return tLen(vType(v.v))
}

// Int returns v's value (a signed integer kind).
func (v ref[MutValue[a]]) Int() int64 {
	switch v.kind() {
	case Int, Int8, Int16, Int32, Int64:
		return vInt(v.v)
	}
	panic("reflect: call of reflect.Value.Int on " + v.kindName() + " Value")
}

// Uint returns v's value (an unsigned integer kind).
func (v ref[MutValue[a]]) Uint() uint64 {
	switch v.kind() {
	case Uint, Uint8, Uint16, Uint32, Uint64:
		return vUint(v.v)
	}
	panic("reflect: call of reflect.Value.Uint on " + v.kindName() + " Value")
}

// Float returns v's value (a float kind; a float32 is widened exactly).
func (v ref[MutValue[a]]) Float() float64 {
	switch v.kind() {
	case Float32, Float64:
		return vFloat(v.v)
	}
	panic("reflect: call of reflect.Value.Float on " + v.kindName() + " Value")
}

// Bool returns v's value (a bool).
func (v ref[MutValue[a]]) Bool() bool {
	v.mustBe(&"Bool", Bool)
	return vBool(v.v)
}

// String returns a string v's value; for another kind, "<T Value>".
func (v ref[MutValue[a]]) String() string {
	switch v.kind() {
	case Invalid:
		return "<invalid Value>"
	case String:
		return vString(v.v)
	}
	return "<" + v.Type().String() + " Value>"
}

// MapIndex returns a read-only Value of key's entry in the map v (the
// invalid Value if it is absent); it borrows v. Map entries are set with
// SetMapIndex.
func (v ref[MutValue[a]]) MapIndex(key Value) Value {
	v.mustBe(&"MapIndex", Map)
	return Value{v: vMapFind(v.v, key.v), flag: ro(v.flag | key.flag)}
}

// OverflowInt reports whether x cannot be represented by v's type (a
// signed integer kind).
func (v ref[MutValue[a]]) OverflowInt(x int64) bool {
	switch v.kind() {
	case Int, Int8, Int16, Int32, Int64:
		s := uint(64 - tSize(vType(v.v))*8)
		return x != (x<<s)>>s
	}
	panic("reflect: call of reflect.Value.OverflowInt on " + v.kindName() + " Value")
}

// OverflowUint reports whether x cannot be represented by v's type (an
// unsigned integer kind).
func (v ref[MutValue[a]]) OverflowUint(x uint64) bool {
	switch v.kind() {
	case Uint, Uint8, Uint16, Uint32, Uint64:
		s := uint(64 - tSize(vType(v.v))*8)
		return x != (x<<s)>>s
	}
	panic("reflect: call of reflect.Value.OverflowUint on " + v.kindName() + " Value")
}

// OverflowFloat reports whether x cannot be represented by v's type (a
// float kind).
func (v ref[MutValue[a]]) OverflowFloat(x float64) bool {
	switch v.kind() {
	case Float32:
		if x < 0 {
			x = -x
		}
		return 3.40282346638528859811704183484516925440e+38 < x && x <= 1.79769313486231570814527423731704356798070e+308
	case Float64:
		return false
	}
	panic("reflect: call of reflect.Value.OverflowFloat on " + v.kindName() + " Value")
}

// Elem returns the value the pointer v points to, or the dynamic value
// of the interface v (not addressable, as in Go); the invalid MutValue
// for nil. It consumes v.
func (v MutValue[a]) Elem() MutValue[a] {
	if v.flag&flagPtrView != 0 {
		return MutValue[a]{v: mIface(v.v), flag: v.flag&^flagPtrView | flagAddr}
	}
	switch vKind(v.v) {
	case Interface:
		fl := ro(v.flag) | v.flag&flagNoWrite
		if vIsNil(v.v) {
			return MutValue[a]{v: mNil(v.v)}
		}
		return MutValue[a]{v: mIface(v.v), flag: fl}
	case Pointer:
		if vIsNil(v.v) {
			return MutValue[a]{v: mNil(v.v)}
		}
		fl := v.flag&(flagRO|flagNoWrite) | flagAddr
		if tFlags(vType(v.v))&(rtRef|rtRO) != 0 {
			fl |= flagNoWrite // through a ref or mut field: read only
		}
		return MutValue[a]{v: mElem(v.v), flag: fl}
	}
	panic("reflect: call of reflect.Value.Elem on " + v.kindName() + " Value")
}

// IndirectMut is Go's reflect.Indirect for a MutValue: v.Elem() for a
// pointer, else v.
func IndirectMut[a lifetime](v MutValue[a]) MutValue[a] {
	if v.kind() != Pointer {
		return v
	}
	return v.Elem()
}

// Field returns the i'th field of the struct v. It consumes v.
func (v MutValue[a]) Field(i int) MutValue[a] {
	v.mustBe(&"Field", Struct)
	p := vType(v.v)
	if i < 0 || i >= tLen(p) {
		panic("reflect: Field index out of range")
	}
	fl := v.flag & (flagStickyRO | flagAddr | flagNoWrite)
	if ff := tFieldFlags(p, i); ff&1 == 0 {
		if ff&2 != 0 {
			fl |= flagEmbedRO
		} else {
			fl |= flagStickyRO
		}
	}
	return MutValue[a]{v: mField(v.v, i), flag: fl}
}

// FieldByName returns the struct field with the given name (the invalid
// MutValue if there is none; fields of embedded structs are not
// searched). It consumes v.
func (v MutValue[a]) FieldByName(name ref[string]) MutValue[a] {
	v.mustBe(&"FieldByName", Struct)
	p := vType(v.v)
	for i := 0; i < tLen(p); i++ {
		if tFieldName(p, i) == *name {
			return v.Field(i)
		}
	}
	return MutValue[a]{v: mNil(v.v)}
}

// Index returns v's i'th element (array or slice). A slice's elements
// are addressable even when the slice is not (Go's rule). It consumes v.
func (v MutValue[a]) Index(i int) MutValue[a] {
	var fl int
	switch v.kind() {
	case Array:
		if i < 0 || i >= vLen(v.v) {
			panic("reflect: array index out of range")
		}
		fl = v.flag&(flagAddr|flagNoWrite) | ro(v.flag)
	case Slice:
		if i < 0 || i >= vLen(v.v) {
			panic("reflect: slice index out of range")
		}
		fl = flagAddr | v.flag&flagNoWrite | ro(v.flag)
	default:
		panic("reflect: call of reflect.Value.Index on " + v.kindName() + " Value")
	}
	return MutValue[a]{v: mIndex(v.v, i), flag: fl}
}

// SetInt sets v (a signed integer kind) to x, truncated to v's size.
func (v mut[MutValue[a]]) SetInt(x int64) {
	v.assignable(&"SetInt")
	switch v.kind() {
	case Int, Int8, Int16, Int32, Int64:
		mSetInt(v.v, x)
		return
	}
	panic("reflect: call of reflect.Value.SetInt on " + v.kindName() + " Value")
}

// SetUint sets v (an unsigned integer kind) to x, truncated to v's size.
func (v mut[MutValue[a]]) SetUint(x uint64) {
	v.assignable(&"SetUint")
	switch v.kind() {
	case Uint, Uint8, Uint16, Uint32, Uint64:
		mSetUint(v.v, x)
		return
	}
	panic("reflect: call of reflect.Value.SetUint on " + v.kindName() + " Value")
}

// SetFloat sets v (a float kind) to x, rounded for a float32.
func (v mut[MutValue[a]]) SetFloat(x float64) {
	v.assignable(&"SetFloat")
	switch v.kind() {
	case Float32, Float64:
		mSetFloat(v.v, x)
		return
	}
	panic("reflect: call of reflect.Value.SetFloat on " + v.kindName() + " Value")
}

// SetBool sets v (a bool) to x.
func (v mut[MutValue[a]]) SetBool(x bool) {
	v.assignable(&"SetBool")
	v.mustBe(&"SetBool", Bool)
	mSetBool(v.v, x)
}

// SetString sets v (a string) to x, freeing the old string.
func (v mut[MutValue[a]]) SetString(x string) {
	v.assignable(&"SetString")
	v.mustBe(&"SetString", String)
	mSetString(v.v, x)
}

// SetBytes sets v (a []byte) to x, freeing the old slice.
func (v mut[MutValue[a]]) SetBytes(x []byte) {
	v.assignable(&"SetBytes")
	v.mustBe(&"SetBytes", Slice)
	if tKind(tElem(vType(v.v))) != Uint8 {
		panic("reflect.Value.SetBytes of non-byte slice")
	}
	mSetBytes(v.v, x)
}

// creatable panics unless GBC can make a value of type t from zero bytes.
func creatable(t Type) {
	if t.ptr > 0 || tFlags(t.p)&(rtZero|rtRef) != rtZero || tKind(t.p) == Interface || !tHasVt(t.p) {
		panic("reflect: GBC cannot create a value of type " + t.String() + " (its zero value is not all zero bytes, it has a Drop method, or it holds a reference)")
	}
}

// SetZero destroys v's value (its Drop runs) and stores the zero value.
func (v mut[MutValue[a]]) SetZero() {
	v.assignable(&"SetZero")
	p := vType(v.v)
	switch tKind(p) {
	case Pointer, Slice, Map, Interface:
		if tFlags(p)&rtRef != 0 {
			panic("reflect: reflect.Value.SetZero: GBC cannot replace a reference")
		}
	default:
		creatable(Type{p: p})
	}
	mZero(v.v)
}

// SetLen sets the length of the slice v (0 <= n <= Cap): shortening
// destroys the elements cut off; lengthening stores zero elements.
func (v mut[MutValue[a]]) SetLen(n int) {
	v.assignable(&"SetLen")
	v.mustBe(&"SetLen", Slice)
	if n < 0 || n > vCap(v.v) {
		panic("reflect: slice length out of range in SetLen")
	}
	if n > vLen(v.v) {
		creatable(Type{p: tElem(vType(v.v))})
	}
	mSetLen(v.v, n)
}

// SetCap sets the capacity of the slice v (Len <= n <= Cap).
func (v mut[MutValue[a]]) SetCap(n int) {
	v.assignable(&"SetCap")
	v.mustBe(&"SetCap", Slice)
	if n < vLen(v.v) || n > vCap(v.v) {
		panic("reflect: slice capacity out of range in SetCap")
	}
	mSetCap(v.v, n)
}

// notAssignable is Go's assignTo panic.
func notAssignable(ctx ref[string], x uint64, t Type) string {
	return *ctx + ": value of type " + tString(x) + " is not assignable to type " + t.String()
}

// Set moves x into v, destroying v's old value. x must hold v's type;
// for a pointer (box) v, x holding the element type gives the box (Go's
// v.Set(reflect.New(t))); the empty interface v stores x as is (nil for
// a nil x). A non-empty interface v is refused.
func (v mut[MutValue[a]]) Set(x any) {
	v.assignable(&"Set")
	xt := typeOf(&x)
	p := vType(v.v)
	if tFlags(p)&rtRef != 0 {
		panic("reflect: reflect.Value.Set: GBC cannot replace a reference")
	}
	if tKind(p) == Interface {
		if tFlags(p)&rtEmptyI == 0 {
			panic("reflect.Set: GBC cannot convert a value to the non-empty interface type " + tString(p))
		}
		mSetIface(v.v, x)
		return
	}
	if xt == 0 {
		panic("reflect: call of reflect.Value.Set on zero Value")
	}
	if xt == p {
		mMove(v.v, x)
		return
	}
	if tKind(p) == Pointer && tElem(p) == xt {
		mSetBox(v.v, x)
		return
	}
	panic(notAssignable(&"reflect.Set", xt, Type{p: p}))
}

// Take moves v's value out into a new owned any and leaves the zero
// value in its place: the built-in take(place) through reflection
// (docs/design/0075-reflect-build-then-store.md decision 1 (B)). It
// consumes v. The place must be settable (Set's checks and messages)
// and its type creatable (no Drop, no reference, not an interface:
// otherwise it panics as New does). The pointer MutValueOf made of an
// any variable takes the variable's whole value and leaves it nil (Go's
// pointer, which Set stores as a box); of another variable, it panics.
// v.Reborrow().Take() leaves v usable, on the zero value.
func (v MutValue[a]) Take() any {
	if v.flag&flagPtrView != 0 {
		if vKind(v.v) != Interface {
			panic("reflect: reflect.Value.Take of a pointer to a variable: GBC moves out only the value an any variable holds")
		}
		return mTakeIface(v.v)
	}
	v.assignable(&"Take")
	creatable(Type{p: vType(v.v)})
	return mTake(v.v)
}

// SetFrom sets v to a clone of x's value (Go's v.Set(x) from a read-only
// Value; GBC clones deeply where Go's assignment shares slices, maps and
// pointers). x must have v's type, or v is the empty interface.
func (v mut[MutValue[a]]) SetFrom(x Value) {
	v.assignable(&"Set")
	if !x.IsValid() {
		panic("reflect: call of reflect.Value.Set on zero Value")
	}
	if x.flag&flagRO != 0 {
		panic("reflect: reflect.Value.Set using value obtained using unexported field")
	}
	p := vType(v.v)
	xt := vType(x.v)
	if tFlags(p)&rtRef != 0 {
		panic("reflect: reflect.Value.Set: GBC cannot replace a reference")
	}
	empty := tKind(p) == Interface && tFlags(p)&rtEmptyI != 0
	if xt != p && !empty {
		panic(notAssignable(&"reflect.Set", xt, Type{p: p}))
	}
	if !tCanClone(xt) || tKind(xt) == Interface {
		panic("reflect: reflect.Value.Set: GBC cannot copy a value of type " + tString(xt))
	}
	if empty {
		mCloneIface(v.v, x.v)
		return
	}
	mClone(v.v, x.v)
}

// Append appends x (of the element type) to the slice v, in place: Go's
// v.Set(reflect.Append(v, reflect.ValueOf(x))).
func (v mut[MutValue[a]]) Append(x any) {
	v.mustBe(&"Append", Slice)
	v.assignable(&"Append")
	e := tElem(vType(v.v))
	if tKind(e) == Interface {
		if tFlags(e)&rtEmptyI == 0 {
			panic("reflect.Set: GBC cannot convert a value to the non-empty interface type " + tString(e))
		}
		mAppend(v.v, x, true)
		return
	}
	xt := typeOf(&x)
	if xt == 0 {
		panic("reflect: call of reflect.Value.Set on zero Value")
	}
	if xt != e {
		panic(notAssignable(&"reflect.Set", xt, Type{p: e}))
	}
	mAppend(v.v, x, false)
}

// SetMapIndex sets key's entry in the map v to elem, both moved in; a
// nil elem deletes the entry (Go's zero Value; so a nil interface cannot
// be stored this way). Like Go's, it needs no
// addressable v (maps are references), only one not obtained through an
// unexported field.
func (v mut[MutValue[a]]) SetMapIndex(key any, elem any) {
	v.mustBe(&"SetMapIndex", Map)
	if v.flag&flagRO != 0 {
		panic("reflect: reflect.Value.SetMapIndex using value obtained using unexported field")
	}
	if v.flag&flagNoWrite != 0 {
		panic("reflect: reflect.Value.SetMapIndex using a value reached through a reference (GBC does not write through borrows)")
	}
	p := vType(v.v)
	kt := typeOf(&key)
	if kt == 0 {
		panic("reflect: call of reflect.Value.SetMapIndex on zero Value")
	}
	if kt != tKey(p) {
		panic(notAssignable(&"reflect.Value.SetMapIndex", kt, Type{p: tKey(p)}))
	}
	et := typeOf(&elem)
	if et == 0 {
		mDelMap(v.v, key)
		return
	}
	e := tElem(p)
	if tKind(e) == Interface {
		if tFlags(e)&rtEmptyI == 0 {
			panic("reflect.Value.SetMapIndex: GBC cannot convert a value to the non-empty interface type " + tString(e))
		}
		if vIsNil(v.v) {
			panic("assignment to entry in nil map")
		}
		mSetMap(v.v, key, elem, true)
		return
	}
	if et != e {
		panic(notAssignable(&"reflect.Value.SetMapIndex", et, Type{p: e}))
	}
	if vIsNil(v.v) {
		panic("assignment to entry in nil map")
	}
	mSetMap(v.v, key, elem, false)
}

// New returns an owned any holding a new zero value of type t: GBC's
// representation of Go's reflect.New(t) (a *T in an interface). Navigate
// it with MutValueOf(mut(n)).Elem(); Set moves it into a T or *T place.
func New(t Type) any {
	if t.p == 0 {
		panic("reflect: New(nil)")
	}
	creatable(t)
	return newZero(t.p)
}

// Zero returns an owned any holding the zero value of type t (nil for
// an interface type).
func Zero(t Type) any {
	if t.p == 0 {
		panic("reflect: Zero(nil)")
	}
	if t.ptr == 0 && tKind(t.p) == Interface {
		return nil
	}
	creatable(t)
	return newZero(t.p)
}

// MakeSlice returns an owned any holding a new slice of type t with n
// zero elements and capacity c (never nil, as Go's).
func MakeSlice(t Type, n int, c int) any {
	if t.Kind() != Slice {
		panic("reflect.MakeSlice of non-slice type")
	}
	if n < 0 {
		panic("reflect.MakeSlice: negative len")
	}
	if c < 0 {
		panic("reflect.MakeSlice: negative cap")
	}
	if n > c {
		panic("reflect.MakeSlice: len > cap")
	}
	if n > 0 {
		creatable(t.Elem()) // the capacity past n is zero bytes, not elements
	}
	if !tHasVt(t.p) {
		creatable(t)
	}
	return newSlice(t.p, n, c)
}

// MakeMap returns an owned any holding a new empty map of type t.
func MakeMap(t Type) any { return MakeMapWithSize(t, 0) }

// MakeMapWithSize returns an owned any holding a new empty map of type t
// with room for about n entries.
func MakeMapWithSize(t Type, n int) any {
	if t.Kind() != Map {
		panic("reflect.MakeMapWithSize of non-map type")
	}
	if n < 0 {
		n = 0
	}
	if !tHasVt(t.p) {
		creatable(t)
	}
	return newMap(t.p, n)
}
