package main

// crypto/hpke and its AEADs (M76 T6, docs/design/0077-public-key-crypto.md
// decision 7 and 0062 decision 3): an AEAD's Seal takes dst owned, so a
// message cannot be sealed into its own buffer; the HPKE constructors over
// ecdh and mlkem keys take the private key (Go keeps a reference to it),
// so the key is not used after it is moved.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/mlkem"
	"fmt"
)

func sealInPlace(g cipher.AEAD, nonce, msg []byte) []byte {
	return g.Seal(msg, nonce, msg, nil) // ERROR borrow "cannot move out of msg because it is borrowed"
}

func keyAfterMove() {
	k, _ := ecdh.X25519().GenerateKey(nil)
	priv, _ := hpke.NewDHKEMPrivateKey(k)
	fmt.Println(priv.KEM().ID(), len(k.Bytes())) // ERROR move "k is used after it was moved"
}

func decapsulatorAfterMove() {
	dk, _ := mlkem.GenerateKey768()
	priv, _ := hpke.NewMLKEMPrivateKey(dk)
	fmt.Println(priv.KEM().ID(), len(dk.Bytes())) // ERROR move "dk is used after it was moved"
}

func main() {
	b, _ := aes.NewCipher(make([]byte, 16))
	g, _ := cipher.NewGCM(b)
	fmt.Println(len(sealInPlace(g, make([]byte, 12), []byte("message"))))
	keyAfterMove()
	decapsulatorAfterMove()
}
