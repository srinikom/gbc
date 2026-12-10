// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package hpke

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"

	"gbc/stdlib/gosrc/govendor/golang.org/x/crypto/chacha20poly1305"
)

// The AEAD is one of the three components of an HPKE ciphersuite, implementing
// symmetric encryption.
type AEAD interface {
	ID() uint16
	keySize() int
	nonceSize() int
	//gbc:param key=view
	aead(key []byte) (cipher.AEAD, error)
}

// NewAEAD returns the AEAD implementation for the given AEAD ID.
//
// Applications are encouraged to use specific implementations like [AES128GCM]
// or [ChaCha20Poly1305] instead, unless runtime agility is required.
func NewAEAD(id uint16) (AEAD, error) {
	switch id {
	case 0x0001: // AES-128-GCM
		return AES128GCM(), nil
	case 0x0002: // AES-256-GCM
		return AES256GCM(), nil
	case 0x0003: // ChaCha20Poly1305
		return ChaCha20Poly1305(), nil
	case 0xFFFF: // Export-only
		return ExportOnly(), nil
	default:
		return nil, fmt.Errorf("unsupported AEAD %04x", id)
	}
}

// AES128GCM returns an AES-128-GCM AEAD implementation.
func AES128GCM() AEAD { return aead{id: 0x0001} }

// AES256GCM returns an AES-256-GCM AEAD implementation.
func AES256GCM() AEAD { return aead{id: 0x0002} }

// ChaCha20Poly1305 returns a ChaCha20Poly1305 AEAD implementation.
func ChaCha20Poly1305() AEAD { return aead{id: 0x0003} }

// ExportOnly returns a placeholder AEAD implementation that cannot encrypt or
// decrypt, but only export secrets with [Sender.Export] or [Recipient.Export].
//
// When this is used, [Sender.Seal] and [Recipient.Open] return errors.
func ExportOnly() AEAD { return exportOnlyAEAD{} }

// aead is one of the AEADs (GBC (M76, docs/design/0077-public-key-crypto.md
// decision 7): a Copy value identified by its ID, as ecdh's curves; Go
// hands out pointers to package-level singletons holding the sizes and
// the constructor).
type aead struct {
	id uint16
}

func (a aead) ID() uint16 {
	return a.id
}

//gbc:param key=view
func (a aead) aead(key []byte) (cipher.AEAD, error) {
	if len(key) != a.keySize() {
		return nil, errors.New("invalid key size")
	}
	if a.id == 0x0003 {
		return chacha20poly1305.New(key)
	}
	return newAESGCM(key)
}

func (a aead) keySize() int {
	switch a.id {
	case 0x0001:
		return 128 / 8
	case 0x0002:
		return 256 / 8
	}
	return chacha20poly1305.KeySize
}

func (a aead) nonceSize() int {
	if a.id == 0x0003 {
		return chacha20poly1305.NonceSize
	}
	return 96 / 8
}

// newAESGCM returns AES-GCM with a 12-byte nonce and a 16-byte tag (GBC
// (M76): crypto/cipher's GCM over crypto/aes; Go uses the FIPS module's
// gcm.NewGCMForHPKE, which differs only in FIPS 140-3 mode, never on in
// GBC).
//
//gbc:param key=view
func newAESGCM(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

type exportOnlyAEAD struct{}

func (exportOnlyAEAD) ID() uint16 {
	return 0xFFFF
}

//gbc:param key=view
func (exportOnlyAEAD) aead(key []byte) (cipher.AEAD, error) {
	return nil, nil
}

func (exportOnlyAEAD) keySize() int {
	return 0
}

func (exportOnlyAEAD) nonceSize() int {
	return 0
}
