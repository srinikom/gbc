// Package reflect: GBC standard library (docs/design/0038-type-descriptors.md,
// amendment of 2026-12-05; M42), a read-only subset of Go's reflect over
// the descriptors the compiler emits for programs that link this package.
//
// A Value borrows the value it inspects (value_gbc.go): reflect.ValueOf(&x)
// gives a Value[a] that lives no longer than the borrow of x, and every
// Value made from it (a field, element, map entry, pointee) has the same
// lifetime. Nothing in this package writes through a Value or hands out
// an owned copy of what it reflects: Interface returns a borrowed any.
// Writes go through a MutValue (mutvalue_gbc.go,
// docs/design/0057-reflect-mutvalue.md): an affine, exclusive borrow
// made by MutValueOf(mut(x)); New, Zero, MakeSlice and MakeMap return
// owned anys.
//
// Kind, StructTag (adapted from Go's reflect, BSD licence, Copyright 2009
// The Go Authors) are plain Go.
package reflect

import "strconv"

// A Kind represents the specific kind of type that a Type represents.
// GBC has no uintptr or unsafe.Pointer types: those kinds exist for
// compatibility and are never reported.
type Kind uint

// The kinds of types.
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
	Uintptr
	Float32
	Float64
	Complex64
	Complex128
	Array
	Chan
	Func
	Interface
	Map
	Pointer
	Slice
	String
	Struct
	UnsafePointer
)

// Ptr is the old name for the Pointer kind.
const Ptr = Pointer

var kindNames = []string{"invalid", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "float32", "float64", "complex64", "complex128", "array", "chan", "func", "interface", "map", "ptr", "slice", "string", "struct", "unsafe.Pointer"}

// String returns the name of k.
func (k Kind) String() string {
	if uint(k) < uint(len(kindNames)) {
		return kindNames[uint(k)]
	}
	return "kind" + strconv.Itoa(int(k))
}

// A StructTag is the tag string in a struct field.
//
// By convention, tag strings are a concatenation of optionally
// space-separated key:"value" pairs. Each key is a non-empty string
// consisting of non-control characters other than space (U+0020 ' '),
// quote (U+0022 '"'), and colon (U+003A ':'). Each value is quoted using
// U+0022 '"' characters and Go string literal syntax.
type StructTag string

// Get returns the value associated with key in the tag string. If there
// is no such key in the tag, Get returns the empty string.
func (tag StructTag) Get(key string) string {
	v, _ := tag.Lookup(key)
	return v
}

// Lookup returns the value associated with key in the tag string. If the
// key is present in the tag the value (which may be empty) is returned.
// Otherwise the returned value will be the empty string. The ok return
// value reports whether the value was explicitly set in the tag string.
func (tag StructTag) Lookup(key string) (value string, ok bool) {
	t := string(tag)
	for t != "" {
		// Skip leading space.
		i := 0
		for i < len(t) && t[i] == ' ' {
			i++
		}
		t = t[i:]
		if t == "" {
			break
		}

		// Scan to colon. A space, a quote or a control character is a
		// syntax error.
		i = 0
		for i < len(t) && t[i] > ' ' && t[i] != ':' && t[i] != '"' && t[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(t) || t[i] != ':' || t[i+1] != '"' {
			break
		}
		name := t[:i]
		t = t[i+1:]

		// Scan quoted string to find value.
		i = 1
		for i < len(t) && t[i] != '"' {
			if t[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(t) {
			break
		}
		qvalue := t[:i+1]
		t = t[i+1:]

		if key == name {
			value, err := strconv.Unquote(qvalue)
			if err != nil {
				break
			}
			return value, true
		}
	}
	return "", false
}
