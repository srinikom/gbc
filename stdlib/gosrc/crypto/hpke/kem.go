// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package hpke

import (
	"bytes"
	"crypto/ecdh"
	"errors"
	"fmt"

	"gbc/stdlib/gosrc/crypto/internal/rand"
	"gbc/stdlib/gosrc/internal/byteorder"
)

// A KEM is a Key Encapsulation Mechanism, one of the three components of an
// HPKE ciphersuite.
type KEM interface {
	// ID returns the HPKE KEM identifier.
	ID() uint16

	// GenerateKey generates a new key pair.
	GenerateKey() (PrivateKey, error)

	// NewPublicKey deserializes a public key from bytes.
	//
	// It implements DeserializePublicKey, as defined in RFC 9180.
	//
	// GBC (M76): the bytes are borrowed (parameter named for the
	// directive; Go's is unnamed), as are those of NewPrivateKey and
	// DeriveKeyPair.
	//
	//gbc:param data=view
	NewPublicKey(data []byte) (PublicKey, error)

	// NewPrivateKey deserializes a private key from bytes.
	//
	// It implements DeserializePrivateKey, as defined in RFC 9180.
	//
	//gbc:param data=view
	NewPrivateKey(data []byte) (PrivateKey, error)

	// DeriveKeyPair derives a key pair from the given input keying material.
	//
	// It implements DeriveKeyPair, as defined in RFC 9180.
	//
	//gbc:param ikm=view
	DeriveKeyPair(ikm []byte) (PrivateKey, error)

	encSize() int
}

// NewKEM returns the KEM implementation for the given KEM ID.
//
// Applications are encouraged to use specific implementations like [DHKEM] or
// [MLKEM768X25519] instead, unless runtime agility is required.
func NewKEM(id uint16) (KEM, error) {
	switch id {
	case 0x0010: // DHKEM(P-256, HKDF-SHA256)
		return DHKEM(ecdh.P256()), nil
	case 0x0011: // DHKEM(P-384, HKDF-SHA384)
		return DHKEM(ecdh.P384()), nil
	case 0x0012: // DHKEM(P-521, HKDF-SHA512)
		return DHKEM(ecdh.P521()), nil
	case 0x0020: // DHKEM(X25519, HKDF-SHA256)
		return DHKEM(ecdh.X25519()), nil
	case 0x0041: // ML-KEM-768
		return MLKEM768(), nil
	case 0x0042: // ML-KEM-1024
		return MLKEM1024(), nil
	case 0x647a: // MLKEM768-X25519
		return MLKEM768X25519(), nil
	case 0x0050: // MLKEM768-P256
		return MLKEM768P256(), nil
	case 0x0051: // MLKEM1024-P384
		return MLKEM1024P384(), nil
	default:
		return nil, errors.New("unsupported KEM")
	}
}

// A PublicKey is an instantiation of a KEM (one of the three components of an
// HPKE ciphersuite) with an encapsulation key (i.e. the public key).
//
// A PublicKey is usually obtained from a method of the corresponding [KEM] or
// [PrivateKey], such as [KEM.NewPublicKey] or [PrivateKey.PublicKey].
type PublicKey interface {
	// KEM returns the instantiated KEM.
	KEM() KEM

	// Bytes returns the public key as the output of SerializePublicKey.
	Bytes() []byte

	encap() (sharedSecret, enc []byte, err error)
}

// A PrivateKey is an instantiation of a KEM (one of the three components of
// an HPKE ciphersuite) with a decapsulation key (i.e. the secret key).
//
// A PrivateKey is usually obtained from a method of the corresponding [KEM],
// such as [KEM.GenerateKey] or [KEM.NewPrivateKey].
type PrivateKey interface {
	// KEM returns the instantiated KEM.
	KEM() KEM

	// Bytes returns the private key as the output of SerializePrivateKey, as
	// defined in RFC 9180.
	//
	// Note that for X25519 this might not match the input to NewPrivateKey.
	// This is a requirement of RFC 9180, Section 7.1.2.
	Bytes() ([]byte, error)

	// PublicKey returns the corresponding PublicKey.
	PublicKey() PublicKey

	//gbc:param enc=view
	decap(enc []byte) (sharedSecret []byte, err error)
}

// dhKEM is one of the DH-based KEMs (GBC (M76, docs/design/0077-public-key-crypto.md
// decision 7): a Copy value; Go hands out pointers to package-level
// singletons, compared by identity, whose KDF and curve fields are here
// the methods kdf and curve, chosen by id).
type dhKEM struct {
	id      uint16
	Nsecret uint16
	Nsk     uint16
	Nenc    int
}

// kdf returns the KEM's KDF (GBC (M76): Go's kdf field).
func (kem dhKEM) kdf() hkdfKDF {
	switch kem.id {
	case 0x0011:
		return hkdfKDF{id: 0x0002}
	case 0x0012:
		return hkdfKDF{id: 0x0003}
	}
	return hkdfKDF{id: 0x0001}
}

// curve returns the KEM's curve (GBC (M76): Go's curve field).
func (kem dhKEM) curve() ecdh.Curve {
	switch kem.id {
	case 0x0010:
		return ecdh.P256()
	case 0x0011:
		return ecdh.P384()
	case 0x0012:
		return ecdh.P521()
	}
	return ecdh.X25519()
}

//gbc:param dhKey=view kemContext=view
func (kem dhKEM) extractAndExpand(dhKey, kemContext []byte) ([]byte, error) {
	suiteID := byteorder.BEAppendUint16([]byte("KEM"), kem.id)
	eaePRK, err := kem.kdf().labeledExtract(suiteID, nil, "eae_prk", dhKey)
	if err != nil {
		return nil, err
	}
	return kem.kdf().labeledExpand(suiteID, eaePRK, "shared_secret", kemContext, kem.Nsecret)
}

func (kem dhKEM) ID() uint16 {
	return kem.id
}

func (kem dhKEM) encSize() int {
	return kem.Nenc
}

// GBC (M76): Copy values (Go: pointers, see dhKEM).
var dhKEMP256 = dhKEM{0x0010, 32, 32, 65}
var dhKEMP384 = dhKEM{0x0011, 48, 48, 97}
var dhKEMP521 = dhKEM{0x0012, 64, 66, 133}
var dhKEMX25519 = dhKEM{0x0020, 32, 32, 32}

// curveName returns the name of an ecdh curve (GBC (M76): Go compares
// ecdh.Curve values with ==, which GBC allows only with nil; every curve
// prints its name, and the set of curves is closed).
//
//gbc:param curve=ref
func curveName(curve ecdh.Curve) string {
	return fmt.Sprint(curve)
}

// DHKEM returns a KEM implementing one of
//
//   - DHKEM(P-256, HKDF-SHA256)
//   - DHKEM(P-384, HKDF-SHA384)
//   - DHKEM(P-521, HKDF-SHA512)
//   - DHKEM(X25519, HKDF-SHA256)
//
// depending on curve.
//
// GBC (M76): curve is borrowed.
//
//gbc:param curve=ref
func DHKEM(curve ecdh.Curve) KEM {
	switch curveName(curve) {
	case "P-256":
		return dhKEMP256
	case "P-384":
		return dhKEMP384
	case "P-521":
		return dhKEMP521
	case "X25519":
		return dhKEMX25519
	default:
		// The set of ecdh.Curve implementations is closed, because the
		// interface has unexported methods. Therefore, this default case is
		// only hit if a new curve is added that DHKEM doesn't support.
		return unsupportedCurveKEM{}
	}
}

type unsupportedCurveKEM struct{}

func (unsupportedCurveKEM) ID() uint16 {
	return 0
}
func (unsupportedCurveKEM) GenerateKey() (PrivateKey, error) {
	return nil, errors.New("unsupported curve")
}

//gbc:param data=view
func (unsupportedCurveKEM) NewPublicKey(data []byte) (PublicKey, error) {
	return nil, errors.New("unsupported curve")
}

//gbc:param data=view
func (unsupportedCurveKEM) NewPrivateKey(data []byte) (PrivateKey, error) {
	return nil, errors.New("unsupported curve")
}

//gbc:param ikm=view
func (unsupportedCurveKEM) DeriveKeyPair(ikm []byte) (PrivateKey, error) {
	return nil, errors.New("unsupported curve")
}
func (unsupportedCurveKEM) encSize() int {
	return 0
}

type dhKEMPublicKey struct {
	kem dhKEM
	pub *ecdh.PublicKey
}

// NewDHKEMPublicKey returns a PublicKey implementing
//
//   - DHKEM(P-256, HKDF-SHA256)
//   - DHKEM(P-384, HKDF-SHA384)
//   - DHKEM(P-521, HKDF-SHA512)
//   - DHKEM(X25519, HKDF-SHA256)
//
// depending on the underlying curve of pub ([ecdh.X25519], [ecdh.P256],
// [ecdh.P384], or [ecdh.P521]).
//
// This function is meant for applications that already have an instantiated
// crypto/ecdh public key. Otherwise, applications should use the
// [KEM.NewPublicKey] method of [DHKEM].
//
// GBC (M76): pub is borrowed and the PublicKey holds a new
// ecdh.PublicKey with the same bytes (Go keeps pub).
//
//gbc:param pub=ref
func NewDHKEMPublicKey(pub *ecdh.PublicKey) (PublicKey, error) {
	curve := pub.Curve() // GBC (M76): named, as is the KEM asserted
	k := DHKEM(curve)
	kem, ok := k.(dhKEM)
	if !ok {
		return nil, errors.New("unsupported curve")
	}
	own, err := pub.Curve().NewPublicKey(pub.Bytes())
	if err != nil {
		return nil, err
	}
	return &dhKEMPublicKey{
		kem: kem,
		pub: own,
	}, nil
}

//gbc:param data=view
func (kem dhKEM) NewPublicKey(data []byte) (PublicKey, error) {
	pub, err := kem.curve().NewPublicKey(data)
	if err != nil {
		return nil, err
	}
	return &dhKEMPublicKey{
		kem: kem,
		pub: pub,
	}, nil
}

func (pk *dhKEMPublicKey) KEM() KEM {
	return pk.kem
}

func (pk *dhKEMPublicKey) Bytes() []byte {
	return pk.pub.Bytes()
}

// GBC (M76): Go's testingOnlyGenerateKey hook (a fixed ephemeral key
// for its RFC 9180 vector tests) is left out.

func (pk *dhKEMPublicKey) encap() (sharedSecret []byte, encapPub []byte, err error) {
	privEph, err := pk.pub.Curve().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	dhVal, err := privEph.ECDH(pk.pub)
	if err != nil {
		return nil, nil, err
	}
	encPubEph := privEph.PublicKey().Bytes()

	encPubRecip := pk.pub.Bytes()
	// GBC (M76): kemContext is a new slice (Go appends to encPubEph,
	// whose capacity is its length, so the result is new there too).
	kemContext := append(bytes.Clone(encPubEph), encPubRecip...)
	sharedSecret, err = pk.kem.extractAndExpand(dhVal, kemContext)
	if err != nil {
		return nil, nil, err
	}
	return sharedSecret, encPubEph, nil
}

type dhKEMPrivateKey struct {
	kem  dhKEM
	priv ecdh.KeyExchanger
}

// NewDHKEMPrivateKey returns a PrivateKey implementing
//
//   - DHKEM(P-256, HKDF-SHA256)
//   - DHKEM(P-384, HKDF-SHA384)
//   - DHKEM(P-521, HKDF-SHA512)
//   - DHKEM(X25519, HKDF-SHA256)
//
// depending on the underlying curve of priv ([ecdh.X25519], [ecdh.P256],
// [ecdh.P384], or [ecdh.P521]).
//
// This function is meant for applications that already have an instantiated
// crypto/ecdh private key, or another implementation of a [ecdh.KeyExchanger]
// (e.g. a hardware key). Otherwise, applications should use the
// [KEM.NewPrivateKey] method of [DHKEM].
//
// GBC (M76): priv is moved into the PrivateKey (Go keeps a reference to
// it; a KeyExchanger may hold state GBC cannot copy).
func NewDHKEMPrivateKey(priv ecdh.KeyExchanger) (PrivateKey, error) {
	curve := priv.Curve() // GBC (M76): named, as is the KEM asserted
	k := DHKEM(curve)
	kem, ok := k.(dhKEM)
	if !ok {
		return nil, errors.New("unsupported curve")
	}
	return &dhKEMPrivateKey{
		kem:  kem,
		priv: priv,
	}, nil
}

func (kem dhKEM) GenerateKey() (PrivateKey, error) {
	priv, err := kem.curve().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return NewDHKEMPrivateKey(priv)
}

//gbc:param ikm=view
func (kem dhKEM) NewPrivateKey(ikm []byte) (PrivateKey, error) {
	priv, err := kem.curve().NewPrivateKey(ikm)
	if err != nil {
		return nil, err
	}
	return NewDHKEMPrivateKey(priv)
}

//gbc:param ikm=view
func (kem dhKEM) DeriveKeyPair(ikm []byte) (PrivateKey, error) {
	// DeriveKeyPair from RFC 9180 Section 7.1.3.
	suiteID := byteorder.BEAppendUint16([]byte("KEM"), kem.id)
	prk, err := kem.kdf().labeledExtract(suiteID, nil, "dkp_prk", ikm)
	if err != nil {
		return nil, err
	}
	if kem.id == dhKEMX25519.id { // GBC (M76): Go compares the pointers
		s, err := kem.kdf().labeledExpand(suiteID, prk, "sk", nil, kem.Nsk)
		if err != nil {
			return nil, err
		}
		return kem.NewPrivateKey(s)
	}
	var counter uint8
	for counter < 4 {
		s, err := kem.kdf().labeledExpand(suiteID, prk, "candidate", []byte{counter}, kem.Nsk)
		if err != nil {
			return nil, err
		}
		if kem.id == dhKEMP521.id { // GBC (M76): Go compares the pointers
			s[0] &= 0x01
		}
		r, err := kem.NewPrivateKey(s)
		if err != nil {
			counter++
			continue
		}
		return r, nil
	}
	panic("chance of four rejections is < 2^-128")
}

func (k *dhKEMPrivateKey) KEM() KEM {
	return k.kem
}

func (k *dhKEMPrivateKey) Bytes() ([]byte, error) {
	// Bizarrely, RFC 9180, Section 7.1.2 says SerializePrivateKey MUST
	// clamp the output, which I thought we all agreed to instead do as part
	// of the DH function, letting private keys be random bytes.
	//
	// At the same time, it says DeserializePrivateKey MUST also clamp,
	// implying that the input doesn't have to be clamped, so Bytes by spec
	// doesn't necessarily match the NewPrivateKey input.
	//
	// I'm sure this will not lead to any unexpected behavior or interop
	// issue whatsoever.
	priv, ok := k.priv.(*ecdh.PrivateKey)
	if !ok {
		return nil, errors.New("ecdh: private key does not support Bytes")
	}
	if k.kem.id == dhKEMX25519.id { // GBC (M76): Go compares the pointers
		b := priv.Bytes()
		b[0] &= 248
		b[31] &= 127
		b[31] |= 64
		return b, nil
	}
	return priv.Bytes(), nil
}

// GBC (M76): the PublicKey holds a new ecdh.PublicKey with the bytes of
// the key's (Go shares the key's).
func (k *dhKEMPrivateKey) PublicKey() PublicKey {
	pub, err := k.priv.Curve().NewPublicKey(k.priv.PublicKey().Bytes())
	if err != nil {
		panic("hpke: invalid public key of a private key")
	}
	return &dhKEMPublicKey{
		kem: k.kem,
		pub: pub,
	}
}

//gbc:param encPubEph=view
func (k *dhKEMPrivateKey) decap(encPubEph []byte) ([]byte, error) {
	pubEph, err := k.priv.Curve().NewPublicKey(encPubEph)
	if err != nil {
		return nil, err
	}
	dhVal, err := k.priv.ECDH(pubEph)
	if err != nil {
		return nil, err
	}
	// GBC (M76): a copy of encPubEph (Go appends to it clipped, which
	// copies too).
	kemContext := append(bytes.Clone(encPubEph), k.priv.PublicKey().Bytes()...)
	return k.kem.extractAndExpand(dhVal, kemContext)
}
