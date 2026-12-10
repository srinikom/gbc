// gocompat
package main

// An ML-KEM-768 key exchange (M76 T5, docs/design/0077-public-key-crypto.md):
// the receiver generates a decapsulation key and publishes the
// encapsulation key's bytes, the sender parses them and encapsulates,
// and the receiver decapsulates the ciphertext to the same shared key.

import (
	"bytes"
	"crypto/mlkem"
	"fmt"
)

func main() {
	dk, err := mlkem.GenerateKey768()
	if err != nil {
		panic(err)
	}
	ekBytes := dk.EncapsulationKey().Bytes()
	fmt.Println("encapsulation key:", len(ekBytes), "bytes")
	fmt.Println("seed:", len(dk.Bytes()), "bytes")

	ek, err := mlkem.NewEncapsulationKey768(ekBytes)
	if err != nil {
		panic(err)
	}
	sharedKey, ciphertext := ek.Encapsulate()
	fmt.Println("ciphertext:", len(ciphertext), "bytes")
	fmt.Println("shared key:", len(sharedKey), "bytes")

	got, err := dk.Decapsulate(ciphertext)
	if err != nil {
		panic(err)
	}
	fmt.Println("same shared key:", bytes.Equal(got, sharedKey))

	// The seed recreates the same key.
	dk2, err := mlkem.NewDecapsulationKey768(dk.Bytes())
	if err != nil {
		panic(err)
	}
	got2, err := dk2.Decapsulate(ciphertext)
	fmt.Println("from seed:", bytes.Equal(got2, sharedKey), err)

	// A short ciphertext is an error.
	_, err = dk.Decapsulate(ciphertext[:10])
	fmt.Println(err)
}
