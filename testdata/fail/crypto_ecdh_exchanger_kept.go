package main

// KeyExchanger.PublicKey's result is a shared borrow of the exchanger
// (//gbc:result ref, M76, docs/design/0077-public-key-crypto.md decision
// 7), as PrivateKey.PublicKey's is of the key: it cannot outlive the
// exchanger, and the exchanger cannot be moved while it is held.

import (
	"crypto/ecdh"
	"fmt"
)

type ring struct{ keys []ecdh.KeyExchanger }

func main() {
	priv, _ := ecdh.X25519().GenerateKey(nil)
	var kx ecdh.KeyExchanger = priv
	pub := kx.PublicKey()
	r := ring{keys: []ecdh.KeyExchanger{kx}} // ERROR borrow "cannot move out of kx because it is borrowed"
	fmt.Println(len(pub.Bytes()), len(r.keys))

	other, _ := ecdh.P256().GenerateKey(nil)
	held := other.PublicKey()
	if true {
		k2, _ := ecdh.X25519().GenerateKey(nil)
		var kx2 ecdh.KeyExchanger = k2
		held = kx2.PublicKey() // ERROR lifetime "kx2 does not live long enough"
	}
	fmt.Println(len(held.Bytes()))
}
