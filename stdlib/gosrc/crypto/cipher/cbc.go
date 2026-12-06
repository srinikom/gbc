// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Cipher block chaining (CBC) mode.

// CBC provides confidentiality by xoring (chaining) each plaintext block
// with the previous ciphertext block before applying the block cipher.

// See NIST SP 800-38A, pp 10-11

// GBC (M72, docs/design/0062-crypto-primitives.md): Go's modes with the
// chaining value behind a mutex; dst and src never overlap (the borrow
// rules), so each block is encrypted from a scratch block and decryption
// runs forwards. AES uses the same generic code (Go's has an AES fast
// path with the same output).

package cipher

import (
	"crypto/subtle"
	"gbc/stdlib/gosrc/crypto/internal/fips140/alias"
	"gbc/stdlib/gosrc/crypto/internal/fips140only"
	"sync"
)

type cbcEncrypter struct {
	b         Block
	blockSize int
	mu        sync.Mutex //gbc:guards iv
	iv        []byte
}

// NewCBCEncrypter returns a BlockMode which encrypts in cipher block chaining
// mode, using the given Block. The length of iv must be the same as the
// Block's block size.
func NewCBCEncrypter(b Block, iv []byte) BlockMode {
	if len(iv) != b.BlockSize() {
		panic("cipher.NewCBCEncrypter: IV length must equal block size")
	}
	if fips140only.Enforced() {
		panic("crypto/cipher: use of CBC with non-AES ciphers is not allowed in FIPS 140-only mode")
	}
	x := &cbcEncrypter{b: b, blockSize: len(iv)}
	x.mu.Lock()
	x.iv = append([]byte{}, iv...)
	x.mu.Unlock()
	return x
}

func (x *cbcEncrypter) BlockSize() int { return x.blockSize }

func (x *cbcEncrypter) CryptBlocks(dst, src []byte) {
	if len(src)%x.blockSize != 0 {
		panic("crypto/cipher: input not full blocks")
	}
	if len(dst) < len(src) {
		panic("crypto/cipher: output smaller than input")
	}
	if alias.InexactOverlap(dst[:len(src)], src) {
		panic("crypto/cipher: invalid buffer overlap")
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	bs := x.blockSize
	in := make([]byte, bs)
	for i := 0; i < len(src); i += bs {
		// Xor the block with the previous ciphertext block, encrypt it,
		// and keep the result as the next iv.
		subtle.XORBytes(in, src[i:i+bs], x.iv)
		x.b.Encrypt(dst[i:i+bs], in)
		copy(x.iv, dst[i:i+bs])
	}
}

func (x *cbcEncrypter) SetIV(iv []byte) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(iv) != len(x.iv) {
		panic("cipher: incorrect length IV")
	}
	copy(x.iv, iv)
}

type cbcDecrypter struct {
	b         Block
	blockSize int
	mu        sync.Mutex //gbc:guards iv
	iv        []byte
}

// NewCBCDecrypter returns a BlockMode which decrypts in cipher block chaining
// mode, using the given Block. The length of iv must be the same as the
// Block's block size and must match the iv used to encrypt the data.
func NewCBCDecrypter(b Block, iv []byte) BlockMode {
	if len(iv) != b.BlockSize() {
		panic("cipher.NewCBCDecrypter: IV length must equal block size")
	}
	if fips140only.Enforced() {
		panic("crypto/cipher: use of CBC with non-AES ciphers is not allowed in FIPS 140-only mode")
	}
	x := &cbcDecrypter{b: b, blockSize: len(iv)}
	x.mu.Lock()
	x.iv = append([]byte{}, iv...)
	x.mu.Unlock()
	return x
}

func (x *cbcDecrypter) BlockSize() int { return x.blockSize }

func (x *cbcDecrypter) CryptBlocks(dst, src []byte) {
	if len(src)%x.blockSize != 0 {
		panic("crypto/cipher: input not full blocks")
	}
	if len(dst) < len(src) {
		panic("crypto/cipher: output smaller than input")
	}
	if alias.InexactOverlap(dst[:len(src)], src) {
		panic("crypto/cipher: invalid buffer overlap")
	}
	if len(src) == 0 {
		return
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	bs := x.blockSize
	for i := 0; i < len(src); i += bs {
		// Decrypt the block and xor it with the previous ciphertext block.
		x.b.Decrypt(dst[i:i+bs], src[i:i+bs])
		for j := 0; j < bs; j++ {
			dst[i+j] ^= x.iv[j]
		}
		copy(x.iv, src[i:i+bs])
	}
}

func (x *cbcDecrypter) SetIV(iv []byte) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if len(iv) != len(x.iv) {
		panic("cipher: incorrect length IV")
	}
	copy(x.iv, iv)
}
