// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package crc64 implements the 64-bit cyclic redundancy check, or CRC-64,
// checksum. See https://en.wikipedia.org/wiki/Cyclic_redundancy_check for
// information.
//
// GBC standard library (M70): Go 1.26.2's source, lowered by go run
// ./stdlib/lower. Edits:
//   - GBC has no pointer identity and globals cannot be lent out as
//     owned pointers: MakeTable returns a new table for every
//     polynomial, update recognizes the ISO and ECMA tables by their
//     contents (tab[128] is the polynomial, then the whole table), and
//     the slicing-by-8 loop is a function taking the helper table,
//     which makeSlicingBy8Table allocates with new;
//   - hash.Hash's Write is io.Writer's, which takes a shared receiver
//     in GBC, so the digest keeps its CRC behind a mutex (as
//     crypto/sha256) and its own copy of the table;
//   - tableSum ranges over *t and builds its buffer with make.
package crc64

import (
	"errors"
	"gbc/stdlib/gosrc/internal/byteorder"
	"hash"
	"sync"
)

// The size of a CRC-64 checksum in bytes.
const Size = 8

// Predefined polynomials.
const (
	// The ISO polynomial, defined in ISO 3309 and used in HDLC.
	ISO = 0xD800000000000000

	// The ECMA polynomial, defined in ECMA 182.
	ECMA = 0xC96C5795D7870F42
)

// Table is a 256-word table representing the polynomial for efficient processing.
type Table [256]uint64

var (
	slicing8TableISO  *[8]Table
	slicing8TableECMA *[8]Table
)

var buildSlicing8TablesOnce = sync.OnceFunc(buildSlicing8Tables)

func buildSlicing8Tables() {
	slicing8TableISO = makeSlicingBy8Table(makeTable(ISO))
	slicing8TableECMA = makeSlicingBy8Table(makeTable(ECMA))
}

// MakeTable returns a [Table] constructed from the specified polynomial.
// The contents of this [Table] must not be modified.
func MakeTable(poly uint64) *Table {
	return makeTable(poly)
}

func makeTable(poly uint64) *Table {
	t := new(Table)
	for i := 0; i < 256; i++ {
		crc := uint64(i)
		for j := 0; j < 8; j++ {
			if crc&1 == 1 {
				crc = (crc >> 1) ^ poly
			} else {
				crc >>= 1
			}
		}
		t[i] = crc
	}
	return t
}

func makeSlicingBy8Table(t *Table) *[8]Table {
	helperTable := new([8]Table)
	helperTable[0] = *t
	for i := 0; i < 256; i++ {
		crc := t[i]
		for j := 1; j < 8; j++ {
			crc = t[crc&0xff] ^ (crc >> 8)
			helperTable[j][i] = crc
		}
	}
	return helperTable
}

// digest represents the partial evaluation of a checksum.
type digest struct {
	mu  sync.Mutex //gbc:guards crc
	crc uint64
	tab Table
}

// New creates a new hash.Hash64 computing the CRC-64 checksum using the
// polynomial represented by the [Table]. Its Sum method will lay the
// value out in big-endian byte order. The returned Hash64 also
// implements [encoding.BinaryMarshaler] and [encoding.BinaryUnmarshaler] to
// marshal and unmarshal the internal state of the hash.
//
//gbc:param tab=ref
func New(tab *Table) hash.Hash64 { return &digest{tab: *tab} }

func (d *digest) Size() int { return Size }

func (d *digest) BlockSize() int { return 1 }

func (d *digest) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.crc = 0
}

const (
	magic         = "crc\x02"
	marshaledSize = len(magic) + 8 + 8
)

func (d *digest) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic...)
	d.mu.Lock()
	defer d.mu.Unlock()
	b = byteorder.BEAppendUint64(b, tableSum(&d.tab))
	b = byteorder.BEAppendUint64(b, d.crc)
	return b, nil
}

func (d *digest) MarshalBinary() ([]byte, error) {
	return d.AppendBinary(make([]byte, 0, marshaledSize))
}

func (d *digest) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic) || string(b[:len(magic)]) != magic {
		return errors.New("hash/crc64: invalid hash state identifier")
	}
	if len(b) != marshaledSize {
		return errors.New("hash/crc64: invalid hash state size")
	}
	if tableSum(&d.tab) != byteorder.BEUint64(b[4:]) {
		return errors.New("hash/crc64: tables do not match")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.crc = byteorder.BEUint64(b[12:])
	return nil
}

func (d *digest) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	crc := d.crc
	return &digest{crc: crc, tab: d.tab}, nil
}

func update(crc uint64, tab *Table, p []byte) uint64 {
	buildSlicing8TablesOnce()
	crc = ^crc
	// Table comparison is somewhat expensive, so avoid it for small sizes
	for len(p) >= 64 {
		var n int
		if tab[128] == ECMA && sameTable(tab, slicing8TableECMA) {
			crc, n = slicingUpdate(crc, slicing8TableECMA, p)
		} else if tab[128] == ISO && sameTable(tab, slicing8TableISO) {
			crc, n = slicingUpdate(crc, slicing8TableISO, p)
			// For smaller sizes creating extended table takes too much time
		} else if len(p) >= 2048 {
			// According to the tests between various x86 and arm CPUs, 2k is a reasonable
			// threshold for now. This may change in the future.
			crc, n = slicingUpdate(crc, makeSlicingBy8Table(tab), p)
		} else {
			break
		}
		p = p[n:]
	}
	for _, v := range p {
		crc = tab[byte(crc)^v] ^ (crc >> 8)
	}
	return ^crc
}

// slicingUpdate updates crc (inverted) with p by slicing-by-8 while
// more than 8 bytes are left, and returns the number of bytes it used.
//
//gbc:param helperTable=ref p=view
func slicingUpdate(crc uint64, helperTable *[8]Table, p []byte) (uint64, int) {
	n := 0
	{
		// Update using slicing-by-8
		for len(p) > 8 {
			crc ^= byteorder.LEUint64(p)
			crc = helperTable[7][crc&0xff] ^
				helperTable[6][(crc>>8)&0xff] ^
				helperTable[5][(crc>>16)&0xff] ^
				helperTable[4][(crc>>24)&0xff] ^
				helperTable[3][(crc>>32)&0xff] ^
				helperTable[2][(crc>>40)&0xff] ^
				helperTable[1][(crc>>48)&0xff] ^
				helperTable[0][crc>>56]
			p = p[8:]
			n += 8
		}
	}
	return crc, n
}

// sameTable reports whether tab holds the entries of h[0] (GBC: arrays
// are not comparable with ==).
func sameTable(tab *Table, h *[8]Table) bool {
	for i := 0; i < len(tab); i++ {
		if tab[i] != h[0][i] {
			return false
		}
	}
	return true
}

// Update returns the result of adding the bytes in p to the crc.
func Update(crc uint64, tab *Table, p []byte) uint64 {
	return update(crc, tab, p)
}

func (d *digest) Write(p []byte) (n int, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.crc = update(d.crc, &d.tab, p)
	return len(p), nil
}

func (d *digest) Sum64() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.crc
}

func (d *digest) Sum(in []byte) []byte {
	s := d.Sum64()
	return append(in, byte(s>>56), byte(s>>48), byte(s>>40), byte(s>>32), byte(s>>24), byte(s>>16), byte(s>>8), byte(s))
}

// Checksum returns the CRC-64 checksum of data
// using the polynomial represented by the [Table].
func Checksum(data []byte, tab *Table) uint64 { return update(0, tab, data) }

// tableSum returns the ISO checksum of table t.
func tableSum(t *Table) uint64 {
	b := make([]byte, 0, 2048)
	if t != nil {
		for _, x := range *t {
			b = byteorder.BEAppendUint64(b, x)
		}
	}
	return Checksum(b, MakeTable(ISO))
}
