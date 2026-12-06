// gocompat
package main

// Random tokens from crypto/rand (M72 T5, docs/design/0062-crypto-primitives.md
// decision 5: getrandom(2) through syscall(2)): Text, Read into a key,
// a hex session id, Reader through io.ReadFull, a random-nonce AES-GCM
// round trip. The output shows only what does not depend on the bytes.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

func token() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func main() {
	t := rand.Text()
	fmt.Println("text", len(t), strings.Trim(t, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == "")
	a, b := token(), token()
	fmt.Println("tokens", len(a), len(b), a != b)

	key := make([]byte, 32)
	n, err := io.ReadFull(rand.Reader, key)
	fmt.Println("key", n, err, !bytes.Equal(key, make([]byte, 32)))
	sum := sha256.Sum256(key)
	fmt.Println("digest", len(sum))

	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	msg := []byte("the eagle lands at noon")
	sealed := g.Seal(nil, []byte{}, msg, []byte("v1"))
	fmt.Println("sealed", len(sealed) == len(msg)+g.Overhead())
	opened, err := g.Open(nil, []byte{}, sealed, []byte("v1"))
	fmt.Println("opened", string(opened), err)
}
