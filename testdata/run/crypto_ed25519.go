// gocompat
package main

// Ed25519 (M76 T2, docs/design/0077-public-key-crypto.md decisions 6-7):
// keys from the internal source (nil) and from crypto/rand.Reader, both
// lent for the call; Sign and Verify; PrivateKey.Sign through a
// crypto.Signer, plain and Ed25519ph; a tampered signature.

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha512"
	"fmt"
)

func main() {
	pub, priv, err := ed25519.GenerateKey(nil)
	fmt.Println(len(pub), len(priv), err)
	pub2, priv2, err := ed25519.GenerateKey(rand.Reader)
	fmt.Println(len(pub2), len(priv2), err)

	msg := []byte("hello, world")
	sig := ed25519.Sign(priv, msg)
	fmt.Println("signature:", len(sig), "bytes, valid:", ed25519.Verify(pub, msg, sig))
	fmt.Println("other key:", ed25519.Verify(pub2, msg, sig))

	var signer crypto.Signer = priv2
	sig2, err := signer.Sign(nil, msg, crypto.Hash(0))
	fmt.Println("Signer.Sign:", len(sig2), err, ed25519.Verify(pub2, msg, sig2))

	digest := sha512.Sum512(msg)
	sig3, err := signer.Sign(rand.Reader, digest[:], &ed25519.Options{Hash: crypto.SHA512})
	fmt.Println("Ed25519ph:", len(sig3), err)
	fmt.Println("verify ph:", ed25519.VerifyWithOptions(pub2, digest[:], sig3, &ed25519.Options{Hash: crypto.SHA512}))

	sig[0] ^= 1
	fmt.Println("tampered:", ed25519.Verify(pub, msg, sig))
	fmt.Println(ed25519.VerifyWithOptions(pub, msg, sig, &ed25519.Options{}))
}
