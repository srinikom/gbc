// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package crc32 implements the 32-bit cyclic redundancy check, or CRC-32,
// checksum. See https://en.wikipedia.org/wiki/Cyclic_redundancy_check for
// information.
//
// Polynomials are represented in LSB-first form also known as reversed representation.
//
// See https://en.wikipedia.org/wiki/Mathematics_of_cyclic_redundancy_checks#Reversed_representations_and_reciprocal_polynomials
// for information.
//
// GBC standard library (M70): Go 1.26.2's source, lowered by go run
// ./stdlib/lower. Edits:
//   - no architecture-specific code (crc32_arch.go's stand-ins and the
//     update function variables are gone): the slicing-by-8 tables are
//     always used for inputs of 16 bytes or more;
//   - GBC has no pointer identity: MakeTable returns a new table for
//     every polynomial, and update recognizes the IEEE and Castagnoli
//     tables by their contents (tab[128] is the polynomial, then the
//     whole table); New and Checksum borrow the table, and a digest
//     keeps its own copy;
//   - the once functions run before the tables are read (0055 makes
//     them initializers), in place of Go's haveCastagnoli flag;
//   - hash.Hash's Write is io.Writer's, which takes a shared receiver
//     in GBC, so the digest keeps its CRC behind a mutex (as
//     crypto/sha256);
//   - tableSum ranges over *t and builds its buffer with make.
package crc32

import (
	"errors"
	"gbc/stdlib/gosrc/internal/byteorder"
	"hash"
	"sync"
)

// The size of a CRC-32 checksum in bytes.
const Size = 4

// Predefined polynomials.
const (
	// IEEE is by far and away the most common CRC-32 polynomial.
	// Used by ethernet (IEEE 802.3), v.42, fddi, gzip, zip, png, ...
	IEEE = 0xedb88320

	// Castagnoli's polynomial, used in iSCSI.
	// Has better error detection characteristics than IEEE.
	// https://dx.doi.org/10.1109/26.231911
	Castagnoli = 0x82f63b78

	// Koopman's polynomial.
	// Also has better error detection characteristics than IEEE.
	// https://dx.doi.org/10.1109/DSN.2002.1028931
	Koopman = 0xeb31d82e
)

// Table is a 256-word table representing the polynomial for efficient processing.
type Table [256]uint32

// This file makes use of functions implemented in architecture-specific files.
// The interface that they implement is as follows:
//
//    // archAvailableIEEE reports whether an architecture-specific CRC32-IEEE
//    // algorithm is available.
//    archAvailableIEEE() bool
//
//    // archInitIEEE initializes the architecture-specific CRC3-IEEE algorithm.
//    // It can only be called if archAvailableIEEE() returns true.
//    archInitIEEE()
//
//    // archUpdateIEEE updates the given CRC32-IEEE. It can only be called if
//    // archInitIEEE() was previously called.
//    archUpdateIEEE(crc uint32, p []byte) uint32
//
//    // archAvailableCastagnoli reports whether an architecture-specific
//    // CRC32-C algorithm is available.
//    archAvailableCastagnoli() bool
//
//    // archInitCastagnoli initializes the architecture-specific CRC32-C
//    // algorithm. It can only be called if archAvailableCastagnoli() returns
//    // true.
//    archInitCastagnoli()
//
//    // archUpdateCastagnoli updates the given CRC32-C. It can only be called
//    // if archInitCastagnoli() was previously called.
//    archUpdateCastagnoli(crc uint32, p []byte) uint32

// castagnoliTable points to a lazily initialized Table for the Castagnoli
// polynomial. MakeTable will always return this value when asked to make a
// Castagnoli table so we can compare against it to find when the caller is
// using this polynomial.
var castagnoliTable *Table
var castagnoliTable8 *slicing8Table

var castagnoliInitOnce = sync.OnceFunc(func() {
	castagnoliTable = simpleMakeTable(Castagnoli)
	// Initialize the slicing-by-8 table.
	castagnoliTable8 = slicingMakeTable(Castagnoli)
})

// IEEETable is the table for the [IEEE] polynomial.
var IEEETable = simpleMakeTable(IEEE)

// ieeeTable8 is the slicing8Table for IEEE
var ieeeTable8 *slicing8Table

var ieeeInitOnce = sync.OnceFunc(func() {
	// Initialize the slicing-by-8 table.
	ieeeTable8 = slicingMakeTable(IEEE)
})

// MakeTable returns a [Table] constructed from the specified polynomial.
// The contents of this [Table] must not be modified.
func MakeTable(poly uint32) *Table {
	return simpleMakeTable(poly)
}

// digest represents the partial evaluation of a checksum: its CRC
// behind a mutex, and a copy of its table.
type digest struct {
	mu  sync.Mutex //gbc:guards crc
	crc uint32
	tab Table
}

// New creates a new [hash.Hash32] computing the CRC-32 checksum using the
// polynomial represented by the [Table]. Its Sum method will lay the
// value out in big-endian byte order. The returned Hash32 also
// implements [encoding.BinaryMarshaler] and [encoding.BinaryUnmarshaler] to
// marshal and unmarshal the internal state of the hash.
//
//gbc:param tab=ref
func New(tab *Table) hash.Hash32 {
	return &digest{tab: *tab}
}

// NewIEEE creates a new [hash.Hash32] computing the CRC-32 checksum using
// the [IEEE] polynomial. Its Sum method will lay the value out in
// big-endian byte order. The returned Hash32 also implements
// [encoding.BinaryMarshaler] and [encoding.BinaryUnmarshaler] to marshal
// and unmarshal the internal state of the hash.
func NewIEEE() hash.Hash32 { return New(IEEETable) }

func (d *digest) Size() int { return Size }

func (d *digest) BlockSize() int { return 1 }

func (d *digest) Reset() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.crc = 0
}

const (
	magic         = "crc\x01"
	marshaledSize = len(magic) + 4 + 4
)

func (d *digest) AppendBinary(b []byte) ([]byte, error) {
	b = append(b, magic...)
	d.mu.Lock()
	defer d.mu.Unlock()
	b = byteorder.BEAppendUint32(b, tableSum(&d.tab))
	b = byteorder.BEAppendUint32(b, d.crc)
	return b, nil
}

func (d *digest) MarshalBinary() ([]byte, error) {
	return d.AppendBinary(make([]byte, 0, marshaledSize))

}

func (d *digest) UnmarshalBinary(b []byte) error {
	if len(b) < len(magic) || string(b[:len(magic)]) != magic {
		return errors.New("hash/crc32: invalid hash state identifier")
	}
	if len(b) != marshaledSize {
		return errors.New("hash/crc32: invalid hash state size")
	}
	if tableSum(&d.tab) != byteorder.BEUint32(b[4:]) {
		return errors.New("hash/crc32: tables do not match")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.crc = byteorder.BEUint32(b[8:])
	return nil
}

func (d *digest) Clone() (hash.Cloner, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	crc := d.crc
	return &digest{crc: crc, tab: d.tab}, nil
}

//gbc:param tab=ref p=view
func update(crc uint32, tab *Table, p []byte, checkInitIEEE bool) uint32 {
	// GBC: the once functions run before the tables are read (0055
	// turns them into initializers), in place of Go's haveCastagnoli
	// flag and checkInitIEEE; the tables are recognized by their
	// contents (GBC has no pointer identity).
	castagnoliInitOnce()
	ieeeInitOnce()
	if len(p) >= slicing8Cutoff {
		switch {
		case tab[128] == Castagnoli && sameTable(tab, castagnoliTable):
			return slicingUpdate(crc, castagnoliTable8, p)
		case tab[128] == IEEE && sameTable(tab, IEEETable):
			return slicingUpdate(crc, ieeeTable8, p)
		}
	}
	return simpleUpdate(crc, tab, p)
}

// Update returns the result of adding the bytes in p to the crc.
func Update(crc uint32, tab *Table, p []byte) uint32 {
	// Unfortunately, because IEEETable is exported, IEEE may be used without a
	// call to MakeTable. We have to make sure it gets initialized in that case.
	return update(crc, tab, p, true)
}

func (d *digest) Write(p []byte) (n int, err error) {
	// We only create digest objects through New() which takes care of
	// initialization in this case.
	d.mu.Lock()
	defer d.mu.Unlock()
	d.crc = update(d.crc, &d.tab, p, false)
	return len(p), nil
}

func (d *digest) Sum32() uint32 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.crc
}

func (d *digest) Sum(in []byte) []byte {
	s := d.Sum32()
	return append(in, byte(s>>24), byte(s>>16), byte(s>>8), byte(s))
}

// Checksum returns the CRC-32 checksum of data
// using the polynomial represented by the [Table].
func Checksum(data []byte, tab *Table) uint32 { return Update(0, tab, data) }

// ChecksumIEEE returns the CRC-32 checksum of data
// using the [IEEE] polynomial.
func ChecksumIEEE(data []byte) uint32 {
	return update(0, IEEETable, data, true)
}

// tableSum returns the IEEE checksum of table t.
func tableSum(t *Table) uint32 {
	b := make([]byte, 0, 1024)
	if t != nil {
		for _, x := range *t {
			b = byteorder.BEAppendUint32(b, x)
		}
	}
	return ChecksumIEEE(b)
}

// sameTable reports whether a and b hold the same entries (GBC: arrays
// are not comparable with ==).
func sameTable(a, b *Table) bool {
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
