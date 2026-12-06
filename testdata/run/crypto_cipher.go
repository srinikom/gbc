// gocompat
package main

// The accepted forms of crypto/cipher (M72, docs/design/0062-crypto-primitives.md
// decision 3): output into a second buffer, Seal appending to a fresh dst
// (nonce || ciphertext), Open into nil; one Block per mode, as a mode
// owns the Block it is given.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/rc4"
	"crypto/sha256"
	"fmt"
)

func newBlock(key []byte) cipher.Block {
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	return b
}

func main() {
	key := sha256.Sum256([]byte("gbc"))
	iv := key[:16]
	pt := []byte("sixteen byte msg and then some more bytes to mak") // 48 bytes

	// Block: encrypt into a second buffer.
	b := newBlock(key[:])
	out := make([]byte, 16)
	b.Encrypt(out, pt[:16])
	back := make([]byte, 16)
	b.Decrypt(back, out)
	fmt.Printf("block %x %s\n", out, back)

	// BlockMode
	ct := make([]byte, len(pt))
	cipher.NewCBCEncrypter(newBlock(key[:]), iv).CryptBlocks(ct, pt)
	dec := make([]byte, len(ct))
	cipher.NewCBCDecrypter(newBlock(key[:]), iv).CryptBlocks(dec, ct)
	fmt.Printf("cbc %x %v\n", ct, bytes.Equal(dec, pt))

	// Stream
	s := cipher.NewCTR(newBlock(key[:]), iv)
	ks := make([]byte, len(pt))
	s.XORKeyStream(ks[:10], pt[:10])
	s.XORKeyStream(ks[10:], pt[10:])
	fmt.Printf("ctr %x\n", ks)

	// AEAD: nonce || ciphertext, Go's idiom
	g, err := cipher.NewGCM(newBlock(key[:]))
	if err != nil {
		panic(err)
	}
	nonce := key[20:32]
	ad := []byte("header")
	sealed := g.Seal(bytes.Clone(nonce), nonce, pt, ad)
	fmt.Printf("gcm %d %x\n", len(sealed), sealed[len(sealed)-16:])
	opened, err := g.Open(nil, sealed[:12], sealed[12:], ad)
	fmt.Println(string(opened), err)
	sealed[20] ^= 1
	opened, err = g.Open(nil, sealed[:12], sealed[12:], ad)
	fmt.Println(len(opened), err)

	// DES, 3DES, RC4
	d, _ := des.NewTripleDESCipher(key[:24])
	dout := make([]byte, 8)
	d.Encrypt(dout, pt[:8])
	fmt.Printf("3des %x\n", dout)
	r, _ := rc4.NewCipher(key[:])
	rout := make([]byte, 12)
	r.XORKeyStream(rout, pt[:12])
	fmt.Printf("rc4 %x\n", rout)
}
