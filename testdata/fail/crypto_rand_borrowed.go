package main

// The rand argument of crypto.Signer.Sign is lent for the call (M76,
// docs/design/0077-public-key-crypto.md decision 6): a Signer that keeps
// it past the call is rejected: storing rand makes its Sign take the
// reader owned, so it does not implement crypto.Signer.

import (
	"crypto"
	"crypto/ed25519"
	"io"
)

type keepingSigner struct {
	key  ed25519.PrivateKey
	last io.Reader
}

func (s *keepingSigner) Public() crypto.PublicKey { return s.key.Public() }

func (s *keepingSigner) Sign(rand io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	s.last = rand // stores the lent reader: rand is owned here, unlike Signer's
	return ed25519.Sign(s.key, digest), nil
}

func main() {
	_, priv, _ := ed25519.GenerateKey(nil)
	var s crypto.Signer = &keepingSigner{key: priv} // ERROR type "keepingSigner does not implement crypto.Signer (method Sign has signature func(io.Reader, view[uint8], ref[crypto.SignerOpts]) ([]uint8, error), want func(ref[io.Reader]"
	s.Sign(nil, []byte("m"), crypto.Hash(0))
}
