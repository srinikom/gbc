// Copyright 2010 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package json

// JSON decoding, adapted from Go's encoding/json (decode.go): the
// scanning state, the errors and the generic values (map[string]any,
// []any) are here, in Go; the walk that stores into the borrowed target
// (Go's value, array, object and literalStore over reflect) is in
// decode_gbc.go, on the package-private write path of
// docs/design/0038-type-descriptors.md amendment A3.

import (
	"reflect"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Unmarshaler is the interface implemented by types that can unmarshal a
// JSON description of themselves (GBC: a mutating method,
// UnmarshalJSON(mut, view[byte]) error; see decode_gbc.go).

// An UnmarshalTypeError describes a JSON value that was not appropriate
// for a value of a specific Go type.
type UnmarshalTypeError struct {
	Value  string       // description of JSON value - "bool", "array", "number -5"
	Type   reflect.Type // type of Go value it could not be assigned to
	Offset int64        // error occurred after reading Offset bytes
	Struct string       // name of the struct type containing the field
	Field  string       // the full path from root node to the field, include embedded struct

	typ string // Type.String() (also for an interface type, which GBC's TypeOf does not return)
}

func (e *UnmarshalTypeError) Error() string {
	t := e.typ
	if t == "" {
		t = e.Type.String()
	}
	if e.Struct != "" || e.Field != "" {
		return "json: cannot unmarshal " + e.Value + " into Go struct field " + e.Struct + "." + e.Field + " of type " + t
	}
	return "json: cannot unmarshal " + e.Value + " into Go value of type " + t
}

// An InvalidUnmarshalError describes an invalid argument passed to
// Unmarshal (in GBC the argument is a borrow and is never nil: kept for
// Go programs that name it).
type InvalidUnmarshalError struct {
	Type reflect.Type
}

func (e *InvalidUnmarshalError) Error() string {
	return "json: Unmarshal(nil)"
}

// A createError reports a target GBC cannot create a value of (its zero
// value is not all zero bytes: a user Drop, or a reference).
type createError struct {
	typ string
}

func (e *createError) Error() string {
	return "json: cannot unmarshal into Go value of type " + e.typ + ": GBC cannot create a value of this type"
}

// A decodeState represents the state while decoding a JSON value.
type decodeState struct {
	data       []byte
	off        int // next read offset in data
	opcode     int // last read result
	scan       scanner
	errStruct  string   // the struct of the field being decoded
	errFields  []string // the field path
	inStruct   bool
	savedError error

	useNumber             bool
	disallowUnknownFields bool
}

// readIndex returns the position of the last byte read.
func (d *decodeState) readIndex() int {
	return d.off - 1
}

// phasePanicMsg is used as a panic message when we end up with something
// that shouldn't happen. It can indicate a bug in the JSON decoder, or
// that something is editing the data slice while the decoder executes.
const phasePanicMsg = "JSON decoder out of sync - data changing underfoot?"

func (d *decodeState) init(data []byte) {
	d.data = append([]byte(nil), data...)
	d.off = 0
	d.savedError = nil
	d.errStruct = ""
	d.errFields = nil
	d.inStruct = false
}

// saveError saves the first err it is called with.
func (d *decodeState) saveError(err error) {
	if d.savedError == nil {
		d.savedError = err
	}
}

// takeError returns the saved error and forgets it.
func (d *decodeState) takeError() error {
	//gbc:take
	err := d.savedError
	return err
}

// typeError saves an UnmarshalTypeError for a value of type t (typ: its
// string) in the current field context (Go's addErrorContext).
func (d *decodeState) typeError(value string, t reflect.Type, typ string, off int) {
	e := &UnmarshalTypeError{Value: value, Type: t, Offset: int64(off), typ: typ}
	if d.inStruct {
		e.Struct = d.errStruct
		e.Field = strings.Join(d.errFields, ".")
	}
	d.saveError(e)
}

// literalError is Go's error for a misused ",string" option.
func (d *decodeState) quotedError(item []byte, typ string) error {
	return &quotedErr{"json: invalid use of ,string struct tag, trying to unmarshal " + strconv.Quote(string(item)) + " into " + typ}
}

// quotedErr is an error with a fixed message.
type quotedErr struct {
	msg string
}

func (e *quotedErr) Error() string { return e.msg }

// skip scans to the end of what was started.
func (d *decodeState) skip() {
	depth := len(d.scan.parseState)
	for {
		op := d.scan.step(d.data[d.off])
		d.off++
		if len(d.scan.parseState) < depth {
			d.opcode = op
			return
		}
	}
}

// scanNext processes the byte at d.data[d.off].
func (d *decodeState) scanNext() {
	if d.off < len(d.data) {
		d.opcode = d.scan.step(d.data[d.off])
		d.off++
	} else {
		d.opcode = d.scan.eof()
		d.off = len(d.data) + 1 // mark processed EOF with len+1
	}
}

// scanWhile processes bytes in d.data[d.off:] until it
// receives a scan code not equal to op.
func (d *decodeState) scanWhile(op int) {
	for d.off < len(d.data) {
		newOp := d.scan.step(d.data[d.off])
		d.off++
		if newOp != op {
			d.opcode = newOp
			return
		}
	}

	d.off = len(d.data) + 1 // mark processed EOF with len+1
	d.opcode = d.scan.eof()
}

// rescanLiteral is similar to scanWhile(scanContinue), but it specialises
// the common case where we're decoding a literal. The decoder scans the
// input twice, once for syntax errors and to check the length of the
// value, and the second to perform the decoding.
func (d *decodeState) rescanLiteral() {
	i := d.off
	n := len(d.data)
	switch d.data[i-1] {
	case '"': // string
		for i < n {
			c := d.data[i]
			if c == '\\' {
				i += 2 // escaped char
				continue
			}
			i++
			if c == '"' {
				break // tokenize the closing quote too
			}
		}
	case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '-': // number
		for i < n && isNumberByte(d.data[i]) {
			i++
		}
	case 't': // true
		i += len("rue")
	case 'f': // false
		i += len("alse")
	case 'n': // null
		i += len("ull")
	}
	if i < n {
		d.opcode = d.scan.stateEndValue(d.data[i])
	} else {
		d.opcode = scanEnd
	}
	d.off = i + 1
}

func isNumberByte(c byte) bool {
	return '0' <= c && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-'
}

// literal copies the literal that started at start and was just
// rescanned.
func (d *decodeState) literal(start int) []byte {
	return append([]byte(nil), d.data[start:d.readIndex()]...)
}

// skipped copies the array or object that started at start and was
// just skipped.
func (d *decodeState) skipped(start int) []byte {
	return append([]byte(nil), d.data[start:d.off]...)
}

// key unquotes the object key that started at start.
func (d *decodeState) key(start int) string {
	key, ok := unquote(d.data[start:d.readIndex()])
	if !ok {
		panic(phasePanicMsg)
	}
	return key
}

// pushField enters field name of struct st (the error context); it
// returns the previous context for popField.
func (d *decodeState) pushField(st string, names []string) (string, int, bool) {
	ps, pn, pi := d.errStruct, len(d.errFields), d.inStruct
	for _, n := range names {
		d.errFields = append(d.errFields, n)
	}
	d.errStruct = st
	d.inStruct = true
	return ps, pn, pi
}

func (d *decodeState) popField(ps string, pn int, pi bool) {
	d.errFields = d.errFields[:pn]
	d.errStruct = ps
	d.inStruct = pi
}

// convertNumber converts the number literal s to a float64 or a Number
// depending on the setting of d.useNumber.
func (d *decodeState) convertNumber(s string) (any, error) {
	if d.useNumber {
		return Number(s), nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, &UnmarshalTypeError{Value: "number " + s, Offset: int64(d.off), typ: "float64"}
	}
	return f, nil
}

// The xxxInterface routines build up a value to be stored
// in an empty interface. They are not strictly necessary,
// but they avoid the weight of reflection in this common case.

// valueInterface is like value but returns any.
func (d *decodeState) valueInterface() any {
	switch d.opcode {
	case scanBeginArray:
		val := d.arrayInterface()
		d.scanNext()
		return val
	case scanBeginObject:
		val := d.objectInterface()
		d.scanNext()
		return val
	case scanBeginLiteral:
		return d.literalInterface()
	}
	panic(phasePanicMsg)
}

// arrayInterface is like array but returns []any.
func (d *decodeState) arrayInterface() []any {
	var v []any
	for {
		// Look ahead for ] - can only happen on first iteration.
		d.scanWhile(scanSkipSpace)
		if d.opcode == scanEndArray {
			break
		}

		v = append(v, d.valueInterface())

		// Next token must be , or ].
		if d.opcode == scanSkipSpace {
			d.scanWhile(scanSkipSpace)
		}
		if d.opcode == scanEndArray {
			break
		}
		if d.opcode != scanArrayValue {
			panic(phasePanicMsg)
		}
	}
	return v
}

// objectInterface is like object but returns map[string]any.
func (d *decodeState) objectInterface() map[string]any {
	m := make(map[string]any)
	for {
		// Read opening " of string key or closing }.
		d.scanWhile(scanSkipSpace)
		if d.opcode == scanEndObject {
			// closing } - can only happen on first iteration.
			break
		}
		if d.opcode != scanBeginLiteral {
			panic(phasePanicMsg)
		}

		// Read string key.
		start := d.readIndex()
		d.rescanLiteral()
		key := d.key(start)

		// Read : before value.
		if d.opcode == scanSkipSpace {
			d.scanWhile(scanSkipSpace)
		}
		if d.opcode != scanObjectKey {
			panic(phasePanicMsg)
		}
		d.scanWhile(scanSkipSpace)

		// Read value.
		m[key] = d.valueInterface()

		// Next token must be , or }.
		if d.opcode == scanSkipSpace {
			d.scanWhile(scanSkipSpace)
		}
		if d.opcode == scanEndObject {
			break
		}
		if d.opcode != scanObjectValue {
			panic(phasePanicMsg)
		}
	}
	return m
}

// literalInterface consumes and returns a literal from d.data[d.off-1:]
// and it reads the following byte ahead. The first byte of the literal
// has been read already (that's how the caller knows it's a literal).
func (d *decodeState) literalInterface() any {
	// All bytes inside literal return scanContinue op code.
	start := d.readIndex()
	d.rescanLiteral()
	return d.literalValue(d.literal(start))
}

// literalValue is the value of the literal item in an empty interface.
func (d *decodeState) literalValue(item []byte) any {
	switch c := item[0]; c {
	case 'n': // null
		return nil

	case 't', 'f': // true, false
		return c == 't'

	case '"': // string
		s, ok := unquote(item)
		if !ok {
			panic(phasePanicMsg)
		}
		return s

	default: // number
		if c != '-' && (c < '0' || c > '9') {
			panic(phasePanicMsg)
		}
		n, err := d.convertNumber(string(item))
		if err != nil {
			d.saveError(err)
		}
		return n
	}
}

// foldName returns a folded string such that foldName(x) == foldName(y)
// is identical to bytes.EqualFold(x, y).
func foldName(in string) string {
	var out []byte
	for i := 0; i < len(in); {
		// Handle single-byte ASCII.
		if c := in[i]; c < utf8.RuneSelf {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			out = append(out, c)
			i++
			continue
		}
		// Handle multi-byte Unicode.
		r, n := utf8.DecodeRuneInString(in[i:])
		out = utf8.AppendRune(out, foldRune(r))
		i += n
	}
	return string(out)
}

// foldRune returns the smallest rune for all runes in the same fold set.
func foldRune(r rune) rune {
	for {
		r2 := unicode.SimpleFold(r)
		if r2 <= r {
			return r2
		}
		r = r2
	}
}

// lookupField returns the index in fields of the field named key: an
// exact match first, else the first case-insensitive one (-1: none).
func lookupField(fields []field, key string) int {
	for i := range fields {
		if fields[i].name == key {
			return i
		}
	}
	fk := foldName(key)
	for i := range fields {
		if foldName(fields[i].name) == fk {
			return i
		}
	}
	return -1
}

// fieldNames returns the names of the embedded fields on the way to f
// (from t) and f's name: the error context's path.
func fieldNames(t reflect.Type, f *field) []string {
	var names []string
	for k := 0; k < len(f.index)-1; k++ {
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		sf := t.Field(f.index[k])
		names = append(names, sf.Name)
		t = sf.Type
	}
	return append(names, f.name)
}
