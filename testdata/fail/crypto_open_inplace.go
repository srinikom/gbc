package main

// Open's dst is owned, as append's first argument (docs/design/0062-crypto-primitives.md
// decision 3): Go's in-place idiom ct[:0] is a sub-slice, a borrow of ct.
// (Its own fixture: this rejection comes before the borrow check of
// crypto_inplace.go.)

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
)

func openInPlace(g cipher.AEAD, nonce, ct []byte) ([]byte, error) {
	return g.Open(ct[:0], nonce, ct, []byte{}) // ERROR type "a sub-slice borrows its slice in GBC"
}

func main() {
	b, _ := aes.NewCipher(make([]byte, 16))
	g, _ := cipher.NewGCM(b)
	fmt.Println(openInPlace(g, make([]byte, 12), make([]byte, 32)))
}
