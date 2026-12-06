// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package sha1

import (
	"hash"
	"sync"
)

// digest is the hash.Hash of this package (GBC, M72,
// docs/design/0062-crypto-primitives.md decision 2): Go's digest (here
// state), whose methods mutate it, behind a mutex, as hash.Hash lends
// its receiver shared.
type digest struct {
	mu sync.Mutex //gbc:guards s
	s  state
}

func (h *digest) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.Write(p)
}

func (h *digest) Sum(b []byte) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.Sum(b)
}

func (h *digest) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.s.Reset()
}

func (h *digest) Size() int { return Size }

func (h *digest) BlockSize() int { return BlockSize }

// Clone implements [hash.Cloner].
func (h *digest) Clone() (hash.Cloner, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.clone(), nil
}

func (h *digest) MarshalBinary() ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.MarshalBinary()
}

func (h *digest) AppendBinary(b []byte) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.AppendBinary(b)
}

func (h *digest) UnmarshalBinary(b []byte) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.UnmarshalBinary(b)
}

// ConstantTimeSum is Go's digest.ConstantTimeSum (crypto/tls's).
func (h *digest) ConstantTimeSum(in []byte) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.s.ConstantTimeSum(in)
}

// clone returns a new digest with a copy of d; the caller holds the lock.
func (d *state) clone() *digest {
	c := new(digest)
	c.mu.Lock()
	c.s = *d
	c.mu.Unlock()
	return c
}
