// Copyright 2022 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package ecdh

// GBC (M76, docs/design/0077-public-key-crypto.md decision 7): the NIST
// curves are a Copy value naming the curve (Go: package-level pointers
// to structs of closures over the generic FIPS functions); the methods
// switch on it; the FIPS functions are instantiated explicitly (GBC
// does not infer P from the curve's box). No BoringCrypto, no FIPS 140-only mode (never on). As
// in Go without GODEBUG cryptocustomrand=1, GenerateKey ignores its
// reader and reads crypto/internal/rand.Reader.

import (
	"bytes"
	"errors"
	"gbc/stdlib/gosrc/crypto/internal/fips140/ecdh"
	"gbc/stdlib/gosrc/crypto/internal/fips140/nistec"
	"gbc/stdlib/gosrc/crypto/internal/rand"
	"io"
)

type nistCurve struct {
	id uint8 // 1: P-256, 2: P-384, 3: P-521
}

func (c nistCurve) curveID() uint8 { return c.id }

func (c nistCurve) String() string {
	switch c.id {
	case 1:
		return "P-256"
	case 2:
		return "P-384"
	}
	return "P-521"
}

func (c nistCurve) generate() (*ecdh.PrivateKey, error) {
	switch c.id {
	case 1:
		return ecdh.GenerateKey[*nistec.P256Point](ecdh.P256(), rand.Reader)
	case 2:
		return ecdh.GenerateKey[*nistec.P384Point](ecdh.P384(), rand.Reader)
	}
	return ecdh.GenerateKey[*nistec.P521Point](ecdh.P521(), rand.Reader)
}

//gbc:param b=view
func (c nistCurve) newPrivateKey(b []byte) (*ecdh.PrivateKey, error) {
	switch c.id {
	case 1:
		return ecdh.NewPrivateKey[*nistec.P256Point](ecdh.P256(), b)
	case 2:
		return ecdh.NewPrivateKey[*nistec.P384Point](ecdh.P384(), b)
	}
	return ecdh.NewPrivateKey[*nistec.P521Point](ecdh.P521(), b)
}

//gbc:param publicKey=view
func (c nistCurve) newPublicKey(publicKey []byte) (*ecdh.PublicKey, error) {
	switch c.id {
	case 1:
		return ecdh.NewPublicKey[*nistec.P256Point](ecdh.P256(), publicKey)
	case 2:
		return ecdh.NewPublicKey[*nistec.P384Point](ecdh.P384(), publicKey)
	}
	return ecdh.NewPublicKey[*nistec.P521Point](ecdh.P521(), publicKey)
}

func (c nistCurve) sharedSecret(priv *ecdh.PrivateKey, pub *ecdh.PublicKey) (sharedSecret []byte, err error) {
	switch c.id {
	case 1:
		return ecdh.ECDH[*nistec.P256Point](ecdh.P256(), priv, pub)
	case 2:
		return ecdh.ECDH[*nistec.P384Point](ecdh.P384(), priv, pub)
	}
	return ecdh.ECDH[*nistec.P521Point](ecdh.P521(), priv, pub)
}

// newKey builds the PrivateKey of fk (GBC (M76): the public key's bytes
// are copied out of fk before fk moves into the key).
func (c nistCurve) newKey(fk *ecdh.PrivateKey) *PrivateKey {
	priv := bytes.Clone(fk.Bytes())
	pub := bytes.Clone(fk.PublicKey().Bytes())
	return &PrivateKey{
		curve:      c,
		privateKey: priv,
		fips:       fk,
		publicKey:  &PublicKey{curve: c, publicKey: pub},
	}
}

//gbc:param r=ref
func (c nistCurve) GenerateKey(r io.Reader) (*PrivateKey, error) {
	privateKey, err := c.generate()
	if err != nil {
		return nil, err
	}
	return c.newKey(privateKey), nil
}

//gbc:param key=view
func (c nistCurve) NewPrivateKey(key []byte) (*PrivateKey, error) {
	fk, err := c.newPrivateKey(key)
	if err != nil {
		return nil, err
	}
	return c.newKey(fk), nil
}

//gbc:param key=view
func (c nistCurve) NewPublicKey(key []byte) (*PublicKey, error) {
	// Reject the point at infinity and compressed encodings.
	// Note that boring.NewPublicKeyECDH would reject them, too.
	if len(key) == 0 || key[0] != 4 {
		return nil, errors.New("crypto/ecdh: invalid public key")
	}
	if _, err := c.newPublicKey(key); err != nil {
		return nil, err
	}
	return &PublicKey{curve: c, publicKey: bytes.Clone(key)}, nil
}

func (c nistCurve) ecdh(local *PrivateKey, remote *PublicKey) ([]byte, error) {
	// GBC (M76): the remote key is decoded here (it was validated by
	// NewPublicKey or comes from a PrivateKey).
	pub, err := c.newPublicKey(remote.publicKey)
	if err != nil {
		return nil, err
	}
	return c.sharedSecret(local.fips, pub)
}

// P256 returns a [Curve] which implements NIST P-256 (FIPS 186-3, section D.2.3),
// also known as secp256r1 or prime256v1.
//
// Multiple invocations of this function will return the same value, which can
// be used for equality checks and switch statements.
func P256() Curve { return nistCurve{1} }

// P384 returns a [Curve] which implements NIST P-384 (FIPS 186-3, section D.2.4),
// also known as secp384r1.
//
// Multiple invocations of this function will return the same value, which can
// be used for equality checks and switch statements.
func P384() Curve { return nistCurve{2} }

// P521 returns a [Curve] which implements NIST P-521 (FIPS 186-3, section D.2.5),
// also known as secp521r1.
//
// Multiple invocations of this function will return the same value, which can
// be used for equality checks and switch statements.
func P521() Curve { return nistCurve{3} }
