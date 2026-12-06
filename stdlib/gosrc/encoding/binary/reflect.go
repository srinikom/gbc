// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package binary

// GBC (M70 T9): the reflection fallbacks of Go's binary.go (structs,
// arrays and slices of them), moved here. Edits: decoding sets fields
// through reflect's MutValue (data is borrowed mutably, so the decoded
// value is data's own: Go's pointer or slice argument); no sync.Map
// cache of struct sizes (the size is recomputed); sizes on the decode
// side come from the type (dataSize takes a read-only Value); Append
// encodes into the bytes ensure added; the byte order is passed to the
// coder methods instead of kept in coder (so it stays borrowed);
// blank fields are recognized by name alone; the decoding errors name
// the pointer type (Go's &x) or, for a slice, the slice type, since
// GBC's data lends the value itself; complex values go through
// Interface (GBC's reflect has no Complex/SetComplex), so a named
// complex type is not fixed-sized here.

import (
	"errors"
	"io"
	"math"
	"reflect"
)

//gbc:param data=mut
func readReflect(r io.Reader, order ByteOrder, data any) error {
	// Fallback to reflect-based decoding.
	v := reflect.ValueOf(data)
	size := -1
	name := v.Type().String() // GBC: Go names reflect.TypeOf(data)
	switch v.Kind() {
	case reflect.Pointer:
		v = v.Elem()
		n := 0
		if v.Kind() == reflect.Slice {
			n = v.Len()
			name = v.Type().String() // GBC: data lends the slice itself
		}
		size = typeDataSize(v.Kind(), v.Type(), n)
	case reflect.Slice:
		size = typeDataSize(v.Kind(), v.Type(), v.Len())
	}
	if size < 0 {
		return errors.New("binary.Read: invalid type " + name)
	}

	bs := make([]byte, size) // GBC: read before the decoder borrows it
	if _, err := io.ReadFull(r, bs); err != nil {
		return err
	}
	d := &decoder{buf: bs}
	d.value(order, v)
	return nil
}

//gbc:param data=mut
func decodeReflect(buf []byte, order ByteOrder, data any) (int, error) {
	// Fallback to reflect-based decoding.
	v := reflect.ValueOf(data)
	size := -1
	name := v.Type().String() // GBC: Go names reflect.TypeOf(data)
	switch v.Kind() {
	case reflect.Pointer:
		v = v.Elem()
		n := 0
		if v.Kind() == reflect.Slice {
			n = v.Len()
			name = v.Type().String() // GBC: data lends the slice itself
		}
		size = typeDataSize(v.Kind(), v.Type(), n)
	case reflect.Slice:
		size = typeDataSize(v.Kind(), v.Type(), v.Len())
	}
	if size < 0 {
		return 0, errors.New("binary.Decode: invalid type " + name)
	}

	if len(buf) < size {
		return 0, errBufferTooSmall
	}
	d := &decoder{buf: buf[:size]}
	d.value(order, v)
	return size, nil
}

func writeReflect(w io.Writer, order ByteOrder, data any) error {
	// Fallback to reflect-based encoding.
	v := reflect.Indirect(reflect.ValueOf(data))
	size := dataSize(v)
	if size < 0 {
		return errors.New("binary.Write: some values are not fixed-sized in type " + reflect.TypeOf(data).String())
	}

	buf := make([]byte, size)
	e := &encoder{buf: buf}
	e.value(order, v)
	_, err := w.Write(e.buf)
	return err
}

func encodeReflect(buf []byte, order ByteOrder, data any) (int, error) {
	// Fallback to reflect-based encoding.
	v := reflect.Indirect(reflect.ValueOf(data))
	size := dataSize(v)
	if size < 0 {
		return 0, errors.New("binary.Encode: some values are not fixed-sized in type " + reflect.TypeOf(data).String())
	}

	if len(buf) < size {
		return 0, errBufferTooSmall
	}
	e := &encoder{buf: buf}
	e.value(order, v)
	return size, nil
}

func appendReflect(buf []byte, order ByteOrder, data any) ([]byte, error) {
	// Fallback to reflect-based encoding.
	v := reflect.Indirect(reflect.ValueOf(data))
	size := dataSize(v)
	if size < 0 {
		return nil, errors.New("binary.Append: some values are not fixed-sized in type " + reflect.TypeOf(data).String())
	}

	start := len(buf)
	buf = ensure(buf, size)
	e := &encoder{buf: buf[start:]}
	e.value(order, v)
	return buf, nil
}

func sizeReflect(v any) int {
	return dataSize(reflect.Indirect(reflect.ValueOf(v)))
}

// dataSize returns the number of bytes the actual data represented by v occupies in memory.
// For compound structures, it sums the sizes of the elements. Thus, for instance, for a slice
// it returns the length of the slice times the element size and does not count the memory
// occupied by the header. If the type of v is not acceptable, dataSize returns -1.
func dataSize(v reflect.Value) int {
	switch v.Kind() {
	case reflect.Slice, reflect.Array:
		t := v.Type().Elem()
		size := sizeof(t)
		if size >= 0 {
			return size * v.Len()
		}

	case reflect.Struct:
		return sizeof(v.Type())

	default:
		if v.IsValid() {
			return sizeof(v.Type())
		}
	}

	return -1
}

// typeDataSize is dataSize for the value being decoded, of kind k,
// type t and (a slice) length n (GBC: dataSize takes a read-only Value).
func typeDataSize(k reflect.Kind, t reflect.Type, n int) int {
	switch k {
	case reflect.Slice:
		if s := sizeof(t.Elem()); s >= 0 {
			return s * n
		}
		return -1
	case reflect.Invalid:
		return -1
	}
	return sizeof(t)
}

// sizeof returns the size >= 0 of variables for the given type or -1 if the type is not acceptable.
func sizeof(t reflect.Type) int {
	switch t.Kind() {
	case reflect.Array:
		if s := sizeof(t.Elem()); s >= 0 {
			return s * t.Len()
		}

	case reflect.Struct:
		sum := 0
		for i, n := 0, t.NumField(); i < n; i++ {
			s := fieldSize(t, i)
			if s < 0 {
				return -1
			}
			sum += s
		}
		return sum

	case reflect.Complex64, reflect.Complex128:
		// GBC: read and set through Interface, so only the unnamed types
		if t.Name() != "complex64" && t.Name() != "complex128" {
			return -1
		}
		return int(t.Size())

	case reflect.Bool,
		reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Float32, reflect.Float64:
		return int(t.Size())
	}

	return -1
}

// GBC: the coders hold the buffer; the byte order is passed to the
// methods that use it (Go keeps it in coder.order), so Read, Write and
// the others keep borrowing order as their fast paths do.
type coder struct {
	buf    []byte
	offset int
}

type decoder coder
type encoder coder

func (d *decoder) bool() bool {
	x := d.buf[d.offset]
	d.offset++
	return x != 0
}

func (e *encoder) bool(x bool) {
	if x {
		e.buf[e.offset] = 1
	} else {
		e.buf[e.offset] = 0
	}
	e.offset++
}

func (d *decoder) uint8() uint8 {
	x := d.buf[d.offset]
	d.offset++
	return x
}

func (e *encoder) uint8(x uint8) {
	e.buf[e.offset] = x
	e.offset++
}

func (d *decoder) uint16(order ByteOrder) uint16 {
	x := order.Uint16(d.buf[d.offset : d.offset+2])
	d.offset += 2
	return x
}

func (e *encoder) uint16(order ByteOrder, x uint16) {
	order.PutUint16(e.buf[e.offset:e.offset+2], x)
	e.offset += 2
}

func (d *decoder) uint32(order ByteOrder) uint32 {
	x := order.Uint32(d.buf[d.offset : d.offset+4])
	d.offset += 4
	return x
}

func (e *encoder) uint32(order ByteOrder, x uint32) {
	order.PutUint32(e.buf[e.offset:e.offset+4], x)
	e.offset += 4
}

func (d *decoder) uint64(order ByteOrder) uint64 {
	x := order.Uint64(d.buf[d.offset : d.offset+8])
	d.offset += 8
	return x
}

func (e *encoder) uint64(order ByteOrder, x uint64) {
	order.PutUint64(e.buf[e.offset:e.offset+8], x)
	e.offset += 8
}

func (d *decoder) int8() int8 { return int8(d.uint8()) }

func (e *encoder) int8(x int8) { e.uint8(uint8(x)) }

func (d *decoder) int16(order ByteOrder) int16 { return int16(d.uint16(order)) }

func (e *encoder) int16(order ByteOrder, x int16) { e.uint16(order, uint16(x)) }

func (d *decoder) int32(order ByteOrder) int32 { return int32(d.uint32(order)) }

func (e *encoder) int32(order ByteOrder, x int32) { e.uint32(order, uint32(x)) }

func (d *decoder) int64(order ByteOrder) int64 { return int64(d.uint64(order)) }

func (e *encoder) int64(order ByteOrder, x int64) { e.uint64(order, uint64(x)) }

func (d *decoder) value(order ByteOrder, v reflect.Value) {
	switch v.Kind() {
	case reflect.Array:
		l := v.Len()
		for i := 0; i < l; i++ {
			d.value(order, v.Index(i))
		}

	case reflect.Struct:
		t := v.Type()
		l := v.NumField()
		for i := 0; i < l; i++ {
			// GBC: the field's name decides (Go calls v.CanSet() first
			// as an optimization)
			if t.Field(i).Name != "_" {
				d.value(order, v.Field(i))
			} else {
				d.offset += fieldSize(t, i) // d.skip
			}
		}

	case reflect.Slice:
		l := v.Len()
		for i := 0; i < l; i++ {
			d.value(order, v.Index(i))
		}

	case reflect.Bool:
		v.SetBool(d.bool())

	case reflect.Int8:
		v.SetInt(int64(d.int8()))
	case reflect.Int16:
		v.SetInt(int64(d.int16(order)))
	case reflect.Int32:
		v.SetInt(int64(d.int32(order)))
	case reflect.Int64:
		v.SetInt(d.int64(order))

	case reflect.Uint8:
		v.SetUint(uint64(d.uint8()))
	case reflect.Uint16:
		v.SetUint(uint64(d.uint16(order)))
	case reflect.Uint32:
		v.SetUint(uint64(d.uint32(order)))
	case reflect.Uint64:
		v.SetUint(d.uint64(order))

	case reflect.Float32:
		v.SetFloat(float64(math.Float32frombits(d.uint32(order))))
	case reflect.Float64:
		v.SetFloat(math.Float64frombits(d.uint64(order)))

	case reflect.Complex64:
		re := math.Float32frombits(d.uint32(order))
		im := math.Float32frombits(d.uint32(order))
		v.Set(reflect.ValueOf(complex(re, im))) // GBC: no SetComplex
	case reflect.Complex128:
		re := math.Float64frombits(d.uint64(order))
		im := math.Float64frombits(d.uint64(order))
		v.Set(reflect.ValueOf(complex(re, im))) // GBC: no SetComplex
	}
}

func (e *encoder) value(order ByteOrder, v reflect.Value) {
	switch v.Kind() {
	case reflect.Array:
		l := v.Len()
		for i := 0; i < l; i++ {
			e.value(order, v.Index(i))
		}

	case reflect.Struct:
		t := v.Type()
		l := v.NumField()
		for i := 0; i < l; i++ {
			// see comment for corresponding code in decoder.value()
			if t.Field(i).Name != "_" {
				e.value(order, v.Field(i))
			} else {
				e.skip(fieldSize(t, i))
			}
		}

	case reflect.Slice:
		l := v.Len()
		for i := 0; i < l; i++ {
			e.value(order, v.Index(i))
		}

	case reflect.Bool:
		e.bool(v.Bool())

	case reflect.Int8:
		e.int8(int8(v.Int()))
	case reflect.Int16:
		e.int16(order, int16(v.Int()))
	case reflect.Int32:
		e.int32(order, int32(v.Int()))
	case reflect.Int64:
		e.int64(order, v.Int())

	case reflect.Uint8:
		e.uint8(uint8(v.Uint()))
	case reflect.Uint16:
		e.uint16(order, uint16(v.Uint()))
	case reflect.Uint32:
		e.uint32(order, uint32(v.Uint()))
	case reflect.Uint64:
		e.uint64(order, v.Uint())

	case reflect.Float32:
		e.uint32(order, math.Float32bits(float32(v.Float())))
	case reflect.Float64:
		e.uint64(order, math.Float64bits(v.Float()))

	case reflect.Complex64:
		x := v.Interface().(complex64) // GBC: no Value.Complex
		e.uint32(order, math.Float32bits(real(x)))
		e.uint32(order, math.Float32bits(imag(x)))
	case reflect.Complex128:
		x := v.Interface().(complex128) // GBC: no Value.Complex
		e.uint64(order, math.Float64bits(real(x)))
		e.uint64(order, math.Float64bits(imag(x)))
	}
}

// skip zeroes n bytes (Go's encoder.skip of a blank field's value).
func (e *encoder) skip(n int) {
	clear(e.buf[e.offset : e.offset+n])
	e.offset += n
}

// fieldSize is sizeof of field i of the struct type t.
func fieldSize(t reflect.Type, i int) int {
	f := t.Field(i)
	return sizeof(f.Type)
}
