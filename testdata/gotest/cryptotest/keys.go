// Package keys generates keys from the crypto packages' implicit random
// sources (testing/cryptotest fixture, M76 T7).
package keys

import (
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/mlkem"
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// Keys generates an Ed25519, an X25519, a P-256 and an ML-KEM-768 key
// and reads crypto/rand, and returns their public parts' first bytes.
func Keys() string {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		return err.Error()
	}
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return err.Error()
	}
	p, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return err.Error()
	}
	dk, err := mlkem.GenerateKey768()
	if err != nil {
		return err.Error()
	}
	buf := make([]byte, 8)
	rand.Read(buf)
	more := make([]byte, 4)
	if _, err := rand.Reader.Read(more); err != nil {
		return err.Error()
	}
	return fmt.Sprintf("ed25519 %s x25519 %s p256 %s mlkem %s read %s %s",
		hex.EncodeToString(pub[:6]), hex.EncodeToString(x.PublicKey().Bytes()[:6]),
		hex.EncodeToString(p.PublicKey().Bytes()[:6]), hex.EncodeToString(dk.EncapsulationKey().Bytes()[:6]),
		hex.EncodeToString(buf), hex.EncodeToString(more))
}
