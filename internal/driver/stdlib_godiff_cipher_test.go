package driver_test

import "testing"

// TestStdDifferentialCiphers: crypto/aes, crypto/des, crypto/rc4 and the
// crypto/cipher modes (CBC, CTR, OFB, CFB, GCM, StreamReader and
// StreamWriter) against go run (M72 T4): FIPS 197 and FIPS 81 vectors,
// pseudo-random keys, IVs, nonces and inputs written in random chunks,
// a user-defined cipher.Block, tampered GCM messages, the key-size errors
// and the mode panics.
func TestStdDifferentialCiphers(t *testing.T) {
	src := `package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/rc4"
	"encoding/hex"
	"fmt"
	"io"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func (r *rng) bytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.next())
	}
	return b
}

// toy is a user-defined 16-byte cipher.Block: a keyed byte permutation
// and xor (not a cipher anyone should use).
type toy struct{ k [16]byte }

func (t *toy) BlockSize() int { return 16 }

func (t *toy) Encrypt(dst, src []byte) {
	var b [16]byte
	for i := 0; i < 16; i++ {
		b[(i*7+3)%16] = src[i] ^ t.k[i]
	}
	copy(dst, b[:])
}

func (t *toy) Decrypt(dst, src []byte) {
	var b [16]byte
	for i := 0; i < 16; i++ {
		b[i] = src[(i*7+3)%16] ^ t.k[i]
	}
	copy(dst, b[:])
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "panic:", r)
		}
	}()
	f()
}

func block(r *rng, i int) cipher.Block {
	switch i {
	case 0:
		b, _ := aes.NewCipher(r.bytes(16))
		return b
	case 1:
		b, _ := aes.NewCipher(r.bytes(24))
		return b
	case 2:
		b, _ := aes.NewCipher(r.bytes(32))
		return b
	case 3:
		b, _ := des.NewCipher(r.bytes(8))
		return b
	case 4:
		b, _ := des.NewTripleDESCipher(r.bytes(24))
		return b
	}
	t := &toy{}
	copy(t.k[:], r.bytes(16))
	return t
}

// blockFrom makes block i from seed again: a mode owns the Block it is
// given in GBC (moved in), so each mode gets its own.
func blockFrom(i int, seed uint64) cipher.Block {
	r := rng{seed}
	return block(&r, i)
}

// stream encrypts msg through s in random chunks.
func stream(r *rng, s cipher.Stream, msg []byte) []byte {
	out := make([]byte, len(msg))
	for i := 0; i < len(msg); {
		n := int(r.next() % 40)
		if i+n > len(msg) {
			n = len(msg) - i
		}
		s.XORKeyStream(out[i:i+n], msg[i:i+n])
		i += n
	}
	return out
}

func blocks(r *rng, m cipher.BlockMode, msg []byte) []byte {
	out := make([]byte, len(msg))
	bs := m.BlockSize()
	for i := 0; i < len(msg); {
		n := bs * int(r.next()%4)
		if i+n > len(msg) {
			n = len(msg) - i
		}
		m.CryptBlocks(out[i:i+n], msg[i:i+n])
		i += n
	}
	return out
}

func main() {
	// FIPS 197 appendix C.1
	key := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	pt := []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}
	a, err := aes.NewCipher(key)
	fmt.Println(a.BlockSize(), err)
	ct := make([]byte, 16)
	a.Encrypt(ct, pt)
	back := make([]byte, 16)
	a.Decrypt(back, ct)
	fmt.Printf("%x %x\n", ct, back)
	// FIPS 81 / NBS vector
	d, err := des.NewCipher([]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef})
	fmt.Println(d.BlockSize(), err)
	dc := make([]byte, 8)
	d.Encrypt(dc, []byte("Now is t"))
	fmt.Printf("%x\n", dc)
	for _, n := range []int{0, 15, 17, 33} {
		_, err := aes.NewCipher(make([]byte, n))
		fmt.Println(err)
	}
	_, err = des.NewCipher(make([]byte, 7))
	fmt.Println(err)
	_, err = des.NewTripleDESCipher(make([]byte, 16))
	fmt.Println(err)
	_, err = rc4.NewCipher([]byte{})
	fmt.Println(err)
	_, err = rc4.NewCipher(make([]byte, 257))
	fmt.Println(err)
	// RC4 test vector (Key, Plaintext)
	rc, _ := rc4.NewCipher([]byte("Key"))
	rout := make([]byte, 9)
	rc.XORKeyStream(rout, []byte("Plaintext"))
	fmt.Printf("%x\n", rout)

	// SP 800-38A F.2.1 (CBC-AES128) and F.5.1 (CTR-AES128), first block
	k38, _ := hex.DecodeString("2b7e151628aed2a6abf7158809cf4f3c")
	p38, _ := hex.DecodeString("6bc1bee22e409f96e93d7e117393172a")
	iv38, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	ctr38, _ := hex.DecodeString("f0f1f2f3f4f5f6f7f8f9fafbfcfdfeff")
	a38, _ := aes.NewCipher(k38)
	o38 := make([]byte, 16)
	cipher.NewCBCEncrypter(a38, iv38).CryptBlocks(o38, p38)
	fmt.Printf("sp800-38a cbc %x\n", o38)
	a38, _ = aes.NewCipher(k38)
	cipher.NewCTR(a38, ctr38).XORKeyStream(o38, p38)
	fmt.Printf("sp800-38a ctr %x\n", o38)
	// GCM spec test case 2 (zero key, nonce and plaintext)
	ag, _ := aes.NewCipher(make([]byte, 16))
	gz, _ := cipher.NewGCM(ag)
	fmt.Printf("gcm tc2 %x\n", gz.Seal([]byte{}, make([]byte, 12), make([]byte, 16), []byte{}))

	r := rng{88172645463325252}
	for i := 0; i < 6; i++ {
		for n := 0; n < 12; n++ {
			seed := r.next()
			bs := blockFrom(i, seed).BlockSize()
			iv := r.bytes(bs)
			msg := r.bytes(bs * int(r.next()%20))
			c1 := blocks(&r, cipher.NewCBCEncrypter(blockFrom(i, seed), iv), msg)
			p1 := blocks(&r, cipher.NewCBCDecrypter(blockFrom(i, seed), iv), c1)
			fmt.Printf("%d %d cbc %x %v\n", i, n, c1, bytes.Equal(p1, msg))
			msg = r.bytes(int(r.next() % 300))
			c2 := stream(&r, cipher.NewCTR(blockFrom(i, seed), iv), msg)
			p2 := stream(&r, cipher.NewCTR(blockFrom(i, seed), iv), c2)
			fmt.Printf("ctr %x %v\n", c2, bytes.Equal(p2, msg))
			c3 := stream(&r, cipher.NewOFB(blockFrom(i, seed), iv), msg)
			p3 := stream(&r, cipher.NewOFB(blockFrom(i, seed), iv), c3)
			fmt.Printf("ofb %x %v\n", c3, bytes.Equal(p3, msg))
			c4 := stream(&r, cipher.NewCFBEncrypter(blockFrom(i, seed), iv), msg)
			p4 := stream(&r, cipher.NewCFBDecrypter(blockFrom(i, seed), iv), c4)
			fmt.Printf("cfb %x %v\n", c4, bytes.Equal(p4, msg))
			// GCM
			nsz := 12
			if n%3 == 1 {
				nsz = 1 + int(r.next()%32)
			}
			tsz := 16
			if n%4 == 2 {
				tsz = 12 + int(r.next()%5)
			}
			var g cipher.AEAD
			switch {
			case nsz != 12:
				g, err = cipher.NewGCMWithNonceSize(blockFrom(i, seed), nsz)
			case tsz != 16:
				g, err = cipher.NewGCMWithTagSize(blockFrom(i, seed), tsz)
			default:
				g, err = cipher.NewGCM(blockFrom(i, seed))
			}
			if err != nil {
				fmt.Println("gcm", err)
				continue
			}
			nonce := r.bytes(g.NonceSize())
			ad := r.bytes(int(r.next() % 40))
			sealed := g.Seal([]byte("prefix"), nonce, msg, ad)
			fmt.Printf("gcm %d %d %x\n", g.NonceSize(), g.Overhead(), sealed)
			opened, err := g.Open([]byte("q"), nonce, sealed[6:], ad)
			fmt.Printf("open %v %v\n", bytes.Equal(opened[1:], msg), err)
			bad := append([]byte{}, sealed[6:]...)
			bad[int(r.next()%uint64(len(bad)))] ^= 1
			opened, err = g.Open([]byte{}, nonce, bad, ad)
			fmt.Println("tampered", len(opened), err)
			_, err = g.Open([]byte{}, nonce, bad[:g.Overhead()-1], ad)
			fmt.Println("short", err)
		}
	}
	// RC4 in random chunks, Reset
	for n := 0; n < 10; n++ {
		k := r.bytes(1 + int(r.next()%256))
		msg := r.bytes(int(r.next() % 500))
		c, _ := rc4.NewCipher(k)
		out := stream(&r, c, msg)
		c2, _ := rc4.NewCipher(k)
		back := stream(&r, c2, out)
		fmt.Printf("rc4 %x %v\n", out, bytes.Equal(back, msg))
		c.Reset()
	}
	// StreamReader and StreamWriter
	iv := r.bytes(16)
	msg := r.bytes(1000)
	w := cipher.StreamWriter{S: cipher.NewCTR(blockFrom(0, 7), iv), W: new(bytes.Buffer)}
	w.Write(msg[:300])
	w.Write(msg[300:])
	fmt.Println("close", w.Close())
	enc := append([]byte{}, w.W.(*bytes.Buffer).Bytes()...)
	fmt.Printf("writer %x\n", enc[990:])
	sr := cipher.StreamReader{S: cipher.NewCTR(blockFrom(0, 7), iv), R: bytes.NewBuffer(enc)}
	got, err := io.ReadAll(sr)
	fmt.Println("reader", bytes.Equal(got, msg), err)
	// Panics
	try("cbc iv", func() { cipher.NewCBCEncrypter(blockFrom(0, 7), make([]byte, 8)) })
	try("cbc blocks", func() { cipher.NewCBCEncrypter(blockFrom(0, 7), iv).CryptBlocks(make([]byte, 32), make([]byte, 17)) })
	try("cbc short", func() { cipher.NewCBCDecrypter(blockFrom(0, 7), iv).CryptBlocks(make([]byte, 16), make([]byte, 32)) })
	try("ctr iv", func() { cipher.NewCTR(blockFrom(0, 7), make([]byte, 15)) })
	try("ctr short", func() { cipher.NewCTR(blockFrom(0, 7), iv).XORKeyStream(make([]byte, 3), make([]byte, 4)) })
	try("ofb short", func() { cipher.NewOFB(blockFrom(0, 7), iv).XORKeyStream(make([]byte, 3), make([]byte, 4)) })
	try("cfb iv", func() { cipher.NewCFBEncrypter(blockFrom(0, 7), make([]byte, 4)) })
	g, _ := cipher.NewGCM(blockFrom(0, 7))
	try("gcm nonce", func() { g.Seal([]byte{}, make([]byte, 11), msg, []byte{}) })
	_, err = cipher.NewGCMWithTagSize(blockFrom(0, 7), 11)
	fmt.Println(err)
	_, err = cipher.NewGCMWithNonceSize(blockFrom(0, 7), 0)
	fmt.Println(err)
	db, _ := des.NewCipher(make([]byte, 8))
	_, err = cipher.NewGCM(blockFrom(3, 7))
	fmt.Println(err)
	try("aes short", func() { blockFrom(0, 7).Encrypt(make([]byte, 15), make([]byte, 16)) })
	try("des short", func() { db.Encrypt(make([]byte, 8), make([]byte, 7)) })
}
`
	goDiffRun(t, src)
}
