// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package rc4 implements RC4 encryption, as defined in Bruce Schneier's
// Applied Cryptography.
//
// RC4 is cryptographically broken and should not be used for secure
// applications.
package rc4

import (
	"errors"
	"gbc/stdlib/gosrc/crypto/internal/fips140/alias"
	"gbc/stdlib/gosrc/crypto/internal/fips140only"
	"strconv"
	"sync"
)

// rc4State is the permutation and the two indices.
type rc4State struct {
	s    [256]uint32
	i, j uint8
}

// A Cipher is an instance of RC4 using a particular key.
//
// GBC (M72, docs/design/0062-crypto-primitives.md): the state is behind a
// mutex, as XORKeyStream is called through a shared cipher.Stream; a
// Cipher is safe for concurrent use.
type Cipher struct {
	mu sync.Mutex //gbc:guards st
	st rc4State
}

type KeySizeError int

func (k KeySizeError) Error() string {
	return "crypto/rc4: invalid key size " + strconv.Itoa(int(k))
}

// NewCipher creates and returns a new [Cipher]. The key argument should be the
// RC4 key, at least 1 byte and at most 256 bytes.
func NewCipher(key []byte) (*Cipher, error) {
	if fips140only.Enforced() {
		return nil, errors.New("crypto/rc4: use of RC4 is not allowed in FIPS 140-only mode")
	}
	k := len(key)
	if k < 1 || k > 256 {
		return nil, KeySizeError(k)
	}
	c := new(Cipher)
	c.mu.Lock()
	for i := 0; i < 256; i++ {
		c.st.s[i] = uint32(i)
	}
	var j uint8 = 0
	for i := 0; i < 256; i++ {
		j += uint8(c.st.s[i]) + key[i%k]
		c.st.s[i], c.st.s[j] = c.st.s[j], c.st.s[i]
	}
	c.mu.Unlock()
	return c, nil
}

// Reset zeros the key data and makes the [Cipher] unusable.
//
// Deprecated: Reset can't guarantee that the key will be entirely removed from
// the process's memory.
func (c *Cipher) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.st.s[:])
	c.st.i, c.st.j = 0, 0
}

// XORKeyStream sets dst to the result of XORing src with the key stream.
// Dst and src must overlap entirely or not at all.
func (c *Cipher) XORKeyStream(dst, src []byte) {
	if len(src) == 0 {
		return
	}
	if alias.InexactOverlap(dst[:len(src)], src) {
		panic("crypto/rc4: invalid buffer overlap")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	i, j := c.st.i, c.st.j
	_ = dst[len(src)-1]
	for k, v := range src {
		i += 1
		x := c.st.s[i]
		j += uint8(x)
		y := c.st.s[j]
		c.st.s[i], c.st.s[j] = y, x
		dst[k] = v ^ uint8(c.st.s[uint8(x+y)])
	}
	c.st.i, c.st.j = i, j
}
