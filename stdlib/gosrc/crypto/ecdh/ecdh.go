// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package ecdh implements Elliptic Curve Diffie-Hellman over
// NIST curves and Curve25519.
package ecdh

// GBC (M76, docs/design/0077-public-key-crypto.md decision 7): Go 1.26.2's
// crypto/ecdh without BoringCrypto and FIPS 140-only mode (never on).
// The curves are Copy values (Go: pointers to package-level singletons,
// compared by identity; each curve type has one value, so value
// equality gives the same answers). PrivateKey.PublicKey returns a
// borrow of the key's public key, as Go returns the pointer it holds.
// The import paths are spelled gbc/stdlib/gosrc/....

import (
	"crypto"
	"crypto/subtle"
	"errors"
	"gbc/stdlib/gosrc/crypto/internal/fips140/ecdh"
	"io"
)

type Curve interface {
	// GenerateKey generates a random PrivateKey.
	//
	// Since Go 1.26, a secure source of random bytes is always used, and rand
	// is ignored unless GODEBUG=cryptocustomrand=1 is set. This setting will be
	// removed in a future Go release. Instead, use [testing/cryptotest.SetGlobalRandom].
	//
	// GBC (M76): rand is borrowed for the call (decision 6).
	//
	//gbc:param rand=ref
	GenerateKey(rand io.Reader) (*PrivateKey, error)

	// NewPrivateKey checks that key is valid and returns a PrivateKey.
	//
	// For NIST curves, this follows SEC 1, Version 2.0, Section 2.3.6, which
	// amounts to decoding the bytes as a fixed length big endian integer and
	// checking that the result is lower than the order of the curve. The zero
	// private key is also rejected, as the encoding of the corresponding public
	// key would be irregular.
	//
	// For X25519, this only checks the scalar length.
	//
	//gbc:param key=view
	NewPrivateKey(key []byte) (*PrivateKey, error)

	// NewPublicKey checks that key is valid and returns a PublicKey.
	//
	// For NIST curves, this decodes an uncompressed point according to SEC 1,
	// Version 2.0, Section 2.3.4. Compressed encodings and the point at
	// infinity are rejected.
	//
	// For X25519, this only checks the u-coordinate length. Adversarially
	// selected public keys can cause ECDH to return an error.
	//
	//gbc:param key=view
	NewPublicKey(key []byte) (*PublicKey, error)

	// ecdh performs an ECDH exchange and returns the shared secret. It's exposed
	// as the PrivateKey.ECDH method.
	//
	// The private method also allow us to expand the ECDH interface with more
	// methods in the future without breaking backwards compatibility.
	ecdh(local *PrivateKey, remote *PublicKey) ([]byte, error)

	// curveID identifies the curve (GBC (M76): GBC compares interface
	// values only with nil, so the package compares curves with
	// sameCurve; Go compares the Curve values).
	curveID() uint8
}

// sameCurve reports whether a and b are the same curve (GBC (M76): Go's
// a == b; see Curve.curveID).
func sameCurve(a, b Curve) bool {
	return a.curveID() == b.curveID()
}

// curveByID returns the curve with the given curveID (GBC (M76): an
// interface value is not copied; Go copies the Curve pointer).
func curveByID(id uint8) Curve {
	switch id {
	case 0:
		return X25519()
	case 1:
		return P256()
	case 2:
		return P384()
	}
	return P521()
}

// PublicKey is an ECDH public key, usually a peer's ECDH share sent over the wire.
//
// These keys can be parsed with [crypto/x509.ParsePKIXPublicKey] and encoded
// with [crypto/x509.MarshalPKIXPublicKey]. For NIST curves, they then need to
// be converted with [crypto/ecdsa.PublicKey.ECDH] after parsing.
type PublicKey struct {
	curve     Curve
	publicKey []byte
	// GBC (M76): no boring or fips fields; the shared-secret computation
	// decodes publicKey (Go decodes it in NewPublicKey and keeps the
	// result, which would borrow from or copy into each key).
}

// Bytes returns a copy of the encoding of the public key.
func (k *PublicKey) Bytes() []byte {
	// GBC (M76): a new slice (Go appends to an outlined array; same bytes).
	buf := make([]byte, len(k.publicKey))
	copy(buf, k.publicKey)
	return buf
}

// Equal returns whether x represents the same public key as k.
//
// Note that there can be equivalent public keys with different encodings which
// would return false from this check but behave the same way as inputs to ECDH.
//
// This check is performed in constant time as long as the key types and their
// curve match.
func (k *PublicKey) Equal(x crypto.PublicKey) bool {
	xx, ok := x.(*PublicKey)
	if !ok {
		return false
	}
	return sameCurve(k.curve, xx.curve) &&
		subtle.ConstantTimeCompare(k.publicKey, xx.publicKey) == 1
}

func (k *PublicKey) Curve() Curve {
	return curveByID(k.curve.curveID()) // GBC (M76): see curveByID
}

// KeyExchanger is an interface for an opaque private key that can be used for
// key exchange operations. For example, an ECDH key kept in a hardware module.
//
// It is implemented by [PrivateKey].
//
// GBC (M76): PublicKey's result is a shared borrow of the receiver
// (//gbc:result ref), as PrivateKey.PublicKey's is, so *PrivateKey
// implements it.
type KeyExchanger interface {
	//gbc:result ref
	PublicKey() *PublicKey
	Curve() Curve
	ECDH(*PublicKey) ([]byte, error)
}

// GBC (M76): Go's var _ KeyExchanger = (*PrivateKey)(nil) is left out
// (a GBC box is never nil); *PrivateKey implements KeyExchanger.

// PrivateKey is an ECDH private key, usually kept secret.
//
// These keys can be parsed with [crypto/x509.ParsePKCS8PrivateKey] and encoded
// with [crypto/x509.MarshalPKCS8PrivateKey]. For NIST curves, they then need to
// be converted with [crypto/ecdsa.PrivateKey.ECDH] after parsing.
type PrivateKey struct {
	curve      Curve
	privateKey []byte
	publicKey  *PublicKey
	fips       *ecdh.PrivateKey // GBC (M76): no boring field
}

// ECDH performs an ECDH exchange and returns the shared secret. The [PrivateKey]
// and [PublicKey] must use the same curve.
//
// For NIST curves, this performs ECDH as specified in SEC 1, Version 2.0,
// Section 3.3.1, and returns the x-coordinate encoded according to SEC 1,
// Version 2.0, Section 2.3.5. The result is never the point at infinity.
// This is also known as the Shared Secret Computation of the Ephemeral Unified
// Model scheme specified in NIST SP 800-56A Rev. 3, Section 6.1.2.2.
//
// For [X25519], this performs ECDH as specified in RFC 7748, Section 6.1. If
// the result is the all-zero value, ECDH returns an error.
func (k *PrivateKey) ECDH(remote *PublicKey) ([]byte, error) {
	if !sameCurve(k.curve, remote.curve) {
		return nil, errors.New("crypto/ecdh: private key and public key curves do not match")
	}
	return k.curve.ecdh(k, remote)
}

// Bytes returns a copy of the encoding of the private key.
func (k *PrivateKey) Bytes() []byte {
	// GBC (M76): a new slice (Go appends to an outlined array; same bytes).
	buf := make([]byte, len(k.privateKey))
	copy(buf, k.privateKey)
	return buf
}

// Equal returns whether x represents the same private key as k.
//
// Note that there can be equivalent private keys with different encodings which
// would return false from this check but behave the same way as inputs to [ECDH].
//
// This check is performed in constant time as long as the key types and their
// curve match.
func (k *PrivateKey) Equal(x crypto.PrivateKey) bool {
	xx, ok := x.(*PrivateKey)
	if !ok {
		return false
	}
	return sameCurve(k.curve, xx.curve) &&
		subtle.ConstantTimeCompare(k.privateKey, xx.privateKey) == 1
}

func (k *PrivateKey) Curve() Curve {
	return curveByID(k.curve.curveID()) // GBC (M76): see curveByID
}

// GBC (M76): the result is a shared borrow of k (Go returns the pointer
// k holds): k can be read while it is held (k.ECDH(k.PublicKey())), not
// changed; to keep the public key longer than k, keep its Bytes() or
// NewPublicKey of them.
//
//gbc:result ref borrows(k)
func (k *PrivateKey) PublicKey() *PublicKey {
	return k.publicKey
}

// Public implements the implicit interface of all standard library private
// keys. See the docs of [crypto.PrivateKey].
//
// GBC (M76): Public returns a new PublicKey equal to k.PublicKey() (Go
// returns the same pointer): a crypto.PublicKey is an owned interface
// value, which cannot hold a borrow of k.
func (k *PrivateKey) Public() crypto.PublicKey {
	pub := make([]byte, len(k.publicKey.publicKey))
	copy(pub, k.publicKey.publicKey)
	return &PublicKey{curve: curveByID(k.curve.curveID()), publicKey: pub}
}
