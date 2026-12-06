// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Counter (CTR) mode.

// CTR converts a block cipher into a stream cipher by
// repeatedly encrypting an incrementing counter and
// xoring the resulting stream of data with the input.

// See NIST SP 800-38A, pp 13-15

package cipher

import (
	"crypto/subtle"
	"gbc/stdlib/gosrc/crypto/internal/fips140/aes"
	"gbc/stdlib/gosrc/crypto/internal/fips140/alias"
	"gbc/stdlib/gosrc/crypto/internal/fips140only"
	"sync"
)

// ctrState is the keystream state of a CTR stream: out[outUsed:outLen]
// is the unused keystream (GBC, M72: Go reslices out within its
// capacity; GBC keeps the length apart).
type ctrState struct {
	ctr     []byte
	out     []byte
	outLen  int
	outUsed int
}

type ctr struct {
	b  Block
	mu sync.Mutex //gbc:guards s
	s  ctrState
	// aes: the block is crypto/aes's, whose CTR panics with Go's
	// crypto/aes messages (GBC, M72: AES runs the generic code, with the
	// same output).
	aes bool
}

const streamBufferSize = 512

// NewCTR returns a [Stream] which encrypts/decrypts using the given [Block] in
// counter mode. The length of iv must be the same as the [Block]'s block size.
func NewCTR(block Block, iv []byte) Stream {
	if fips140only.Enforced() {
		panic("crypto/cipher: use of CTR with non-AES ciphers is not allowed in FIPS 140-only mode")
	}
	_, isAES := block.(*aes.Block)
	if isAES && len(iv) != aes.BlockSize {
		panic("bad IV length")
	}
	if len(iv) != block.BlockSize() {
		panic("cipher.NewCTR: IV length must equal block size")
	}
	bufSize := streamBufferSize
	if bufSize < block.BlockSize() {
		bufSize = block.BlockSize()
	}
	x := &ctr{b: block, aes: isAES}
	x.mu.Lock()
	x.s.ctr = append([]byte{}, iv...)
	x.s.out = make([]byte, bufSize)
	x.mu.Unlock()
	return x
}

func (s *ctrState) refill(b Block) {
	remain := s.outLen - s.outUsed
	for i := 0; i < remain; i++ {
		s.out[i] = s.out[s.outUsed+i]
	}
	bs := b.BlockSize()
	for remain <= len(s.out)-bs {
		b.Encrypt(s.out[remain:remain+bs], s.ctr)
		remain += bs

		// Increment counter
		for i := len(s.ctr) - 1; i >= 0; i-- {
			s.ctr[i]++
			if s.ctr[i] != 0 {
				break
			}
		}
	}
	s.outLen = remain
	s.outUsed = 0
}

func (x *ctr) XORKeyStream(dst, src []byte) {
	if x.aes && len(dst) < len(src) {
		panic("crypto/aes: len(dst) < len(src)")
	}
	if x.aes && alias.InexactOverlap(dst[:len(src)], src) {
		panic("crypto/aes: invalid buffer overlap")
	}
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
