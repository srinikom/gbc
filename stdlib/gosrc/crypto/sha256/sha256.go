// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package sha256 implements the SHA224 and SHA256 hash algorithms as defined
// in FIPS 180-4.
//
// GBC (M72, docs/design/0062-crypto-primitives.md; M41 T5 before):
// Go's package over crypto/internal/fips140/sha256 (generic code, no
// assembly); the hash.Hash values keep the internal Digest behind a
// mutex (decision 2), and they register with crypto.RegisterHash at
// init (decision 6, T7).
package sha256

import (
	"gbc/stdlib/gosrc/crypto"
	"gbc/stdlib/gosrc/crypto/internal/fips140/sha256"
	"hash"
	"sync"
)

func init() {
	crypto.RegisterHash(crypto.SHA224, New224)
	crypto.RegisterHash(crypto.SHA256, New)
}

// The size of a SHA256 checksum in bytes.
const Size = 32

// The size of a SHA224 checksum in bytes.
const Size224 = 28

// The blocksize of SHA256 and SHA224 in bytes.
const BlockSize = 64

// digest is the hash.Hash of this package: the internal Digest, whose
// methods mutate it, behind a mutex (hash.Hash lends its receiver
// shared).
type digest struct {
	mu sync.Mutex //gbc:guards d
	d  sha256.Digest
}

func wrap(d sha256.Digest) *digest {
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

// Clone implements [hash.Cloner].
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

// New returns a new [hash.Hash] computing the SHA256 checksum. The Hash
// also implements [encoding.BinaryMarshaler], [encoding.BinaryAppender] and
// [encoding.BinaryUnmarshaler] to marshal and unmarshal the internal
// state of the hash.
func New() hash.Hash {
	return wrap(*sha256.New())
}

// New224 returns a new [hash.Hash] computing the SHA224 checksum. The Hash
// also implements [encoding.BinaryMarshaler], [encoding.BinaryAppender] and
// [encoding.BinaryUnmarshaler] to marshal and unmarshal the internal
// state of the hash.
func New224() hash.Hash {
	return wrap(*sha256.New224())
}

// Sum256 returns the SHA256 checksum of the data.
func Sum256(data []byte) [Size]byte {
	h := sha256.New()
	h.Write(data)
	var sum [Size]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

// Sum224 returns the SHA224 checksum of the data.
func Sum224(data []byte) [Size224]byte {
	h := sha256.New224()
	h.Write(data)
	var sum [Size224]byte
	copy(sum[:], h.Sum(nil))
	return sum
}
