// Copyright 2025 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package hpke

import (
	"crypto/hkdf"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"errors"
	"fmt"
	"gbc/stdlib/gosrc/internal/byteorder"
	"hash"
)

// The KDF is one of the three components of an HPKE ciphersuite, implementing
// key derivation.
type KDF interface {
	ID() uint16
	oneStage() bool
	size() int // Nh
	//gbc:param suiteID=view inputKey=view context=view
	labeledDerive(suiteID, inputKey []byte, label string, context []byte, length uint16) ([]byte, error)
	//gbc:param suiteID=view salt=view inputKey=view
	labeledExtract(suiteID, salt []byte, label string, inputKey []byte) ([]byte, error)
	//gbc:param suiteID=view randomKey=view info=view
	labeledExpand(suiteID, randomKey []byte, label string, info []byte, length uint16) ([]byte, error)
}

// NewKDF returns the KDF implementation for the given KDF ID.
//
// Applications are encouraged to use specific implementations like [HKDFSHA256]
// instead, unless runtime agility is required.
func NewKDF(id uint16) (KDF, error) {
	switch id {
	case 0x0001: // HKDF-SHA256
		return HKDFSHA256(), nil
	case 0x0002: // HKDF-SHA384
		return HKDFSHA384(), nil
	case 0x0003: // HKDF-SHA512
		return HKDFSHA512(), nil
	case 0x0010: // SHAKE128
		return SHAKE128(), nil
	case 0x0011: // SHAKE256
		return SHAKE256(), nil
	default:
		return nil, fmt.Errorf("unsupported KDF %04x", id)
	}
}

// HKDFSHA256 returns an HKDF-SHA256 KDF implementation.
func HKDFSHA256() KDF { return hkdfKDF{id: 0x0001} }

// HKDFSHA384 returns an HKDF-SHA384 KDF implementation.
func HKDFSHA384() KDF { return hkdfKDF{id: 0x0002} }

// HKDFSHA512 returns an HKDF-SHA512 KDF implementation.
func HKDFSHA512() KDF { return hkdfKDF{id: 0x0003} }

// hkdfKDF is one of the HKDF KDFs (GBC (M76, docs/design/0077-public-key-crypto.md
// decision 7): a Copy value identified by its ID, as ecdh's curves; Go
// hands out pointers to package-level singletons holding the hash
// constructor and size).
type hkdfKDF struct {
	id uint16
}

// hash returns the KDF's hash constructor (GBC (M76): Go's hash field).
func (kdf hkdfKDF) hash() func() hash.Hash {
	switch kdf.id {
	case 0x0002:
		return sha512.New384
	case 0x0003:
		return sha512.New
	}
	return sha256.New
}

func (kdf hkdfKDF) ID() uint16 {
	return kdf.id
}

func (kdf hkdfKDF) size() int {
	switch kdf.id {
	case 0x0002:
		return sha512.Size384
	case 0x0003:
		return sha512.Size
	}
	return sha256.Size
}

func (kdf hkdfKDF) oneStage() bool {
	return false
}

//gbc:param suiteID=view inputKey=view context=view
func (kdf hkdfKDF) labeledDerive(suiteID, inputKey []byte, label string, context []byte, length uint16) ([]byte, error) {
	return nil, errors.New("hpke: internal error: labeledDerive called on two-stage KDF")
}

//gbc:param suiteID=view salt=view inputKey=view
func (kdf hkdfKDF) labeledExtract(suiteID []byte, salt []byte, label string, inputKey []byte) ([]byte, error) {
	labeledIKM := make([]byte, 0, 7+len(suiteID)+len(label)+len(inputKey))
	labeledIKM = append(labeledIKM, []byte("HPKE-v1")...)
	labeledIKM = append(labeledIKM, suiteID...)
	labeledIKM = append(labeledIKM, label...)
	labeledIKM = append(labeledIKM, inputKey...)
	return hkdf.Extract(kdf.hash(), labeledIKM, salt)
}

//gbc:param suiteID=view randomKey=view info=view
func (kdf hkdfKDF) labeledExpand(suiteID []byte, randomKey []byte, label string, info []byte, length uint16) ([]byte, error) {
	labeledInfo := make([]byte, 0, 2+7+len(suiteID)+len(label)+len(info))
	labeledInfo = byteorder.BEAppendUint16(labeledInfo, length)
	labeledInfo = append(labeledInfo, []byte("HPKE-v1")...)
	labeledInfo = append(labeledInfo, suiteID...)
	labeledInfo = append(labeledInfo, label...)
	labeledInfo = append(labeledInfo, info...)
	return hkdf.Expand(kdf.hash(), randomKey, string(labeledInfo), int(length))
}

// SHAKE128 returns a SHAKE128 KDF implementation.
func SHAKE128() KDF {
	return shakeKDF{id: 0x0010}
}

// SHAKE256 returns a SHAKE256 KDF implementation.
func SHAKE256() KDF {
	return shakeKDF{id: 0x0011}
}

// shakeKDF is one of the SHAKE KDFs (GBC (M76): a Copy value identified
// by its ID, as hkdfKDF).
type shakeKDF struct {
	id uint16
}

func (kdf shakeKDF) ID() uint16 {
	return kdf.id
}

func (kdf shakeKDF) size() int {
	if kdf.id == 0x0011 {
		return 64
	}
	return 32
}

func (kdf shakeKDF) oneStage() bool {
	return true
}

//gbc:param suiteID=view inputKey=view context=view
func (kdf shakeKDF) labeledDerive(suiteID, inputKey []byte, label string, context []byte, length uint16) ([]byte, error) {
	// GBC (M76): Go's hash field, chosen by id.
	H := sha3.NewSHAKE128()
	if kdf.id == 0x0011 {
		H = sha3.NewSHAKE256()
	}
	H.Write(inputKey)
	H.Write([]byte("HPKE-v1"))
	H.Write(suiteID)
	H.Write([]byte{byte(len(label) >> 8), byte(len(label))})
	H.Write([]byte(label))
	H.Write([]byte{byte(length >> 8), byte(length)})
	H.Write(context)
	out := make([]byte, length)
	H.Read(out)
	return out, nil
}

//gbc:param suiteID=view salt=view inputKey=view
func (kdf shakeKDF) labeledExtract(suiteID, salt []byte, label string, inputKey []byte) ([]byte, error) {
	return nil, errors.New("hpke: internal error: labeledExtract called on one-stage KDF")
}

//gbc:param suiteID=view randomKey=view info=view
func (kdf shakeKDF) labeledExpand(suiteID, randomKey []byte, label string, info []byte, length uint16) ([]byte, error) {
	return nil, errors.New("hpke: internal error: labeledExpand called on one-stage KDF")
}
