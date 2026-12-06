// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// OFB (Output Feedback) Mode.

package cipher

import (
	"crypto/subtle"
	"gbc/stdlib/gosrc/crypto/internal/fips140/alias"
	"gbc/stdlib/gosrc/crypto/internal/fips140only"
	"sync"
)

// ofbState is the keystream state: out[outUsed:outLen] is unused
// keystream (GBC, M72: as ctrState); tmp receives each encryption of
// cipher, which Go encrypts in place.
type ofbState struct {
	cipher  []byte
	tmp     []byte
	out     []byte
	outLen  int
	outUsed int
}

type ofb struct {
	b  Block
	mu sync.Mutex //gbc:guards s
	s  ofbState
}

// NewOFB returns a [Stream] that encrypts or decrypts using the block cipher b
// in output feedback mode. The initialization vector iv's length must be equal
// to b's block size.
//
// Deprecated: OFB mode is not authenticated, which generally enables active
// attacks to manipulate and recover the plaintext. It is recommended that
// applications use [AEAD] modes instead. The standard library implementation of
// OFB is also unoptimized and not validated as part of the FIPS 140-3 module.
// If an unauthenticated [Stream] mode is required, use [NewCTR] instead.
func NewOFB(b Block, iv []byte) Stream {
	if fips140only.Enforced() {
		panic("crypto/cipher: use of OFB is not allowed in FIPS 140-only mode")
	}

	blockSize := b.BlockSize()
	if len(iv) != blockSize {
		panic("cipher.NewOFB: IV length must equal block size")
	}
	bufSize := streamBufferSize
	if bufSize < blockSize {
		bufSize = blockSize
	}
	x := &ofb{b: b}
	x.mu.Lock()
	x.s.cipher = make([]byte, blockSize)
	x.s.tmp = make([]byte, blockSize)
	x.s.out = make([]byte, bufSize)
	copy(x.s.cipher, iv)
	x.mu.Unlock()
	return x
}

func (s *ofbState) refill(b Block) {
	bs := b.BlockSize()
	remain := s.outLen - s.outUsed
	if remain > s.outUsed {
		return
	}
	for i := 0; i < remain; i++ {
		s.out[i] = s.out[s.outUsed+i]
	}
	for remain < len(s.out)-bs {
		b.Encrypt(s.tmp, s.cipher)
		copy(s.cipher, s.tmp)
		copy(s.out[remain:], s.cipher)
		remain += bs
	}
	s.outLen = remain
	s.outUsed = 0
}

func (x *ofb) XORKeyStream(dst, src []byte) {
	if len(dst) < len(src) {
		panic("crypto/cipher: output smaller than input")
	}
	if alias.InexactOverlap(dst[:len(src)], src) {
		panic("crypto/cipher: invalid buffer overlap")
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	bs := x.b.BlockSize()
	for i := 0; i < len(src); {
		if x.s.outUsed >= x.s.outLen-bs {
			x.s.refill(x.b)
		}
		n := subtle.XORBytes(dst[i:], src[i:], x.s.out[x.s.outUsed:x.s.outLen])
		i += n
		x.s.outUsed += n
	}
}
