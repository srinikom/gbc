// gocompat
package main

// A blank import links and initializes a package for its side effects
// (crypto/sha256 and crypto/md5 register their hashes with crypto), and
// a method value of a receiver that is not a variable owns a copy of it
// (docs/design/0066-translator-corpus-gaps-3.md decisions 4 and 5).

import (
	"crypto"
	_ "crypto/md5"
	_ "crypto/sha256"
	"fmt"
)

type level int

func (l level) String() string { return fmt.Sprintf("level-%d", int(l)) }

func pick(n int) level { return level(n * 2) }

func main() {
	fmt.Println(crypto.SHA256.Available(), crypto.MD5.Available(), crypto.SHA512.Available())
	h := crypto.SHA256.New()
	h.Write([]byte("abc"))
	fmt.Printf("%x\n", h.Sum(nil))

	f := crypto.MD5.New
	m := f()
	m.Write([]byte("a"))
	fmt.Printf("%x\n", m.Sum(nil))

	s := pick(3).String
	fmt.Println(s(), s())
	fmt.Println(crypto.SHA256.String())
}
