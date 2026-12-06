// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package fnv implements FNV-1 and FNV-1a, non-cryptographic hash functions
// created by Glenn Fowler, Landon Curt Noll, and Phong Vo.
// See
// https://en.wikipedia.org/wiki/Fowler-Noll-Vo_hash_function.
//
// All the hash.Hash implementations returned by this package also
// implement encoding.BinaryMarshaler and encoding.BinaryUnmarshaler to
// marshal and unmarshal the internal state of the hash.
//
// GBC standard library (M70): Go 1.26.2's source, lowered by go run
// ./stdlib/lower. hash.Hash's Write is io.Writer's, which takes a shared
// receiver in GBC, so Go's sum types are renamed state32 ... state128a
// and keep their methods, and the hashes New32 ... New128a return
// (digest.go) hold a state behind a mutex (as crypto/sha256) and lock
// it around each call.
package fnv

import (
	"errors"
	"gbc/stdlib/gosrc/internal/byteorder"
	"math/bits"
)

type (
	state32   uint32
	state32a  uint32
	state64   uint64
	state64a  uint64
	state128  [2]uint64
	state128a [2]uint64
)

const (
	offset32        = 2166136261
	offset64        = 14695981039346656037
	offset128Lower  = 0x62b821756295c58d
	offset128Higher = 0x6c62272e07bb0142
	prime32         = 16777619
	prime64         = 1099511628211
	prime128Lower   = 0x13b
	prime128Shift   = 24
)

func (s *state32) Reset()   { *s = offset32 }
func (s *state32a) Reset()  { *s = offset32 }
func (s *state64) Reset()   { *s = offset64 }
func (s *state64a) Reset()  { *s = offset64 }
func (s *state128) Reset()  { s[0] = offset128Higher; s[1] = offset128Lower }
func (s *state128a) Reset() { s[0] = offset128Higher; s[1] = offset128Lower }

func (s *state32) Sum32() uint32  { return uint32(*s) }
func (s *state32a) Sum32() uint32 { return uint32(*s) }
func (s *state64) Sum64() uint64  { return uint64(*s) }
func (s *state64a) Sum64() uint64 { return uint64(*s) }

func (s *state32) Write(data []byte) (int, error) {
	hash := *s
	for _, c := range data {
		hash *= prime32
		hash ^= state32(c)
	}
	*s = hash
	return len(data), nil
}

func (s *state32a) Write(data []byte) (int, error) {
	hash := *s
	for _, c := range data {
		hash ^= state32a(c)
		hash *= prime32
	}
	*s = hash
	return len(data), nil
}

func (s *state64) Write(data []byte) (int, error) {
	hash := *s
	for _, c := range data {
		hash *= prime64
		hash ^= state64(c)
	}
	*s = hash
	return len(data), nil
}

func (s *state64a) Write(data []byte) (int, error) {
	hash := *s
	for _, c := range data {
		hash ^= state64a(c)
		hash *= prime64
	}
	*s = hash
	return len(data), nil
}

func (s *state128) Write(data []byte) (int, error) {
	for _, c := range data {
		// Compute the multiplication
		s0, s1 := bits.Mul64(prime128Lower, s[1])
		s0 += s[1]<<prime128Shift + prime128Lower*s[0]
		// Update the values
		s[1] = s1
		s[0] = s0
		s[1] ^= uint64(c)
	}
	return len(data), nil
}

func (s *state128a) Write(data []byte) (int, error) {
	for _, c := range data {
		s[1] ^= uint64(c)
		// Compute the multiplication
		s0, s1 := bits.Mul64(prime128Lower, s[1])
		s0 += s[1]<<prime128Shift + prime128Lower*s[0]
		// Update the values
		s[1] = s1
		s[0] = s0
	}
	return len(data), nil
}

func (s *state32) Size() int   { return 4 }
func (s *state32a) Size() int  { return 4 }
func (s *state64) Size() int   { return 8 }
func (s *state64a) Size() int  { return 8 }
func (s *state128) Size() int  { return 16 }
func (s *state128a) Size() int { return 16 }

func (s *state32) BlockSize() int   { return 1 }
func (s *state32a) BlockSize() int  { return 1 }
func (s *state64) BlockSize() int   { return 1 }
func (s *state64a) BlockSize() int  { return 1 }
func (s *state128) BlockSize() int  { return 1 }
func (s *state128a) BlockSize() int { return 1 }

func (s *state32) Sum(in []byte) []byte {
	v := uint32(*s)
	return byteorder.BEAppendUint32(in, v)
}

func (s *state32a) Sum(in []byte) []byte {
	v := uint32(*s)
	return byteorder.BEAppendUint32(in, v)
}

func (s *state64) Sum(in []byte) []byte {
	v := uint64(*s)
	return byteorder.BEAppendUint64(in, v)
}

func (s *state64a) Sum(in []byte) []byte {
	v := uint64(*s)
	return byteorder.BEAppendUint64(in, v)
}

func (s *state128) Sum(in []byte) []byte {
	ret := byteorder.BEAppendUint64(in, s[0])
	return byteorder.BEAppendUint64(ret, s[1])
}

func (s *state128a) Sum(in []byte) []byte {
	ret := byteorder.BEAppendUint64(in, s[0])
	return byteorder.BEAppendUint64(ret, s[1])
}

const (
	magic32          = "fnv\x01"
	magic32a         = "fnv\x02"
	magic64          = "fnv\x03"
	magic64a         = "fnv\x04"
	magic128         = "fnv\x05"
	magic128a        = "fnv\x06"
	marshaledSize32  = len(magic32) + 4
	marshaledSize64  = len(magic64) + 8
	marshaledSize128 = len(magic128) + 8*2
)

func (s *state32) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic32...)
	b = byteorder.BEAppendUint32(b, uint32(*s))
	return b, nil
}

func (s *state32) MarshalBinary() ([]byte, error) {
	return s.AppendBinary(make([]byte, 0, marshaledSize32))
}

func (s *state32a) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic32a...)
	b = byteorder.BEAppendUint32(b, uint32(*s))
	return b, nil
}

func (s *state32a) MarshalBinary() ([]byte, error) {
	return s.AppendBinary(make([]byte, 0, marshaledSize32))
}

func (s *state64) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic64...)
	b = byteorder.BEAppendUint64(b, uint64(*s))
	return b, nil
}

func (s *state64) MarshalBinary() ([]byte, error) {
	return s.AppendBinary(make([]byte, 0, marshaledSize64))
}

func (s *state64a) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic64a...)
	b = byteorder.BEAppendUint64(b, uint64(*s))
	return b, nil
}

func (s *state64a) MarshalBinary() ([]byte, error) {
	return s.AppendBinary(make([]byte, 0, marshaledSize64))
}

func (s *state128) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic128...)
	b = byteorder.BEAppendUint64(b, s[0])
	b = byteorder.BEAppendUint64(b, s[1])
	return b, nil
}

func (s *state128) MarshalBinary() ([]byte, error) {
	return s.AppendBinary(make([]byte, 0, marshaledSize128))
}

func (s *state128a) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic128a...)
	b = byteorder.BEAppendUint64(b, s[0])
	b = byteorder.BEAppendUint64(b, s[1])
	return b, nil
}

func (s *state128a) MarshalBinary() ([]byte, error) {
	return s.AppendBinary(make([]byte, 0, marshaledSize128))
}

func (s *state32) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic32) || string(b[:len(magic32)]) != magic32 {
		return errors.New("hash/fnv: invalid hash state identifier")
	}
	if len(b) != marshaledSize32 {
		return errors.New("hash/fnv: invalid hash state size")
	}
	*s = state32(byteorder.BEUint32(b[4:]))
	return nil
}

func (s *state32a) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic32a) || string(b[:len(magic32a)]) != magic32a {
		return errors.New("hash/fnv: invalid hash state identifier")
	}
	if len(b) != marshaledSize32 {
		return errors.New("hash/fnv: invalid hash state size")
	}
	*s = state32a(byteorder.BEUint32(b[4:]))
	return nil
}

func (s *state64) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic64) || string(b[:len(magic64)]) != magic64 {
		return errors.New("hash/fnv: invalid hash state identifier")
	}
	if len(b) != marshaledSize64 {
		return errors.New("hash/fnv: invalid hash state size")
	}
	*s = state64(byteorder.BEUint64(b[4:]))
	return nil
}

func (s *state64a) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic64a) || string(b[:len(magic64a)]) != magic64a {
		return errors.New("hash/fnv: invalid hash state identifier")
	}
	if len(b) != marshaledSize64 {
		return errors.New("hash/fnv: invalid hash state size")
	}
	*s = state64a(byteorder.BEUint64(b[4:]))
	return nil
}

func (s *state128) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic128) || string(b[:len(magic128)]) != magic128 {
		return errors.New("hash/fnv: invalid hash state identifier")
	}
	if len(b) != marshaledSize128 {
		return errors.New("hash/fnv: invalid hash state size")
	}
	s[0] = byteorder.BEUint64(b[4:])
	s[1] = byteorder.BEUint64(b[12:])
	return nil
}

func (s *state128a) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic128a) || string(b[:len(magic128a)]) != magic128a {
		return errors.New("hash/fnv: invalid hash state identifier")
	}
	if len(b) != marshaledSize128 {
		return errors.New("hash/fnv: invalid hash state size")
	}
	s[0] = byteorder.BEUint64(b[4:])
	s[1] = byteorder.BEUint64(b[12:])
	return nil
}
