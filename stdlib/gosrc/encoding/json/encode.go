// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package json

// JSON encoding, adapted from Go's encoding/json (encode.go) over GBC's
// read-only reflect: one recursive encoder switching on the value's kind
// instead of cached per-type encoder funcs, errors returned instead of
// panicking, and map entries encoded one by one and then sorted by key
// (a GBC slice cannot hold the borrowing reflect.Values).

import (
	"bytes"
	"encoding/base64"
	"math"
	"reflect"
	"strconv"
	"time"
)

// Marshal returns the JSON encoding of v: see Go's encoding/json for the
// rules (struct tags with omitempty, omitzero, string and "-", maps with
// sorted keys, []byte as base64, Marshaler and TextMarshaler).
func Marshal(v any) ([]byte, error) {
	e := encodeState{escapeHTML: true}
	if err := e.value(reflect.ValueOf(v), false); err != nil {
		return nil, err
	}
	return e.b, nil
}

// MarshalIndent is like [Marshal] but applies [Indent] to format the
// output.
func MarshalIndent(v any, prefix, indent string) ([]byte, error) {
	b, err := Marshal(v)
	if err != nil {
		return nil, err
	}
	return indentJSON(b, prefix, indent)
}

// Marshaler is the interface implemented by types that can marshal
// themselves into valid JSON.
type Marshaler interface {
	MarshalJSON() ([]byte, error)
}

// textMarshaler is encoding.TextMarshaler.
type textMarshaler interface {
	MarshalText() ([]byte, error)
}

// An UnsupportedTypeError is returned by [Marshal] when attempting
// to encode an unsupported value type.
type UnsupportedTypeError struct {
	Type reflect.Type
}

func (e *UnsupportedTypeError) Error() string {
	return "json: unsupported type: " + e.Type.String()
}

// An UnsupportedValueError is returned by [Marshal] when attempting
// to encode an unsupported value (Go's also holds the reflect.Value,
// which in GBC cannot outlive the value it borrows).
type UnsupportedValueError struct {
	Str string
}

func (e *UnsupportedValueError) Error() string {
	return "json: unsupported value: " + e.Str
}

// A MarshalerError represents an error from calling a
// [Marshaler.MarshalJSON] or encoding.TextMarshaler.MarshalText method.
type MarshalerError struct {
	Type       reflect.Type
	Err        error
	sourceFunc string
}

func (e *MarshalerError) Error() string {
	srcFunc := e.sourceFunc
	if srcFunc == "" {
		srcFunc = "MarshalJSON"
	}
	return "json: error calling " + srcFunc +
		" for type " + e.Type.String() +
		": " + e.Err.Error()
}

// Unwrap returns the underlying error.
func (e *MarshalerError) Unwrap() error { return e.Err }

// An encodeState encodes JSON into a byte slice.
type encodeState struct {
	b          []byte
	escapeHTML bool
}

// isEmptyValue reports whether v is empty for omitempty.
func isEmptyValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64,
		reflect.Interface, reflect.Pointer:
		return v.IsZero()
	}
	return false
}

// isZeroer is the IsZero method omitzero calls when a type has one.
type isZeroer interface {
	IsZero() bool
}

func isZeroValue(v reflect.Value) bool {
	if v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		if v.IsNil() {
			return true
		}
	}
	if v.CanInterface() {
		if z, ok := v.Interface().(isZeroer); ok {
			return z.IsZero()
		}
	}
	return v.IsZero()
}

// marshaler calls v's MarshalJSON or MarshalText method, if it has one:
// done reports whether it did.
func (e *encodeState) marshaler(v reflect.Value) (done bool, err error) {
	if !v.CanInterface() {
		return false, nil
	}
	switch m := v.Interface().(type) {
	case time.Time:
		if y := m.Year(); y < 0 || y >= 10000 {
			return true, &MarshalerError{v.Type(), &timeError{}, "MarshalJSON"}
		}
		e.b = append(e.b, '"')
		//gbc:take
		e.b = m.AppendFormat(e.b, time.RFC3339Nano)
		e.b = append(e.b, '"')
		return true, nil
	case Marshaler:
		b, err := m.MarshalJSON()
		if err != nil {
			return true, &MarshalerError{v.Type(), err, "MarshalJSON"}
		}
		c, err := compact(b, e.escapeHTML)
		if err != nil {
			return true, &MarshalerError{v.Type(), err, "MarshalJSON"}
		}
		e.b = append(e.b, c...)
		return true, nil
	case textMarshaler:
		b, err := m.MarshalText()
		if err != nil {
			return true, &MarshalerError{v.Type(), err, "MarshalText"}
		}
		//gbc:take
		e.b = appendString(e.b, string(b), e.escapeHTML)
		return true, nil
	}
	return false, nil
}

// timeError is the error of Time.MarshalJSON for a year outside
// [0,9999].
type timeError struct{}

func (e *timeError) Error() string {
	return "Time.MarshalJSON: year outside of range [0,9999]"
}

// value appends the JSON encoding of v; quoted is the ",string" option.
func (e *encodeState) value(v reflect.Value, quoted bool) error {
	if !v.IsValid() {
		e.b = append(e.b, "null"...)
		return nil
	}
	k := v.Kind()
	if k == reflect.Pointer || k == reflect.Interface {
		if v.IsNil() {
			e.b = append(e.b, "null"...)
			return nil
		}
		return e.value(v.Elem(), quoted && k == reflect.Pointer)
	}
	if v.CanInterface() {
		if n, ok := v.Interface().(Number); ok {
			return e.number(n.String(), quoted)
		}
	}
	if done, err := e.marshaler(v); done {
		return err
	}
	switch k {
	case reflect.Bool:
		if quoted {
			e.b = append(e.b, '"')
		}
		e.b = append(e.b, strconv.FormatBool(v.Bool())...)
		if quoted {
			e.b = append(e.b, '"')
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if quoted {
			e.b = append(e.b, '"')
		}
		e.b = append(e.b, strconv.FormatInt(v.Int(), 10)...)
		if quoted {
			e.b = append(e.b, '"')
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if quoted {
			e.b = append(e.b, '"')
		}
		e.b = append(e.b, strconv.FormatUint(v.Uint(), 10)...)
		if quoted {
			e.b = append(e.b, '"')
		}
	case reflect.Float32:
		return e.float(v.Float(), 32, quoted)
	case reflect.Float64:
		return e.float(v.Float(), 64, quoted)
	case reflect.String:
		if quoted {
			inner := appendString(nil, v.String(), e.escapeHTML)
			//gbc:take
			e.b = appendString(e.b, string(inner), false)
		} else {
			//gbc:take
			e.b = appendString(e.b, v.String(), e.escapeHTML)
		}
	case reflect.Struct:
		return e.structValue(v)
	case reflect.Map:
		return e.mapValue(v)
	case reflect.Slice:
		if v.IsNil() {
			e.b = append(e.b, "null"...)
			return nil
		}
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return e.bytes(v)
		}
		return e.array(v)
	case reflect.Array:
		return e.array(v)
	default:
		return &UnsupportedTypeError{v.Type()}
	}
	return nil
}

// number appends the JSON number n (a Number).
func (e *encodeState) number(n string, quoted bool) error {
	if n == "" {
		n = "0" // Number's zero-value is treated as "0"
	}
	if !isValidNumber(n) {
		return &numberError{n}
	}
	if quoted {
		e.b = append(e.b, '"')
	}
	e.b = append(e.b, n...)
	if quoted {
		e.b = append(e.b, '"')
	}
	return nil
}

// numberError is Go's error for an invalid Number literal.
type numberError struct {
	n string
}

func (e *numberError) Error() string {
	return "json: invalid number literal " + strconv.Quote(e.n)
}

// float appends f, a float64 or (bits 32) a float32 value, as Go's
// floatEncoder does (ES6 number format).
func (e *encodeState) float(f float64, bits int, quoted bool) error {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return &UnsupportedValueError{strconv.FormatFloat(f, 'g', -1, bits)}
	}
	if quoted {
		e.b = append(e.b, '"')
	}
	// Convert as if by ES6 number to string conversion.
	// This matches most other JSON generators.
	// Like fmt %g, but the exponent cutoffs are different
	// and exponents themselves are not padded to two digits.
	abs := math.Abs(f)
	fmt := byte('f')
	if abs != 0 {
		if bits == 64 && (abs < 1e-6 || abs >= 1e21) || bits == 32 && (float32(abs) < 1e-6 || float32(abs) >= 1e21) {
			fmt = 'e'
		}
	}
	s := strconv.FormatFloat(f, fmt, -1, bits)
	if fmt == 'e' {
		// clean up e-09 to e-9
		n := len(s)
		if n >= 4 && s[n-4] == 'e' && s[n-3] == '-' && s[n-2] == '0' {
			s = s[:n-2] + s[n-1:]
		}
	}
	e.b = append(e.b, s...)
	if quoted {
		e.b = append(e.b, '"')
	}
	return nil
}

// bytes appends the []byte v as a base64 string.
func (e *encodeState) bytes(v reflect.Value) error {
	n := v.Len()
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[i] = byte(v.Index(i).Uint())
	}
	e.b = append(e.b, '"')
	//gbc:take
	e.b = base64.StdEncoding.AppendEncode(e.b, b)
	e.b = append(e.b, '"')
	return nil
}

func (e *encodeState) array(v reflect.Value) error {
	e.b = append(e.b, '[')
	n := v.Len()
	for i := 0; i < n; i++ {
		if i > 0 {
			e.b = append(e.b, ',')
		}
		if err := e.value(v.Index(i), false); err != nil {
			return err
		}
	}
	e.b = append(e.b, ']')
	return nil
}

func (e *encodeState) structValue(v reflect.Value) error {
	fields := typeFields(v.Type())
	next := byte('{')
	for i := 0; i < len(fields); i++ {
		f := &fields[i]
		// Find the nested struct field by following f.index.
		fv := v
		skip := false
		for _, j := range f.index {
			if fv.Kind() == reflect.Pointer {
				if fv.IsNil() {
					skip = true
					break
				}
				fv = fv.Elem()
			}
			fv = fv.Field(j)
		}
		if skip {
			continue
		}
		if f.omitEmpty && isEmptyValue(fv) {
			continue
		}
		if f.omitZero && isZeroValue(fv) {
			continue
		}
		e.b = append(e.b, next)
		next = ','
		if e.escapeHTML {
			e.b = append(e.b, f.nameEsc...)
		} else {
			e.b = append(e.b, f.nameRaw...)
		}
		if err := e.value(fv, f.quoted); err != nil {
			return err
		}
	}
	if next == '{' {
		e.b = append(e.b, "{}"...)
	} else {
		e.b = append(e.b, '}')
	}
	return nil
}

// A mapEntry is a map entry's resolved key and encoded value.
type mapEntry struct {
	key string
	val []byte
}

// keyKind reports whether map keys of type t are strings or integers.
func keyKind(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}

// mayMarshalText reports whether t can have a MarshalText method. GBC's
// reflect has no method sets: a named type of a package may, and its
// keys are checked one by one (so an empty map of such a key type
// without the method encodes as {} where Go reports the type).
func mayMarshalText(t reflect.Type) bool { return t.Name() != "" && t.PkgPath() != "" }

// mapKey returns the JSON object key of the map key k; ok is false if
// k's type has no key encoding.
func mapKey(k reflect.Value) (string, bool, error) {
	if k.Kind() == reflect.String {
		return k.String(), true, nil
	}
	if k.CanInterface() {
		if tm, ok := k.Interface().(textMarshaler); ok {
			b, err := tm.MarshalText()
			if err != nil {
				return "", true, &MarshalerError{k.Type(), err, "MarshalText"}
			}
			return string(b), true, nil
		}
	}
	switch k.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(k.Int(), 10), true, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(k.Uint(), 10), true, nil
	}
	return "", false, nil
}

func (e *encodeState) mapValue(v reflect.Value) error {
	if v.IsNil() {
		e.b = append(e.b, "null"...)
		return nil
	}
	kt := v.Type().Key()
	if !keyKind(kt) && !mayMarshalText(kt) {
		return &UnsupportedTypeError{v.Type()}
	}
	var entries []mapEntry
	it := v.MapRange()
	for it.Next() {
		key, ok, err := mapKey(it.Key())
		if err != nil {
			return err
		}
		if !ok {
			return &UnsupportedTypeError{v.Type()}
		}
		sub := encodeState{escapeHTML: e.escapeHTML}
		if err := sub.value(it.Value(), false); err != nil {
			return err
		}
		entries = append(entries, mapEntry{key, sub.b})
	}
	// Sort the entries by key.
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0 && entries[j].key < entries[j-1].key; j-- {
			entries[j], entries[j-1] = entries[j-1], entries[j]
		}
	}
	e.b = append(e.b, '{')
	for i := 0; i < len(entries); i++ {
		if i > 0 {
			e.b = append(e.b, ',')
		}
		//gbc:take
		e.b = appendString(e.b, entries[i].key, e.escapeHTML)
		e.b = append(e.b, ':')
		e.b = append(e.b, entries[i].val...)
	}
	e.b = append(e.b, '}')
	return nil
}

// isValidNumber reports whether s is a valid JSON number literal.
func isValidNumber(s string) bool {
	// This function implements the JSON numbers grammar.
	// See https://tools.ietf.org/html/rfc7159#section-6
	// and https://www.json.org/img/number.png

	if s == "" {
		return false
	}

	// Optional -
	if s[0] == '-' {
		s = s[1:]
		if s == "" {
			return false
		}
	}

	// Digits
	switch {
	default:
		return false

	case s[0] == '0':
		s = s[1:]

	case '1' <= s[0] && s[0] <= '9':
		s = s[1:]
		for len(s) > 0 && '0' <= s[0] && s[0] <= '9' {
			s = s[1:]
		}
	}

	// . followed by 1 or more digits.
	if len(s) >= 2 && s[0] == '.' && '0' <= s[1] && s[1] <= '9' {
		s = s[2:]
		for len(s) > 0 && '0' <= s[0] && s[0] <= '9' {
			s = s[1:]
		}
	}

	// e or E followed by an optional - or + and
	// 1 or more digits.
	if len(s) >= 2 && (s[0] == 'e' || s[0] == 'E') {
		s = s[1:]
		if s[0] == '+' || s[0] == '-' {
			s = s[1:]
			if s == "" {
				return false
			}
		}
		for len(s) > 0 && '0' <= s[0] && s[0] <= '9' {
			s = s[1:]
		}
	}

	// Make sure we are at the end.
	return s == ""
}

// A Number represents a JSON number literal.
type Number string

// String returns the literal text of the number.
func (n Number) String() string { return string(n) }

// Float64 returns the number as a float64.
func (n Number) Float64() (float64, error) {
	return strconv.ParseFloat(string(n), 64)
}

// Int64 returns the number as an int64.
func (n Number) Int64() (int64, error) {
	return strconv.ParseInt(string(n), 10, 64)
}

// RawMessage is a raw encoded JSON value: it is written as is (compacted).
type RawMessage []byte

// MarshalJSON returns m as the JSON encoding of m ("null" for an empty
// m: GBC's empty slices are nil).
func (m RawMessage) MarshalJSON() ([]byte, error) {
	if len(m) == 0 {
		return []byte("null"), nil
	}
	return bytes.Clone(m), nil
}

// UnmarshalJSON sets *m to a copy of data.
func (m *RawMessage) UnmarshalJSON(data []byte) error {
	*m = append(RawMessage(nil), data...)
	return nil
}
