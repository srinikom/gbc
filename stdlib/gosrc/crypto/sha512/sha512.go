// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sha512 implements the SHA-384, SHA-512, SHA-512/224, and SHA-512/256
// hash algorithms as defined in FIPS 180-4.
//
// All the hash.Hash implementations returned by this package also
// implement encoding.BinaryMarshaler and encoding.BinaryUnmarshaler to
// marshal and unmarshal the internal state of the hash.
//
// GBC (M72, docs/design/0062-crypto-primitives.md): Go's package over
// crypto/internal/fips140/sha512 (generic code, no assembly); the
// hash.Hash values keep the internal Digest behind a mutex (decision 2),
// and the hashes register with crypto.RegisterHash at init (decision 6, T7).
package sha512

import (
	"gbc/stdlib/gosrc/crypto"
	"gbc/stdlib/gosrc/crypto/internal/fips140/sha512"
	"hash"
	"sync"
)

const (
	// Size is the size, in bytes, of a SHA-512 checksum.
	Size = 64

	// Size224 is the size, in bytes, of a SHA-512/224 checksum.
	Size224 = 28

	// Size256 is the size, in bytes, of a SHA-512/256 checksum.
	Size256 = 32

	// Size384 is the size, in bytes, of a SHA-384 checksum.
	Size384 = 48

	// BlockSize is the block size, in bytes, of the SHA-512/224,
	// SHA-512/256, SHA-384 and SHA-512 hash functions.
	BlockSize = 128
)

func init() {
	crypto.RegisterHash(crypto.SHA384, New384)
	crypto.RegisterHash(crypto.SHA512, New)
	crypto.RegisterHash(crypto.SHA512_224, New512_224)
	crypto.RegisterHash(crypto.SHA512_256, New512_256)
}

// digest is the hash.Hash of this package: the internal Digest, whose
// methods mutate it, behind a mutex (hash.Hash lends its receiver
// shared).
type digest struct {
	mu sync.Mutex //gbc:guards d
	d  sha512.Digest
}

func wrap(d sha512.Digest) *digest {
	h := new(digest)
	h.mu.Lock()
	h.d = d
	h.mu.Unlock()
	return h
}

func (h *digest) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.d.Write(p)
}

func (h *digest) Sum(b []byte) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.d.Sum(b)
}

func (h *digest) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.d.Reset()
}

func (h *digest) Size() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.d.Size()
}

func (h *digest) BlockSize() int { return BlockSize }

func (h *digest) Clone() (hash.Cloner, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return wrap(h.d), nil
}

func (h *digest) MarshalBinary() ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.d.MarshalBinary()
}

func (h *digest) AppendBinary(b []byte) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.d.AppendBinary(b)
}

func (h *digest) UnmarshalBinary(b []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.d.UnmarshalBinary(b)
}

// New returns a new [hash.Hash] computing the SHA-512 checksum. The Hash
// also implements [encoding.BinaryMarshaler], [encoding.BinaryAppender] and
// [encoding.BinaryUnmarshaler] to marshal and unmarshal the internal
// state of the hash.
func New() hash.Hash {
	return wrap(*sha512.New())
}

// New512_224 returns a new [hash.Hash] computing the SHA-512/224 checksum.
func New512_224() hash.Hash {
	return wrap(*sha512.New512_224())
}

// New512_256 returns a new [hash.Hash] computing the SHA-512/256 checksum.
func New512_256() hash.Hash {
	return wrap(*sha512.New512_256())
}

// New384 returns a new [hash.Hash] computing the SHA-384 checksum.
func New384() hash.Hash {
	return wrap(*sha512.New384())
}

// Sum512 returns the SHA512 checksum of the data.
func Sum512(data []byte) [Size]byte {
	h := sha512.New()
	h.Write(data)
	var sum [Size]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

// Sum384 returns the SHA384 checksum of the data.
func Sum384(data []byte) [Size384]byte {
	h := sha512.New384()
	h.Write(data)
	var sum [Size384]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

// Sum512_224 returns the Sum512/224 checksum of the data.
func Sum512_224(data []byte) [Size224]byte {
	h := sha512.New512_224()
	h.Write(data)
	var sum [Size224]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

// Sum512_256 returns the Sum512/256 checksum of the data.
func Sum512_256(data []byte) [Size256]byte {
	h := sha512.New512_256()
	h.Write(data)
	var sum [Size256]byte
	copy(sum[:], h.Sum(nil))
	return sum
}
