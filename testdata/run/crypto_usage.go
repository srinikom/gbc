// gocompat
package main

// Everyday crypto (M72 T6): hash a stream through io.Copy and a
// read loop over a bufio.Reader, sign and verify messages with HMAC-SHA256 (hmac.Equal),
// derive a key with HKDF and round-trip a record through AES-GCM with
// additional data, rejecting a tampered one.

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"strings"
)

func digestStream(text string) (string, string, int64) {
	a := sha256.New()
	n, err := io.Copy(a, strings.NewReader(text))
	if err != nil {
		panic(err)
	}
	b := md5.New()
	r := bufio.NewReaderSize(strings.NewReader(text), 100)
	buf := make([]byte, 37)
	for {
		k, err := r.Read(buf)
		b.Write(buf[:k])
		if err == io.EOF {
			break
		}
		if err != nil {
			panic(err)
		}
	}
	return hex.EncodeToString(a.Sum(nil)), hex.EncodeToString(b.Sum(nil)), n
}

func sign(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

func verify(key []byte, msg string, mac []byte) bool {
	return hmac.Equal(sign(key, msg), mac)
}

func newSHA256() hash.Hash { return sha256.New() }

func main() {
	text := strings.Repeat("all work and no play makes jack a dull boy\n", 1000)
	s256, m5, n := digestStream(text)
	fmt.Println("stream", n, s256)
	fmt.Println("md5", m5)
	fmt.Printf("sha1 %x\n", sha1.Sum([]byte(text)))

	key := []byte("server secret")
	mac := sign(key, "user=alice;role=admin")
	fmt.Println("mac", hex.EncodeToString(mac))
	fmt.Println("verify", verify(key, "user=alice;role=admin", mac))
	fmt.Println("forged", verify(key, "user=alice;role=root", mac))
	short := mac[:16]
	fmt.Println("truncated", hmac.Equal(mac, short))

	aesKey, err := hkdf.Key(newSHA256, []byte("master key material"), []byte("salt"), "record encryption", 32)
	if err != nil {
		panic(err)
	}
	fmt.Println("hkdf", hex.EncodeToString(aesKey))
	block, err := aes.NewCipher(aesKey)
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	nonce := []byte("unique nonce")
	record := []byte("balance=1024")
	header := []byte("record 7")
	sealed := g.Seal([]byte{}, nonce, record, header)
	fmt.Println("sealed", hex.EncodeToString(sealed))
	opened, err := g.Open([]byte{}, nonce, sealed, header)
	fmt.Println("opened", string(opened), err)
	_, err = g.Open([]byte{}, nonce, sealed, []byte("record 8"))
	fmt.Println("wrong header", err)
	sealed[0] ^= 1
	_, err = g.Open([]byte{}, nonce, sealed, header)
	fmt.Println("tampered", err)
}
