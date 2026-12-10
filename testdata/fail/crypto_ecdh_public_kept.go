package main

// ecdh.PrivateKey.PublicKey returns a borrow of the private key (M76,
// docs/design/0077-public-key-crypto.md decision 7): a public key kept
// after its private key is gone is rejected, with the advice to keep
// PublicKey().Bytes() (or NewPublicKey of them) instead.

import (
	"crypto/ecdh"
	"fmt"
)

func publicOf() *ecdh.PublicKey {
	priv, _ := ecdh.X25519().GenerateKey(nil)
	return priv.PublicKey() // ERROR type "ecdh.PrivateKey.PublicKey returns a borrow of the private key: keep PublicKey().Bytes(), or NewPublicKey of them, instead"
}

type peer struct {
	name string
	pub  *ecdh.PublicKey
}

func newPeer(name string) peer {
	priv, _ := ecdh.P256().GenerateKey(nil)
	return peer{name: name, pub: priv.PublicKey()} // ERROR type "ecdh.PrivateKey.PublicKey returns a borrow of the private key"
}

func main() {
	fmt.Println(len(publicOf().Bytes()))
	fmt.Println(newPeer("a").name)
}
