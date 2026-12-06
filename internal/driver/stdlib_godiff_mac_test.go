package driver_test

import "testing"

// TestStdDifferentialMACs: crypto/hmac, crypto/hkdf and crypto/pbkdf2
// (M72 T3) on RFC 4231, 5869 and 6070 inputs and pseudo-random keys,
// salts, infos and lengths over md5, sha1, sha256, sha512, sha3 and a
// user-defined hash.Hash; Equal, Reset, Clone, the key-length errors.
func TestStdDifferentialMACs(t *testing.T) {
	src := `package main

import (
	"bytes"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"fmt"
	"hash"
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

// upper is a user-defined hash.Hash: SHA-256 of the data with the low
// four bits of each byte cleared, over a library hash it owns.
type upper struct{ h hash.Hash }

func newUpper() hash.Hash { return &upper{h: sha256.New()} }

func (u *upper) Write(p []byte) (int, error) {
	q := make([]byte, len(p))
	for i, b := range p {
		q[i] = b &^ 0x0f
	}
	return u.h.Write(q)
}

func (u *upper) Sum(b []byte) []byte { return u.h.Sum(b) }
func (u *upper) Reset()              { u.h.Reset() }
func (u *upper) Size() int           { return u.h.Size() }
func (u *upper) BlockSize() int      { return u.h.BlockSize() }

// newSHA3 adapts sha3.New256 (which returns *sha3.SHA3) to
// func() hash.Hash, as GBC's hkdf and pbkdf2 take (Go's are generic).
func newSHA3() hash.Hash { return sha3.New256() }

func mk(i int) func() hash.Hash {
	switch i {
	case 0:
		return md5.New
	case 1:
		return sha1.New
	case 2:
		return sha256.New
	case 3:
		return sha512.New
	case 4:
		return sha512.New384
	case 5:
		return newSHA3
	}
	return newUpper
}

func main() {
	// RFC 4231 test cases 2 and 6
	m := hmac.New(sha256.New, []byte("Jefe"))
	m.Write([]byte("what do ya want for nothing?"))
	fmt.Printf("%x\n", m.Sum(nil))
	m = hmac.New(sha512.New, bytes.Repeat([]byte{0xaa}, 131))
	m.Write([]byte("Test Using Larger Than Block-Size Key - Hash Key First"))
	fmt.Printf("%x\n", m.Sum(nil))
	// RFC 5869 test case 1
	ikm := bytes.Repeat([]byte{0x0b}, 22)
	salt := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	okm, err := hkdf.Key(sha256.New, ikm, salt, "\xf0\xf1\xf2\xf3\xf4\xf5\xf6\xf7\xf8\xf9", 42)
	fmt.Printf("%x %v\n", okm, err)
	// RFC 6070
	for _, it := range []int{1, 2, 4096} {
		k, err := pbkdf2.Key(sha1.New, "password", []byte("salt"), it, 20)
		fmt.Printf("%x %v\n", k, err)
	}
	k, err := pbkdf2.Key(sha1.New, "passwordPASSWORDpassword", []byte("saltSALTsaltSALTsaltSALTsaltSALTsalt"), 4096, 25)
	fmt.Printf("%x %v\n", k, err)
	r := rng{88172645463325252}
	for i := 0; i < 7; i++ {
		h := mk(i)
		for n := 0; n < 40; n++ {
			key := r.bytes(int(r.next() % 200))
			msg := r.bytes(int(r.next() % 300))
			mac := hmac.New(h, key)
			fmt.Print(i, n, mac.Size(), mac.BlockSize())
			mac.Write(msg[:len(msg)/2])
			if n%3 == 0 {
				fmt.Printf(" mid %x", mac.Sum([]byte("p")))
			}
			// Go's HMAC over SHA-3 is not a hash.Cloner (it unwraps the
			// hash to an internal digest); GBC's is (docs/limitations.md).
			if n%4 == 1 && i != 5 {
				c, err := mac.(hash.Cloner).Clone()
				if err != nil {
					fmt.Print(" clone ", err)
				} else {
					c.Write([]byte("x"))
					fmt.Printf(" clone %x", c.Sum(nil))
				}
			}
			mac.Write(msg[len(msg)/2:])
			sum := mac.Sum(nil)
			mac.Reset()
			mac.Write(msg)
			again := mac.Sum(nil)
			fmt.Printf(" %x %v %v", sum, hmac.Equal(sum, again), hmac.Equal(sum, again[1:]))
			s := r.bytes(int(r.next() % 40))
			info := string(r.bytes(int(r.next() % 20)))
			ln := int(r.next() % 100)
			prk, err := hkdf.Extract(h, key, s)
			fmt.Printf(" %x %v", prk, err)
			out, err := hkdf.Expand(h, prk, info, ln)
			fmt.Printf(" %x %v", out, err)
			out, err = hkdf.Key(h, key, s, info, ln)
			fmt.Printf(" %x %v", out, err)
			out, err = pbkdf2.Key(h, string(key), s, int(r.next()%5)+1, ln+1)
			fmt.Printf(" %x %v\n", out, err)
		}
	}
	_, err = hkdf.Expand(sha256.New, make([]byte, 32), "", 255*32+1)
	fmt.Println(err)
	_, err = hkdf.Key(md5.New, []byte("k"), []byte{}, "", 255*16+1)
	fmt.Println(err)
	_, err = pbkdf2.Key(sha256.New, "p", []byte("s"), 1, 0)
	fmt.Println(err)
	prk, err := hkdf.Extract(sha256.New, []byte("secret"), []byte{})
	fmt.Printf("%x %v\n", prk, err)
}
`
	goDiffRun(t, src)
}
