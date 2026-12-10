//go:build gbc

package json

// JSON decoding into a borrowed target (docs/design/0038-type-descriptors.md,
// amendment A3): Go's value, array, object and literalStore over the
// package-private write path. The target v is a mut[any] the caller
// lent; every place reached from it (a field, an element, a map value, a
// box's pointee) reborrows it, and nothing is kept after a call. Values
// are only created when their zero value is all zero bytes, and nothing
// is written through or replaces a reference.

import (
	"encoding/base64"
	"reflect"
	"strconv"
	"time"
)

// The write path (runtime/gbc_std.h, "encoding/json's write path").
func wHolds(v mut[any]) bool
func wKind(v mut[any]) int
func wSize(v mut[any]) int
func wTypeStr(v mut[any]) string
func wFlags(v mut[any]) int
func wElemFlags(v mut[any]) int
func wElemKind(v mut[any]) int
func wKeyKind(v mut[any]) int
func wKeySize(v mut[any]) int
func wKeyStr(v mut[any]) string
func wArrayLen(v mut[any]) int
func wIsNil(v mut[any]) bool
func wHoldsPtr(v mut[any]) bool
func wIfaceElem[a lifetime](v mut[any, a]) mut[any, a]
func wField[a lifetime](v mut[any, a], i int) mut[any, a]
func wIndex[a lifetime](v mut[any, a], i int) mut[any, a]
func wElem[a lifetime](v mut[any, a]) mut[any, a]
func wZero(v mut[any])
func wMakeEmpty(v mut[any])
func wLen(v mut[any]) int
func wSetLen(v mut[any], n int)
func wMapStr[a lifetime](v mut[any, a], k string) mut[any, a]
func wMapInt[a lifetime](v mut[any, a], k int64) mut[any, a]
func wSetInt(v mut[any], n int64)
func wSetUint(v mut[any], n uint64)
func wSetFloat(v mut[any], f float64)
func wSetBool(v mut[any], b bool)
func wSetString(v mut[any], s string)
func wSetBytes(v mut[any], b []byte)
func wSetAny(v mut[any], x any)

// Kinds (reflect.Kind) and type flags (GBC_RT_*).
const (
	kBool      = 1
	kInt       = 2
	kInt64     = 6
	kUint      = 7
	kUint8     = 8
	kUint64    = 11
	kFloat32   = 13
	kFloat64   = 14
	kArray     = 17
	kInterface = 20
	kMap       = 21
	kPointer   = 22
	kSlice     = 23
	kString    = 24
	kStruct    = 25

	rtZero   = 1 // the zero value is all zero bytes: GBC can create one
	rtEmptyI = 4 // the empty interface
	rtRef    = 8 // a reference: never written through or replaced
)

func isInt(k int) bool { return k >= kInt && k <= kInt64 }

// intOverflows reports whether n does not fit a signed integer of size
// bytes (Value.OverflowInt).
func intOverflows(n int64, size int) bool {
	if size >= 8 {
		return false
	}
	lim := int64(1) << uint(size*8-1)
	return n < -lim || n >= lim
}

// uintOverflows reports whether n does not fit an unsigned integer of
// size bytes.
func uintOverflows(n uint64, size int) bool {
	if size >= 8 {
		return false
	}
	return n >= uint64(1)<<uint(size*8)
}
func isUint(k int) bool { return k >= kUint && k <= kUint64 }

// Unmarshaler is the interface implemented by types that can unmarshal a
// JSON description of themselves. The input can be assumed to be a valid
// encoding of a JSON value. UnmarshalJSON must copy the JSON data if it
// wishes to retain the data after returning (in GBC it is a view).
type Unmarshaler interface {
	UnmarshalJSON(mut, data view[byte]) error
}

// textUnmarshaler is encoding.TextUnmarshaler.
type textUnmarshaler interface {
	UnmarshalText(mut, text view[byte]) error
}

// Unmarshal parses the JSON-encoded data and stores the result in the
// value v borrows (Go input: json.Unmarshal(data, &x) lends x mutably).
// See Go's encoding/json for the rules; a syntax error is reported
// before anything is stored.
func Unmarshal(data view[byte], v mut[any]) error {
	var d decodeState
	if err := checkValid(data, mut(d.scan)); err != nil {
		return err
	}
	d.init(data)
	return d.unmarshal(v)
}

func (d mut[decodeState]) unmarshal(v mut[any]) error {
	if !wHolds(v) {
		// a nil interface variable lent mutably borrows no value
		return &InvalidUnmarshalError{}
	}
	d.scan.reset()
	d.scanWhile(scanSkipSpace)
	if err := d.value(v); err != nil {
		return err
	}
	return d.takeError()
}

// typeErr saves an UnmarshalTypeError for the place v.
func (d mut[decodeState]) typeErr(value ref[string], v mut[any], off int) {
	t := reflect.TypeOf(v)
	if wKind(v) == kInterface {
		t = reflect.Type{}
	}
	ts := wTypeStr(v)
	d.typeError(value, t, &ts, off)
}

// skipValue consumes the value at the current position.
func (d mut[decodeState]) skipValue() {
	switch d.opcode {
	case scanBeginArray, scanBeginObject:
		d.skip()
		d.scanNext()
	case scanBeginLiteral:
		d.rescanLiteral()
	default:
		panic(phasePanicMsg)
	}
}

// value consumes a JSON value from d.data[d.off-1:], decoding into v.
//
// An interface holding a non-nil pointer to a struct or an array is
// decoded through it, unless the value is null (Go's indirect; an any
// variable is lent itself, 0076 decision 1 (A)).
func (d mut[decodeState]) value(v mut[any]) error {
	switch d.opcode {
	case scanBeginArray, scanBeginObject:
		if wHoldsPtr(v) {
			if err := d.compound(wIfaceElem(v)); err != nil {
				return err
			}
		} else if err := d.compound(v); err != nil {
			return err
		}
		d.scanNext()
	case scanBeginLiteral:
		start := d.readIndex()
		d.rescanLiteral()
		item := d.literal(start)
		if item[0] != 'n' && wHoldsPtr(v) {
			return d.literalStore(item[:], wIfaceElem(v), false)
		}
		return d.literalStore(item[:], v, false)
	default:
		panic(phasePanicMsg)
	}
	return nil
}

// box follows the box v for a value that is not null: false (with the
// error saved, the value skipped) if GBC cannot.
func (d mut[decodeState]) boxOK(v mut[any], what ref[string]) bool {
	if wFlags(v)&rtRef != 0 {
		off := d.readIndex()
		d.typeErr(what, v, off)
		return false
	}
	if wIsNil(v) && wElemFlags(v)&rtZero == 0 {
		d.saveError(&createError{wTypeStr(v)})
		return false
	}
	return true
}

// compound decodes the array or object that starts at the current
// position (Go's array and object after indirect).
func (d mut[decodeState]) compound(v mut[any]) error {
	what := "object"
	if d.opcode == scanBeginArray {
		what = "array"
	}
	if wKind(v) == kPointer {
		if !d.boxOK(v, &what) {
			d.skip()
			return nil
		}
		return d.compound(wElem(v))
	}
	switch u := v.(type) {
	case Unmarshaler:
		start := d.readIndex()
		d.skip()
		item := d.skipped(start)
		return u.UnmarshalJSON(item[:])
	case textUnmarshaler:
		off := d.off
		d.typeErr(&what, v, off)
		d.skip()
		return nil
	case time.Time:
		d.skip()
		return &quotedErr{"Time.UnmarshalJSON: input is not a JSON string"}
	}
	if what == "array" {
		return d.array(v)
	}
	return d.object(v)
}

func (d mut[decodeState]) array(v mut[any]) error {
	k := wKind(v)
	switch {
	case k == kInterface && wFlags(v)&rtEmptyI != 0:
		x := d.arrayInterface()
		wSetAny(v, x)
		return nil
	case k == kSlice && wElemFlags(v)&rtZero == 0:
		d.saveError(&createError{wTypeStr(v)})
		d.skip()
		return nil
	case k != kArray && k != kSlice:
		off := d.off
		d.typeErr(&"array", v, off)
		d.skip()
		return nil
	}

	i := 0
	for {
		// Look ahead for ] - can only happen on first iteration.
		d.scanWhile(scanSkipSpace)
		if d.opcode == scanEndArray {
			break
		}

		// Expand slice length, growing the slice if necessary.
		n := 0
		if k == kSlice {
			if i >= wLen(v) {
				wSetLen(v, i+1)
			}
			n = wLen(v)
		} else {
			n = wArrayLen(v)
		}

		if i < n {
			// Decode into element.
			if err := d.value(wIndex(v, i)); err != nil {
				return err
			}
		} else {
			// Ran out of fixed array: skip.
			d.skipValue()
		}
		i++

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

	if k == kArray {
		if wElemFlags(v)&rtZero != 0 {
			for ; i < wArrayLen(v); i++ {
				wZero(wIndex(v, i)) // zero remainder of array
			}
		}
	} else if i == 0 {
		wMakeEmpty(v) // Go: v.Set(reflect.MakeSlice(v.Type(), 0, 0))
	} else if i < wLen(v) {
		wSetLen(v, i) // truncate the slice
	}
	return nil
}

func (d mut[decodeState]) object(v mut[any]) error {
	k := wKind(v)
	if k == kInterface && wFlags(v)&rtEmptyI != 0 {
		x := d.objectInterface()
		wSetAny(v, x)
		return nil
	}
	var fields []field
	var st reflect.Type
	switch k {
	case kMap:
		kk := wKeyKind(v)
		if kk != kString && !isInt(kk) && !isUint(kk) {
			// GBC: no TextUnmarshaler map keys
			off := d.off
			d.typeErr(&"object", v, off)
			d.skip()
			return nil
		}
		if wElemFlags(v)&rtZero == 0 {
			d.saveError(&createError{wTypeStr(v)})
			d.skip()
			return nil
		}
		if wIsNil(v) {
			wMakeEmpty(v) // Go: v.Set(reflect.MakeMap(t))
		}
	case kStruct:
		st = reflect.TypeOf(v)
		fields = typeFields(st)
	default:
		off := d.off
		d.typeErr(&"object", v, off)
		d.skip()
		return nil
	}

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

		// Read key.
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

		if k == kMap {
			if err := d.mapValue(v, key, start); err != nil {
				return err
			}
		} else {
			fi := lookupField(fields[:], &key)
			if fi >= 0 {
				f := &fields[fi]
				names := fieldNames(st, f)
				sname := st.Name()
				ps, pn, pi := d.pushField(&sname, names[:])
				err := d.fieldValue(v, f.index[:], f.quoted)
				d.popField(&ps, pn, pi)
				if err != nil {
					return err
				}
			} else {
				if d.disallowUnknownFields {
					d.saveError(&quotedErr{"json: unknown field " + strconv.Quote(&key)})
				}
				d.skipValue()
			}
		}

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
	return nil
}

// mapValue decodes the value of key into the map v.
func (d mut[decodeState]) mapValue(v mut[any], key string, start int) error {
	kk := wKeyKind(v)
	if kk == kString {
		return d.value(wMapStr(v, key))
	}
	size := wKeySize(v)
	desc := "number " + key
	if isInt(kk) {
		n, err := strconv.ParseInt(&key, 10, 64)
		if err != nil || intOverflows(n, size) {
			kt := wKeyStr(v)
			d.typeError(&desc, reflect.Type{}, &kt, start+1)
			d.skipValue()
			return nil
		}
		return d.value(wMapInt(v, n))
	}
	n, err := strconv.ParseUint(&key, 10, 64)
	if err != nil || uintOverflows(n, size) {
		kt := wKeyStr(v)
		d.typeError(&desc, reflect.Type{}, &kt, start+1)
		d.skipValue()
		return nil
	}
	return d.value(wMapInt(v, int64(n)))
}

// fieldValue decodes the value into the field at index (a path through
// embedded structs) of v.
func (d mut[decodeState]) fieldValue(v mut[any], index view[int], quoted bool) error {
	if len(index) > 0 && wKind(v) == kPointer {
		// an embedded box on the way
		if wIsNil(v) && (wFlags(v)&rtRef != 0 || wElemFlags(v)&rtZero == 0) {
			d.saveError(&createError{wTypeStr(v)})
			d.skipValue()
			return nil
		}
		return d.fieldValue(wElem(v), index, quoted)
	}
	if len(index) > 0 {
		if len(index) > 1 {
			sf := reflect.TypeOf(v).Field(index[0])
			if !sf.IsExported() && sf.Type.Kind() == reflect.Pointer && wIsNil(wField(v, index[0])) {
				d.saveError(&quotedErr{"json: cannot set embedded pointer to unexported struct: " + sf.Type.Elem().String()})
				d.skipValue()
				return nil
			}
		}
		return d.fieldValue(wField(v, index[0]), index[1:], quoted)
	}
	if !quoted {
		return d.value(v)
	}
	// ",string": the value is a JSON string holding a literal
	switch d.opcode {
	case scanBeginArray, scanBeginObject:
		d.skip()
		d.scanNext()
	case scanBeginLiteral:
		start := d.readIndex()
		d.rescanLiteral()
		item := d.literal(start)
		switch item[0] {
		case 'n':
			null := []byte("null")
			return d.literalStore(null[:], v, false)
		case '"':
			s, _ := unquote(item[:])
			b := []byte(s)
			return d.literalStore(b[:], v, true)
		}
	}
	ts := wTypeStr(v)
	d.saveError(&quotedErr{"json: invalid use of ,string struct tag, trying to unmarshal unquoted value into " + ts})
	return nil
}

// literalKind is the description of a non-string literal in errors.
func literalKind(c byte) string {
	switch c {
	case 'n':
		return "null"
	case 't', 'f':
		return "bool"
	}
	return "number"
}

// literalStore decodes a literal stored in item into v. fromQuoted
// indicates whether this literal came from unwrapping a string from the
// ",string" struct tag option.
func (d mut[decodeState]) literalStore(item view[byte], v mut[any], fromQuoted bool) error {
	// Check for unmarshaler.
	if len(item) == 0 {
		// Empty string given.
		ts := wTypeStr(v)
		d.saveError(d.quotedError(item, &ts))
		return nil
	}
	isNull := item[0] == 'n' // null
	if wKind(v) == kPointer {
		if isNull {
			if wFlags(v)&rtRef != 0 {
				off := d.readIndex()
				d.typeErr(&"null", v, off)
				return nil
			}
			wZero(v)
			return nil
		}
		lk := literalKind(item[0])
		if item[0] == '"' {
			lk = "string"
		}
		if !d.boxOK(v, &lk) {
			return nil
		}
		return d.literalStore(item, wElem(v), fromQuoted)
	}
	if !isNull {
		switch u := v.(type) {
		case Unmarshaler:
			return u.UnmarshalJSON(item)
		case time.Time:
			if item[0] != '"' || len(item) < 2 {
				return &quotedErr{"Time.UnmarshalJSON: input is not a JSON string"}
			}
			ts := string(item[1 : len(item)-1])
			t, err := time.Parse(&"2006-01-02T15:04:05Z07:00", &ts)
			if err != nil {
				return err
			}
			*u = t
			return nil
		case textUnmarshaler:
			if item[0] != '"' {
				ts := wTypeStr(v)
				if fromQuoted {
					d.saveError(d.quotedError(item, &ts))
					return nil
				}
				lk := literalKind(item[0])
				off := d.readIndex()
				d.typeErr(&lk, v, off)
				return nil
			}
			s, ok := unquote(item)
			if !ok {
				ts := wTypeStr(v)
				return d.quotedError(item, &ts)
			}
			b := []byte(s)
			return u.UnmarshalText(b[:])
		}
	} else {
		switch u := v.(type) {
		case Unmarshaler:
			return u.UnmarshalJSON(item)
		}
	}

	k := wKind(v)
	switch c := item[0]; c {
	case 'n': // null
		if fromQuoted && string(item) != "null" {
			ts := wTypeStr(v)
			d.saveError(d.quotedError(item, &ts))
			break
		}
		switch k {
		case kInterface, kMap, kSlice:
			wZero(v)
		}
	case 't', 'f': // true, false
		value := item[0] == 't'
		if fromQuoted && string(item) != "true" && string(item) != "false" {
			ts := wTypeStr(v)
			d.saveError(d.quotedError(item, &ts))
			break
		}
		switch {
		case k == kBool:
			wSetBool(v, value)
		case k == kInterface && wFlags(v)&rtEmptyI != 0:
			x := d.literalValue(item)
			wSetAny(v, x)
		case fromQuoted:
			ts := wTypeStr(v)
			d.saveError(d.quotedError(item, &ts))
		default:
			off := d.readIndex()
			d.typeErr(&"bool", v, off)
		}

	case '"': // string
		s, ok := unquote(item)
		if !ok {
			ts := wTypeStr(v)
			if fromQuoted {
				return d.quotedError(item, &ts)
			}
			panic(phasePanicMsg)
		}
		switch {
		case k == kSlice && wElemKind(v) == kUint8:
			b, err := base64.StdEncoding.DecodeString(&s)
			if err != nil {
				d.saveError(err)
				break
			}
			wSetBytes(v, b)
		case k == kSlice:
			off := d.readIndex()
			d.typeErr(&"string", v, off)
		case k == kString:
			if wTypeStr(v) == "json.Number" && !isValidNumber(clone(s)) {
				is := string(item)
				return &quotedErr{"json: invalid number literal, trying to unmarshal " + strconv.Quote(&is) + " into Number"}
			}
			wSetString(v, s)
		case k == kInterface && wFlags(v)&rtEmptyI != 0:
			x := d.literalValue(item)
			wSetAny(v, x)
		default:
			off := d.readIndex()
			d.typeErr(&"string", v, off)
		}

	default: // number
		if c != '-' && (c < '0' || c > '9') {
			if fromQuoted {
				ts := wTypeStr(v)
				return d.quotedError(item, &ts)
			}
			panic(phasePanicMsg)
		}
		s := string(item)
		size := wSize(v)
		desc := "number " + s
		switch {
		case k == kString && wTypeStr(v) == "json.Number":
			wSetString(v, s)
		case k == kInterface:
			if wFlags(v)&rtEmptyI == 0 {
				off := d.readIndex()
				d.typeErr(&"number", v, off)
				break
			}
			x := d.literalValue(item)
			wSetAny(v, x)
		case isInt(k):
			n, err := strconv.ParseInt(&s, 10, 64)
			if err != nil || intOverflows(n, size) {
				off := d.readIndex()
				d.typeErr(&desc, v, off)
				break
			}
			wSetInt(v, n)
		case isUint(k):
			n, err := strconv.ParseUint(&s, 10, 64)
			if err != nil || uintOverflows(n, size) {
				off := d.readIndex()
				d.typeErr(&desc, v, off)
				break
			}
			wSetUint(v, n)
		case k == kFloat32 || k == kFloat64:
			n, err := strconv.ParseFloat(&s, size*8) // a float32 out of range: ErrRange
			if err != nil {
				off := d.readIndex()
				d.typeErr(&desc, v, off)
				break
			}
			wSetFloat(v, n)
		case fromQuoted:
			ts := wTypeStr(v)
			return d.quotedError(item, &ts)
		default:
			off := d.readIndex()
			d.typeErr(&"number", v, off)
		}
	}
	return nil
}
