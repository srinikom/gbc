// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// GBC (M72, docs/design/0062-crypto-primitives.md): the functions take
// h func() hash.Hash where Go's are generic over the hash type: an
// interface value owns a heap value, which a type parameter's value is
// not.
package hkdf

import (
	"gbc/stdlib/gosrc/crypto/internal/fips140"
	"gbc/stdlib/gosrc/crypto/internal/fips140/hmac"
	"hash"
)

// GBC (M72): Go replaces a nil salt by h().Size() zero bytes; HMAC pads
// its key with zeros to the block size, so an empty salt is the same key
// and the replacement is left out (GBC lends salt as a view, which
// cannot be compared with nil).
//
//gbc:param secret=view salt=view
func Extract(h func() hash.Hash, secret, salt []byte) []byte {
	if len(secret) < 112/8 {
		fips140.RecordNonApproved()
	}
	extractor := hmac.New(h, salt)
	// GBC (M72): no hmac.MarkAsUsedInKDF(extractor) (the service indicator is off)
	extractor.Write(secret)

	return extractor.Sum(nil)
}

func Expand(h func() hash.Hash, pseudorandomKey []byte, info string, keyLen int) []byte {
	out := make([]byte, 0, keyLen)
	expander := hmac.New(h, pseudorandomKey)
	// GBC (M72): no hmac.MarkAsUsedInKDF(expander) (the service indicator is off)
	var counter uint8
	var buf []byte

	for len(out) < keyLen {
		counter++
		if counter == 0 {
			panic("hkdf: counter overflow")
		}
		if counter > 1 {
			expander.Reset()
		}
		expander.Write(buf)
		expander.Write([]byte(info))
		expander.Write([]byte{counter})
		buf = expander.Sum(nil) // GBC (M72): a new slice (buf[:0] would borrow buf)
		remain := keyLen - len(out)
		remain = min(remain, len(buf))
		out = append(out, buf[:remain]...)
	}

	return out
}

//gbc:param secret=view salt=view
func Key(h func() hash.Hash, secret, salt []byte, info string, keyLen int) []byte {
	prk := Extract(h, secret, salt)
	return Expand(h, prk, info, keyLen)
}
