// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package chacha20poly1305

import (
	"encoding/binary"

	"gbc/stdlib/gosrc/govendor/golang.org/x/crypto/chacha20"
	"gbc/stdlib/gosrc/govendor/golang.org/x/crypto/internal/alias"
	"gbc/stdlib/gosrc/govendor/golang.org/x/crypto/internal/poly1305"
)

func writeWithPadding(p *poly1305.MAC, b []byte) {
	p.Write(b)
	if rem := len(b) % 16; rem != 0 {
		var buf [16]byte
		padLen := 16 - rem
		p.Write(buf[:padLen])
	}
}

func writeUint64(p *poly1305.MAC, n int) {
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(n))
	p.Write(buf[:])
}

// GBC (M76, 0062 decision 3): dst is owned and returned extended (Go's
// sliceForAppend writes into dst's spare capacity, which GBC does not
// lend apart from dst: the result is append(dst, ...), as crypto/cipher's
// gcmFallback); the Poly1305 key is the key stream XORed into a zero
// block (Go: in place); the tag is copied from Sum(nil) (Go: appended
// into tag[:0]). Same bytes.
//
//gbc:param dst=own
func (c *chacha20poly1305) sealGeneric(dst, nonce, plaintext, additionalData []byte) []byte {
	n0 := len(dst)
	ret := append(dst, make([]byte, len(plaintext)+poly1305.TagSize)...)
	out := ret[n0:]
	if alias.InexactOverlap(out, plaintext) {
		panic("chacha20poly1305: invalid buffer overlap of output and input")
	}
	if alias.AnyOverlap(out, additionalData) {
		panic("chacha20poly1305: invalid buffer overlap of output and additional data")
	}

	var polyKey, zero [32]byte
	s, _ := chacha20.NewUnauthenticatedCipher(c.key[:], nonce)
	s.XORKeyStream(polyKey[:], zero[:])
	s.SetCounter(1) // set the counter to 1, skipping 32 bytes
	s.XORKeyStream(out[:len(plaintext)], plaintext)

	p := poly1305.New(&polyKey)
	writeWithPadding(p, additionalData)
	writeWithPadding(p, out[:len(plaintext)])
	writeUint64(p, len(additionalData))
	writeUint64(p, len(plaintext))
	copy(out[len(plaintext):], p.Sum(nil))

	return ret
}

// GBC (M76): as sealGeneric; on failure dst is dropped (Go returns nil
// and leaves dst's length unchanged).
//
//gbc:param dst=own
func (c *chacha20poly1305) openGeneric(dst, nonce, ciphertext, additionalData []byte) ([]byte, error) {
	tag := ciphertext[len(ciphertext)-16:]
	ciphertext = ciphertext[:len(ciphertext)-16]

	var polyKey, zero [32]byte
	s, _ := chacha20.NewUnauthenticatedCipher(c.key[:], nonce)
	s.XORKeyStream(polyKey[:], zero[:])
	s.SetCounter(1) // set the counter to 1, skipping 32 bytes

	p := poly1305.New(&polyKey)
	writeWithPadding(p, additionalData)
	writeWithPadding(p, ciphertext)
	writeUint64(p, len(additionalData))
	writeUint64(p, len(ciphertext))

	n0 := len(dst)
	ret := append(dst, make([]byte, len(ciphertext))...)
	out := ret[n0:]
	if alias.InexactOverlap(out, ciphertext) {
		panic("chacha20poly1305: invalid buffer overlap of output and input")
	}
	if alias.AnyOverlap(out, additionalData) {
		panic("chacha20poly1305: invalid buffer overlap of output and additional data")
	}
	if !p.Verify(tag) {
		for i := range out {
			out[i] = 0
		}
		return nil, errOpen
	}

	s.XORKeyStream(out, ciphertext)
	return ret, nil
}
