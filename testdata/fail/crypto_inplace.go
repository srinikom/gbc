package main

// Rejected in-place uses of crypto/cipher (docs/design/0062-crypto-primitives.md
// decision 3): dst is lent mutable and the input shared, so one buffer
// cannot be both; Seal and Open take dst owned, as append does.

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
)

func encryptInPlace(b cipher.Block, buf []byte) {
	b.Encrypt(buf, buf) // ERROR borrow "cannot borrow buf as shared because it is also borrowed as mutable"
}

func decryptInPlace(b cipher.Block, buf []byte) {
	b.Decrypt(buf[:16], buf[:16]) // ERROR borrow "cannot borrow buf as shared because it is also borrowed as mutable"
}

func streamInPlace(s cipher.Stream, buf []byte) {
	s.XORKeyStream(buf, buf) // ERROR borrow "cannot borrow buf as shared because it is also borrowed as mutable"
}

func blocksInPlace(m cipher.BlockMode, ct []byte) {
	m.CryptBlocks(ct, ct) // ERROR borrow "cannot borrow ct as shared because it is also borrowed as mutable"
}

func sealNonce(g cipher.AEAD, nonce, pt []byte) []byte {
	return g.Seal(nonce, nonce, pt, []byte{}) // ERROR borrow "cannot move out of nonce because it is borrowed"
}

func main() {
	b, _ := aes.NewCipher(make([]byte, 16))
	buf := make([]byte, 16)
	encryptInPlace(b, buf)
	fmt.Println(buf)
}
