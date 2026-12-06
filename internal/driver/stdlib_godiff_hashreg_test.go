package driver_test

import "testing"

// TestStdDifferentialHashRegistry: crypto.Hash.Available and New for every
// hash constant (M72 T7, docs/design/0062-crypto-primitives.md decision
// 6), with no hash package imported (nothing registered: New panics with
// Go's message) and with some imported (those registered at init, the
// others not), registered from main and used through method values and
// function literals, against Go.
func TestStdDifferentialHashRegistry(t *testing.T) {
	t.Run("none", func(t *testing.T) {
		goDiffRun(t, `package main

import (
	"crypto"
	"fmt"
)

func tryNew(h crypto.Hash) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	h.New()
	return "no panic"
}

func main() {
	for h := crypto.Hash(0); h <= crypto.BLAKE2b_512+1; h++ {
		fmt.Println(int(h), h.Available(), tryNew(h))
	}
}
`)
	})
	t.Run("some", func(t *testing.T) {
		goDiffRun(t, `package main

import (
	"crypto"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"fmt"
	"hash"
)

func tryNew(h crypto.Hash) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	x := h.New()
	x.Write([]byte("abc"))
	return fmt.Sprintf("%x", x.Sum(nil))
}

func main() {
	fmt.Println(md5.Size, sha256.Size, sha512.Size, sha3.New256().Size())
	for h := crypto.Hash(0); h <= crypto.BLAKE2b_512+1; h++ {
		fmt.Println(int(h), h, h.Available(), tryNew(h))
	}
	// New gives independent hashes
	a, b := crypto.SHA256.New(), crypto.SHA256.New()
	a.Write([]byte("one"))
	b.Write([]byte("two"))
	fmt.Printf("%x %x\n", a.Sum(nil), b.Sum(nil))
	c := crypto.SHA512_256.New()
	c.Write([]byte("x"))
	c.Reset()
	fmt.Printf("%x %d %d\n", c.Sum(nil), c.Size(), c.BlockSize())
	// a registered hash as HMAC's constructor
	m := hmac.New(func() hash.Hash { return crypto.SHA3_256.New() }, []byte("key"))
	m.Write([]byte("message"))
	fmt.Printf("%x\n", m.Sum(nil))
	// registered after main starts, and a method value as a constructor
	crypto.RegisterHash(crypto.RIPEMD160, sha256.New)
	fmt.Println(crypto.RIPEMD160.Available(), tryNew(crypto.RIPEMD160))
	md5Hash := crypto.MD5
	newMD5 := md5Hash.New
	d := newMD5()
	d.Write([]byte("abc"))
	fmt.Printf("%x\n", d.Sum(nil))
}
`)
	})
}
