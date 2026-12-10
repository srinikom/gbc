// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package hpke

// GBC (M76): the hybrid and ML-KEM KEMs are Copy values identified by
// their IDs, whose parameters and constructors are methods (Go:
// pointers to package-level singletons with function fields). Go's
// fips140.WithoutEnforcement wrappers are left out (FIPS 140-only mode
// is never on in GBC, where they only call the function).

import (
	"bytes"
	"crypto"
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/sha3"
	"errors"

	"gbc/stdlib/gosrc/crypto/internal/fips140/drbg"
	"gbc/stdlib/gosrc/crypto/internal/rand"
	"gbc/stdlib/gosrc/internal/byteorder"
)

var mlkem768X25519 = hybridKEM{id: 0x647a}

// MLKEM768X25519 returns a KEM implementing MLKEM768-X25519 (a.k.a. X-Wing)
// from draft-ietf-hpke-pq.
func MLKEM768X25519() KEM {
	return mlkem768X25519
}

var mlkem768P256 = hybridKEM{id: 0x0050}

// MLKEM768P256 returns a KEM implementing MLKEM768-P256 from draft-ietf-hpke-pq.
func MLKEM768P256() KEM {
	return mlkem768P256
}

var mlkem1024P384 = hybridKEM{id: 0x0051}

// MLKEM1024P384 returns a KEM implementing MLKEM1024-P384 from draft-ietf-hpke-pq.
func MLKEM1024P384() KEM {
	return mlkem1024P384
}

// hybridKEM is one of the hybrid KEMs (GBC (M76): see the file comment).
type hybridKEM struct {
	id uint16
}

// label is Go's label field.
func (kem hybridKEM) label() string {
	switch kem.id {
	case 0x647a:
		return /**/ `\./` +
			/*   */ `/^\`
	case 0x0050:
		return "MLKEM768-P256"
	}
	return "MLKEM1024-P384"
}

// curve is Go's curve field.
func (kem hybridKEM) curve() ecdh.Curve {
	switch kem.id {
	case 0x647a:
		return ecdh.X25519()
	case 0x0050:
		return ecdh.P256()
	}
	return ecdh.P384()
}

// curveSeedSize is Go's curveSeedSize field.
func (kem hybridKEM) curveSeedSize() int {
	if kem.id == 0x0051 {
		return 48
	}
	return 32
}

// curvePointSize is Go's curvePointSize field.
func (kem hybridKEM) curvePointSize() int {
	switch kem.id {
	case 0x647a:
		return 32
	case 0x0050:
		return 65
	}
	return 97
}

// pqEncapsKeySize is Go's pqEncapsKeySize field.
func (kem hybridKEM) pqEncapsKeySize() int {
	if kem.id == 0x0051 {
		return mlkem.EncapsulationKeySize1024
	}
	return mlkem.EncapsulationKeySize768
}

// pqCiphertextSize is Go's pqCiphertextSize field.
func (kem hybridKEM) pqCiphertextSize() int {
	if kem.id == 0x0051 {
		return mlkem.CiphertextSize1024
	}
	return mlkem.CiphertextSize768
}

// pqNewPublicKey is Go's pqNewPublicKey field (GBC (M76): the results
// are returned in two steps, as Go's implicit conversion of a call's
// results is not translated).
//
//gbc:param data=view
func (kem hybridKEM) pqNewPublicKey(data []byte) (crypto.Encapsulator, error) {
	if kem.id == 0x0051 {
		k, err := mlkem.NewEncapsulationKey1024(data)
		if err != nil {
			return nil, err
		}
		return k, nil
	}
	k, err := mlkem.NewEncapsulationKey768(data)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// pqNewPrivateKey is Go's pqNewPrivateKey field.
//
//gbc:param data=view
func (kem hybridKEM) pqNewPrivateKey(data []byte) (crypto.Decapsulator, error) {
	if kem.id == 0x0051 {
		k, err := mlkem.NewDecapsulationKey1024(data)
		if err != nil {
			return nil, err
		}
		return k, nil
	}
	k, err := mlkem.NewDecapsulationKey768(data)
	if err != nil {
		return nil, err
	}
	return k, nil
}

func (kem hybridKEM) ID() uint16 {
	return kem.id
}

func (kem hybridKEM) encSize() int {
	return kem.pqCiphertextSize() + kem.curvePointSize()
}

//gbc:param ssPQ=view ssT=view ctT=view ekT=view
func (kem hybridKEM) sharedSecret(ssPQ, ssT, ctT, ekT []byte) []byte {
	h := sha3.New256()
	h.Write(ssPQ)
	h.Write(ssT)
	h.Write(ctT)
	h.Write(ekT)
	h.Write([]byte(kem.label()))
	return h.Sum(nil)
}

type hybridPublicKey struct {
	kem hybridKEM
	t   *ecdh.PublicKey
	pq  crypto.Encapsulator
}

// NewHybridPublicKey returns a PublicKey implementing one of
//
//   - MLKEM768-X25519 (a.k.a. X-Wing)
//   - MLKEM768-P256
//   - MLKEM1024-P384
//
// from draft-ietf-hpke-pq, depending on the underlying curve of t
// ([ecdh.X25519], [ecdh.P256], or [ecdh.P384]) and the type of pq (either
// *[mlkem.EncapsulationKey768] or *[mlkem.EncapsulationKey1024]).
//
// This function is meant for applications that already have instantiated
// crypto/ecdh and crypto/mlkem public keys. Otherwise, applications should use
// the [KEM.NewPublicKey] method of e.g. [MLKEM768X25519].
//
// GBC (M76): pq is moved into the PublicKey; t is borrowed and the
// PublicKey holds a new ecdh.PublicKey with its bytes (Go keeps both).
//
//gbc:param t=ref
func NewHybridPublicKey(pq crypto.Encapsulator, t *ecdh.PublicKey) (PublicKey, error) {
	own, err := t.Curve().NewPublicKey(t.Bytes())
	if err != nil {
		return nil, err
	}
	return newHybridPublicKey(pq, own)
}

// newHybridPublicKey is NewHybridPublicKey over an owned t (GBC (M76)).
func newHybridPublicKey(pq crypto.Encapsulator, t *ecdh.PublicKey) (PublicKey, error) {
	switch curveName(t.Curve()) {
	case "X25519":
		if _, ok := pq.(*mlkem.EncapsulationKey768); !ok {
			return nil, errors.New("invalid PQ KEM for X25519 hybrid")
		}
		return &hybridPublicKey{mlkem768X25519, t, pq}, nil
	case "P-256":
		if _, ok := pq.(*mlkem.EncapsulationKey768); !ok {
			return nil, errors.New("invalid PQ KEM for P-256 hybrid")
		}
		return &hybridPublicKey{mlkem768P256, t, pq}, nil
	case "P-384":
		if _, ok := pq.(*mlkem.EncapsulationKey1024); !ok {
			return nil, errors.New("invalid PQ KEM for P-384 hybrid")
		}
		return &hybridPublicKey{mlkem1024P384, t, pq}, nil
	default:
		return nil, errors.New("unsupported curve")
	}
}

//gbc:param data=view
func (kem hybridKEM) NewPublicKey(data []byte) (PublicKey, error) {
	if len(data) != kem.pqEncapsKeySize()+kem.curvePointSize() {
		return nil, errors.New("invalid public key size")
	}
	pq, err := kem.pqNewPublicKey(data[:kem.pqEncapsKeySize()])
	if err != nil {
		return nil, err
	}
	k, err := kem.curve().NewPublicKey(data[kem.pqEncapsKeySize():])
	if err != nil {
		return nil, err
	}
	return newHybridPublicKey(pq, k)
}

func (pk *hybridPublicKey) KEM() KEM {
	return pk.kem
}

func (pk *hybridPublicKey) Bytes() []byte {
	return append(pk.pq.Bytes(), pk.t.Bytes()...)
}

// GBC (M76): Go's testingOnlyEncapsulate hook is left out.

func (pk *hybridPublicKey) encap() (sharedSecret []byte, encapPub []byte, err error) {
	skE, err := pk.t.Curve().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	ssT, err := skE.ECDH(pk.t)
	if err != nil {
		return nil, nil, err
	}
	ctT := skE.PublicKey().Bytes()

	ssPQ, ctPQ := pk.pq.Encapsulate()

	ss := pk.kem.sharedSecret(ssPQ, ssT, ctT, pk.t.Bytes())
	ct := append(ctPQ, ctT...)
	return ss, ct, nil
}

type hybridPrivateKey struct {
	kem  hybridKEM
	seed []byte // can be nil
	t    ecdh.KeyExchanger
	pq   crypto.Decapsulator
}

// NewHybridPrivateKey returns a PrivateKey implementing
//
//   - MLKEM768-X25519 (a.k.a. X-Wing)
//   - MLKEM768-P256
//   - MLKEM1024-P384
//
// from draft-ietf-hpke-pq, depending on the underlying curve of t
// ([ecdh.X25519], [ecdh.P256], or [ecdh.P384]) and the type of pq.Encapsulator()
// (either *[mlkem.EncapsulationKey768] or *[mlkem.EncapsulationKey1024]).
//
// This function is meant for applications that already have instantiated
// crypto/ecdh and crypto/mlkem private keys, or another implementation of a
// [ecdh.KeyExchanger] and [crypto.Decapsulator] (e.g. a hardware key).
// Otherwise, applications should use the [KEM.NewPrivateKey] method of e.g.
// [MLKEM768X25519].
//
// GBC (M76): pq and t are moved into the PrivateKey (Go keeps references
// to them).
func NewHybridPrivateKey(pq crypto.Decapsulator, t ecdh.KeyExchanger) (PrivateKey, error) {
	return newHybridPrivateKey(pq, t, nil)
}

func (kem hybridKEM) GenerateKey() (PrivateKey, error) {
	seed := make([]byte, 32)
	drbg.Read(seed)
	return kem.NewPrivateKey(seed)
}

//gbc:param priv=view
func (kem hybridKEM) NewPrivateKey(priv []byte) (PrivateKey, error) {
	if len(priv) != 32 {
		return nil, errors.New("hpke: invalid hybrid KEM secret length")
	}

	s := sha3.NewSHAKE256()
	s.Write(priv)

	seedPQ := make([]byte, mlkem.SeedSize)
	s.Read(seedPQ)
	pq, err := kem.pqNewPrivateKey(seedPQ)
	if err != nil {
		return nil, err
	}

	seedT := make([]byte, kem.curveSeedSize())
	for {
		s.Read(seedT)
		k, err := kem.curve().NewPrivateKey(seedT)
		if err != nil {
			continue
		}
		return newHybridPrivateKey(pq, k, priv)
	}
}

//gbc:param seed=view
func newHybridPrivateKey(pq crypto.Decapsulator, t ecdh.KeyExchanger, seed []byte) (PrivateKey, error) {
	switch curveName(t.Curve()) {
	case "X25519":
		if _, ok := pq.Encapsulator().(*mlkem.EncapsulationKey768); !ok {
			return nil, errors.New("invalid PQ KEM for X25519 hybrid")
		}
		return &hybridPrivateKey{mlkem768X25519, bytes.Clone(seed), t, pq}, nil
	case "P-256":
		if _, ok := pq.Encapsulator().(*mlkem.EncapsulationKey768); !ok {
			return nil, errors.New("invalid PQ KEM for P-256 hybrid")
		}
		return &hybridPrivateKey{mlkem768P256, bytes.Clone(seed), t, pq}, nil
	case "P-384":
		if _, ok := pq.Encapsulator().(*mlkem.EncapsulationKey1024); !ok {
			return nil, errors.New("invalid PQ KEM for P-384 hybrid")
		}
		return &hybridPrivateKey{mlkem1024P384, bytes.Clone(seed), t, pq}, nil
	default:
		return nil, errors.New("unsupported curve")
	}
}

//gbc:param ikm=view
func (kem hybridKEM) DeriveKeyPair(ikm []byte) (PrivateKey, error) {
	suiteID := byteorder.BEAppendUint16([]byte("KEM"), kem.id)
	dk, err := SHAKE256().labeledDerive(suiteID, ikm, "DeriveKeyPair", nil, 32)
	if err != nil {
		return nil, err
	}
	return kem.NewPrivateKey(dk)
}

func (k *hybridPrivateKey) KEM() KEM {
	return k.kem
}

func (k *hybridPrivateKey) Bytes() ([]byte, error) {
	if k.seed == nil {
		return nil, errors.New("private key seed not available")
	}
	return bytes.Clone(k.seed), nil // GBC (M76): a copy (Go returns the seed)
}

// GBC (M76): the PublicKey holds a new ecdh.PublicKey with the bytes of
// the key's (Go shares the key's).
func (k *hybridPrivateKey) PublicKey() PublicKey {
	t, err := k.t.Curve().NewPublicKey(k.t.PublicKey().Bytes())
	if err != nil {
		panic("hpke: invalid public key of a private key")
	}
	return &hybridPublicKey{
		kem: k.kem,
		t:   t,
		pq:  k.pq.Encapsulator(),
	}
}

//gbc:param enc=view
func (k *hybridPrivateKey) decap(enc []byte) ([]byte, error) {
	if len(enc) != k.kem.pqCiphertextSize()+k.kem.curvePointSize() {
		return nil, errors.New("invalid encapsulated key size")
	}
	ctPQ, ctT := enc[:k.kem.pqCiphertextSize()], enc[k.kem.pqCiphertextSize():]
	ssPQ, err := k.pq.Decapsulate(ctPQ)
	if err != nil {
		return nil, err
	}
	pub, err := k.t.Curve().NewPublicKey(ctT)
	if err != nil {
		return nil, err
	}
	ssT, err := k.t.ECDH(pub)
	if err != nil {
		return nil, err
	}
	ss := k.kem.sharedSecret(ssPQ, ssT, ctT, k.t.PublicKey().Bytes())
	return ss, nil
}

var mlkem768 = mlkemKEM{id: 0x0041}

// MLKEM768X25519 returns a KEM implementing MLKEM768-X25519 (a.k.a. X-Wing)
// from draft-ietf-hpke-pq.
func MLKEM768() KEM {
	return mlkem768
}

var mlkem1024 = mlkemKEM{id: 0x0042}

// MLKEM1024P384 returns a KEM implementing MLKEM1024-P384 from draft-ietf-hpke-pq.
func MLKEM1024() KEM {
	return mlkem1024
}

// mlkemKEM is ML-KEM-768 or ML-KEM-1024 (GBC (M76): see the file
// comment).
type mlkemKEM struct {
	id uint16
}

// ciphertextSize is Go's ciphertextSize field.
func (kem mlkemKEM) ciphertextSize() int {
	if kem.id == 0x0042 {
		return mlkem.CiphertextSize1024
	}
	return mlkem.CiphertextSize768
}

// newPublicKey is Go's newPublicKey field.
//
//gbc:param data=view
func (kem mlkemKEM) newPublicKey(data []byte) (crypto.Encapsulator, error) {
	if kem.id == 0x0042 {
		k, err := mlkem.NewEncapsulationKey1024(data)
		if err != nil {
			return nil, err
		}
		return k, nil
	}
	k, err := mlkem.NewEncapsulationKey768(data)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// newPrivateKey is Go's newPrivateKey field.
//
//gbc:param data=view
func (kem mlkemKEM) newPrivateKey(data []byte) (crypto.Decapsulator, error) {
	if kem.id == 0x0042 {
		k, err := mlkem.NewDecapsulationKey1024(data)
		if err != nil {
			return nil, err
		}
		return k, nil
	}
	k, err := mlkem.NewDecapsulationKey768(data)
	if err != nil {
		return nil, err
	}
	return k, nil
}

// generateKey is Go's generateKey field.
func (kem mlkemKEM) generateKey() (crypto.Decapsulator, error) {
	if kem.id == 0x0042 {
		k, err := mlkem.GenerateKey1024()
		if err != nil {
			return nil, err
		}
		return k, nil
	}
	k, err := mlkem.GenerateKey768()
	if err != nil {
		return nil, err
	}
	return k, nil
}

func (kem mlkemKEM) ID() uint16 {
	return kem.id
}

func (kem mlkemKEM) encSize() int {
	return kem.ciphertextSize()
}

type mlkemPublicKey struct {
	kem mlkemKEM
	pq  crypto.Encapsulator
}

// NewMLKEMPublicKey returns a KEMPublicKey implementing
//
//   - ML-KEM-768
//   - ML-KEM-1024
//
// from draft-ietf-hpke-pq, depending on the type of pub
// (*[mlkem.EncapsulationKey768] or *[mlkem.EncapsulationKey1024]).
//
// This function is meant for applications that already have an instantiated
// crypto/mlkem public key. Otherwise, applications should use the
// [KEM.NewPublicKey] method of e.g. [MLKEM768].
//
// GBC (M76): pub is moved into the PublicKey (Go keeps a reference).
func NewMLKEMPublicKey(pub crypto.Encapsulator) (PublicKey, error) {
	switch pub.(type) {
	case *mlkem.EncapsulationKey768:
		return &mlkemPublicKey{mlkem768, pub}, nil
	case *mlkem.EncapsulationKey1024:
		return &mlkemPublicKey{mlkem1024, pub}, nil
	default:
		return nil, errors.New("unsupported public key type")
	}
}

//gbc:param data=view
func (kem mlkemKEM) NewPublicKey(data []byte) (PublicKey, error) {
	pq, err := kem.newPublicKey(data)
	if err != nil {
		return nil, err
	}
	return NewMLKEMPublicKey(pq)
}

func (pk *mlkemPublicKey) KEM() KEM {
	return pk.kem
}

func (pk *mlkemPublicKey) Bytes() []byte {
	return pk.pq.Bytes()
}

func (pk *mlkemPublicKey) encap() (sharedSecret []byte, encapPub []byte, err error) {
	ss, ct := pk.pq.Encapsulate()
	return ss, ct, nil
}

type mlkemPrivateKey struct {
	kem mlkemKEM
	pq  crypto.Decapsulator
}

// NewMLKEMPrivateKey returns a KEMPrivateKey implementing
//
//   - ML-KEM-768
//   - ML-KEM-1024
//
// from draft-ietf-hpke-pq, depending on the type of priv.Encapsulator()
// (either *[mlkem.EncapsulationKey768] or *[mlkem.EncapsulationKey1024]).
//
// This function is meant for applications that already have an instantiated
// crypto/mlkem private key. Otherwise, applications should use the
// [KEM.NewPrivateKey] method of e.g. [MLKEM768].
//
// GBC (M76): priv is moved into the PrivateKey (Go keeps a reference).
func NewMLKEMPrivateKey(priv crypto.Decapsulator) (PrivateKey, error) {
	switch priv.Encapsulator().(type) {
	case *mlkem.EncapsulationKey768:
		return &mlkemPrivateKey{mlkem768, priv}, nil
	case *mlkem.EncapsulationKey1024:
		return &mlkemPrivateKey{mlkem1024, priv}, nil
	default:
		return nil, errors.New("unsupported public key type")
	}
}

func (kem mlkemKEM) GenerateKey() (PrivateKey, error) {
	pq, err := kem.generateKey()
	if err != nil {
		return nil, err
	}
	return NewMLKEMPrivateKey(pq)
}

//gbc:param priv=view
func (kem mlkemKEM) NewPrivateKey(priv []byte) (PrivateKey, error) {
	pq, err := kem.newPrivateKey(priv)
	if err != nil {
		return nil, err
	}
	return NewMLKEMPrivateKey(pq)
}

//gbc:param ikm=view
func (kem mlkemKEM) DeriveKeyPair(ikm []byte) (PrivateKey, error) {
	suiteID := byteorder.BEAppendUint16([]byte("KEM"), kem.id)
	dk, err := SHAKE256().labeledDerive(suiteID, ikm, "DeriveKeyPair", nil, 64)
	if err != nil {
		return nil, err
	}
	return kem.NewPrivateKey(dk)
}

func (k *mlkemPrivateKey) KEM() KEM {
	return k.kem
}

func (k *mlkemPrivateKey) Bytes() ([]byte, error) {
	pq, ok := k.pq.(interface {
		Bytes() []byte
	})
	if !ok {
		return nil, errors.New("private key seed not available")
	}
	return pq.Bytes(), nil
}

func (k *mlkemPrivateKey) PublicKey() PublicKey {
	return &mlkemPublicKey{
		kem: k.kem,
		pq:  k.pq.Encapsulator(),
	}
}

//gbc:param enc=view
func (k *mlkemPrivateKey) decap(enc []byte) ([]byte, error) {
	return k.pq.Decapsulate(enc)
}
