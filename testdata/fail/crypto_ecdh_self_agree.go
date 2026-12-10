package main

// ecdh.PrivateKey.PublicKey's result is a mutable borrow of the key (M76,
// docs/design/0077-public-key-crypto.md decision 7: the pointer result of
// an exported method), so the key cannot be used otherwise while the
// public key is held: k.ECDH(k.PublicKey()) is rejected (Go accepts it;
// a key agreement with oneself is NewPublicKey(k.PublicKey().Bytes())).

import (
	"crypto/ecdh"
	"fmt"
)

func main() {
	priv, _ := ecdh.X25519().GenerateKey(nil)
	secret, err := priv.ECDH(priv.PublicKey()) // ERROR borrow "cannot borrow *priv as shared because it is also borrowed as mutable"
	fmt.Println(len(secret), err)
}
