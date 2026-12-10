// gocompat
package main

// ECDH key agreement (M76 T4, docs/design/0077-public-key-crypto.md
// decision 7): X25519 and P-256 between two parties whose public keys
// travel as bytes (Bytes, then NewPublicKey on the other side); the
// private keys round-tripped through Bytes and NewPrivateKey; the
// curves' names; a mismatched curve and a low-order X25519 point.
// PublicKey() is a shared borrow of its key (//gbc:result ref
// borrows(k)), so a key agrees with itself (k.ECDH(k.PublicKey())) and
// *PrivateKey is a KeyExchanger.

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"fmt"
)

func agree(curve ecdh.Curve) {
	alice, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	bob, err := curve.GenerateKey(nil)
	if err != nil {
		panic(err)
	}

	// the public keys travel as bytes
	aliceWire := alice.PublicKey().Bytes()
	bobWire := bob.PublicKey().Bytes()
	alicePub, err := curve.NewPublicKey(aliceWire)
	if err != nil {
		panic(err)
	}
	bobPub, err := curve.NewPublicKey(bobWire)
	if err != nil {
		panic(err)
	}

	s1, err := alice.ECDH(bobPub)
	if err != nil {
		panic(err)
	}
	s2, err := bob.ECDH(alicePub)
	if err != nil {
		panic(err)
	}
	fmt.Println(curve, "public key", len(aliceWire), "bytes, secret", len(s1), "bytes, agree:", bytes.Equal(s1, s2))

	// the private key round-tripped through its bytes
	again, err := curve.NewPrivateKey(alice.Bytes())
	if err != nil {
		panic(err)
	}
	s3, _ := again.ECDH(bobPub)
	same := alicePub.Equal(alice.PublicKey()) // the borrow of alice ends here
	fmt.Println(curve, "round trip:", again.Equal(alice), bytes.Equal(s1, s3), same)

	// a key agreement with oneself, directly and through KeyExchanger
	own, err := alice.ECDH(alice.PublicKey())
	if err != nil {
		panic(err)
	}
	var kx ecdh.KeyExchanger = again
	viaKX, err := selfAgree(kx)
	fmt.Println(curve, "self:", len(own), bytes.Equal(own, viaKX), err, kx.Curve(), len(kx.PublicKey().Bytes()))
}

func selfAgree(kx ecdh.KeyExchanger) ([]byte, error) {
	return kx.ECDH(kx.PublicKey())
}

func main() {
	agree(ecdh.X25519())
	agree(ecdh.P256())

	x, _ := ecdh.X25519().GenerateKey(rand.Reader)
	p, _ := ecdh.P256().GenerateKey(rand.Reader)
	_, err := p.ECDH(x.PublicKey())
	fmt.Println("mismatched:", err)

	low, _ := ecdh.X25519().NewPublicKey(make([]byte, 32))
	secret, err := x.ECDH(low)
	fmt.Println("low order:", secret == nil, err)
	fmt.Println("names:", ecdh.X25519(), ecdh.P256(), ecdh.P384(), ecdh.P521(), x.Curve(), low.Curve())
}
