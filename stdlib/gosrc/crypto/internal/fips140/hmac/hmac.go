// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package hmac implements HMACs according to FIPS 198-1.
//
// GBC (M72, docs/design/0062-crypto-primitives.md): Go's API over a
// simpler body. Go's HMAC precomputes the padded states through the
// hashes' binary marshaling (a type assertion to an unexported
// interface) and checks that the constructor returns distinct values by
// comparing them; GBC's resets and rewrites the pads (the same output),
// and two owned results of a constructor are always distinct. Sum hashes
// the inner digest into a fresh slice before appending to in. The
// HMAC's state lives in its two hashes, whose methods lend them shared,
// so it needs no lock of its own.
package hmac

import (
	"errors"
	"hash"
)

// HMAC is an HMAC. Use New to make one.
type HMAC struct {
	opad, ipad   []byte
	outer, inner hash.Hash

	keyLen int
}

// Sum appends the HMAC of the data written so far to in.
//
//gbc:param in=own
func (h *HMAC) Sum(in []byte) []byte {
	sum := h.inner.Sum(nil)
	h.outer.Reset()
	h.outer.Write(h.opad)
	h.outer.Write(sum)
	return h.outer.Sum(in)
}

// Write adds data to the running MAC.
func (h *HMAC) Write(p []byte) (n int, err error) {
	return h.inner.Write(p)
}

// Size returns the size of the MAC.
func (h *HMAC) Size() int { return h.outer.Size() }

// BlockSize returns the block size of the underlying hash.
func (h *HMAC) BlockSize() int { return h.inner.BlockSize() }

// Reset resets the MAC to its state just after New.
func (h *HMAC) Reset() {
	h.inner.Reset()
	h.inner.Write(h.ipad)
}

// cloneUnsupported is the error of Clone when a hash is not a
// hash.Cloner, with Go's message (GBC, M72: GBC's errors package has no
// ErrUnsupported for it to wrap).
func cloneUnsupported() error {
	return errors.New("crypto/hmac: hash does not support hash.Cloner")
}

// Clone implements [hash.Cloner] if the underlying hash does.
// Otherwise, it returns an error wrapping [errors.ErrUnsupported].
func (h *HMAC) Clone() (hash.Cloner, error) {
	ic, ok := h.inner.(hash.Cloner)
	if !ok {
		return nil, cloneUnsupported()
	}
	oc, ok := h.outer.(hash.Cloner)
	if !ok {
		return nil, cloneUnsupported()
	}
	inner, err := ic.Clone()
	if err != nil {
		return nil, cloneUnsupported()
	}
	outer, err := oc.Clone()
	if err != nil {
		return nil, cloneUnsupported()
	}
	r := &HMAC{keyLen: h.keyLen, inner: inner, outer: outer}
	r.opad = append([]byte{}, h.opad...)
	r.ipad = append([]byte{}, h.ipad...)
	return r, nil
}

// New returns a new HMAC hash using the given hash.Hash type and key.
//
// GBC (M72): h returns a hash.Hash (Go: any type H implementing it). An
// interface value owns a heap value, which a type parameter's value is
// not, so the function is not generic.
func New(h func() hash.Hash, key []byte) *HMAC {
	hm := &HMAC{keyLen: len(key)}
	hm.outer = h()
	hm.inner = h()
	blocksize := hm.inner.BlockSize()
	hm.ipad = make([]byte, blocksize)
	hm.opad = make([]byte, blocksize)
	if len(key) > blocksize {
		// If key is too big, hash it.
		hm.outer.Write(key)
		k := hm.outer.Sum(nil)
		copy(hm.ipad, k)
		copy(hm.opad, k)
	} else {
		copy(hm.ipad, key)
		copy(hm.opad, key)
	}
	for i := range hm.ipad {
		hm.ipad[i] ^= 0x36
	}
	for i := range hm.opad {
		hm.opad[i] ^= 0x5c
	}
	hm.inner.Write(hm.ipad)

	return hm
}

// MarkAsUsedInKDF records that this HMAC instance is used as part of a KDF:
// a no-op in GBC, whose service indicator never reports approval.
func MarkAsUsedInKDF(h *HMAC) {}
