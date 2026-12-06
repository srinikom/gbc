// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package binary

// GBC (M70 T3): the reflection fallbacks of binary.go. Until T9 they
// report Go's "invalid type" / "not fixed-sized" errors for every value
// the fast paths do not take (structs, arrays, named types).

import (
	"errors"
	"io"
	"reflect"
)

//gbc:param data=mut
func readReflect(r io.Reader, order ByteOrder, data any) error {
	return errors.New("binary.Read: invalid type " + reflect.TypeOf(data).String())
}

//gbc:param data=mut
func decodeReflect(buf []byte, order ByteOrder, data any) (int, error) {
	return 0, errors.New("binary.Decode: invalid type " + reflect.TypeOf(data).String())
}

func writeReflect(w io.Writer, order ByteOrder, data any) error {
	return errors.New("binary.Write: some values are not fixed-sized in type " + reflect.TypeOf(data).String())
}

func encodeReflect(buf []byte, order ByteOrder, data any) (int, error) {
	return 0, errors.New("binary.Encode: some values are not fixed-sized in type " + reflect.TypeOf(data).String())
}

func appendReflect(buf []byte, order ByteOrder, data any) ([]byte, error) {
	return nil, errors.New("binary.Append: some values are not fixed-sized in type " + reflect.TypeOf(data).String())
}

func sizeReflect(v any) int { return -1 }
