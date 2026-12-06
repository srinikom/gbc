package driver_test

import "testing"

// TestStdDifferentialCryptoRand: crypto/rand (M72 T5) through Read, Reader
// (directly, through io.ReadFull and from goroutines) and Text. The
// program prints only what does not depend on the random bytes: lengths,
// errors, two reads differing; cipher.NewGCMWithRandomNonce over it, no all-zero output, every byte value
// appearing in 64 KiB, Text's length and alphabet.
func TestStdDifferentialCryptoRand(t *testing.T) {
	src := `package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/rand"
	"fmt"
	"io"
	"strings"
	"sync"
)

func main() {
	for _, n := range []int{0, 1, 31, 32, 33, 4096, 1 << 20} {
		a := make([]byte, n)
		k1, err1 := rand.Read(a)
		b := make([]byte, n)
		k2, err2 := io.ReadFull(rand.Reader, b)
		c := make([]byte, n)
		k3, err3 := rand.Reader.Read(c)
		differ := n < 31 || (!bytes.Equal(a, b) && !bytes.Equal(b, c))
		nonzero := n < 31 || !bytes.Equal(a, make([]byte, n))
		fmt.Println(n, k1, err1, k2, err2, k3, err3, differ, nonzero)
	}
	t1, t2 := rand.Text(), rand.Text()
	ok := len(t1) == 26 && len(t2) == 26 && t1 != t2
	for _, r := range t1 + t2 {
		if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", r) {
			ok = false
		}
	}
	fmt.Println("text", ok)
	buf := make([]byte, 1<<16)
	rand.Read(buf)
	var seen [256]bool
	for _, x := range buf {
		seen[x] = true
	}
	all := true
	for _, s := range seen {
		all = all && s
	}
	fmt.Println("every byte value", all)
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := make([]byte, 1000)
			for i := 0; i < 50; i++ {
				n, _ := rand.Reader.Read(p)
				mu.Lock()
				total += n
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	fmt.Println("concurrent", total)

	// cipher.NewGCMWithRandomNonce: the nonce comes from crypto/rand
	key := make([]byte, 32)
	rand.Read(key)
	b, _ := aes.NewCipher(key)
	g, err := cipher.NewGCMWithRandomNonce(b)
	fmt.Println(g.NonceSize(), g.Overhead(), err)
	msg := []byte("attack at dawn")
	s1 := g.Seal([]byte{}, []byte{}, msg, []byte("ad"))
	s2 := g.Seal([]byte("x"), []byte{}, msg, []byte("ad"))
	fmt.Println(len(s1), len(s2), !bytes.Equal(s1, s2[1:]))
	p1, err1 := g.Open([]byte{}, []byte{}, s1, []byte("ad"))
	p2, err2 := g.Open([]byte("y"), []byte{}, s2[1:], []byte("ad"))
	fmt.Println(string(p1), err1, string(p2), err2)
	_, err = g.Open([]byte{}, []byte{}, s1[:27], []byte("ad"))
	fmt.Println(err)
	s1[3] ^= 1
	_, err = g.Open([]byte{}, []byte{}, s1, []byte("ad"))
	fmt.Println(err)
	func() {
		defer func() { fmt.Println(recover()) }()
		g.Seal([]byte{}, make([]byte, 12), msg, []byte{})
	}()
	db, _ := des.NewCipher(key[:8])
	_, err = cipher.NewGCMWithRandomNonce(db)
	fmt.Println(err)
}
`
	goDiffRun(t, src)
}
