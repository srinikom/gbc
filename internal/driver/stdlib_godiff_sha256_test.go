package driver_test

import "testing"

// TestStdDifferentialSHA256: crypto/sha256 (M41 T5) on the FIPS 180
// test vectors and pseudo-random inputs of every length up to 300,
// written in pseudo-random chunks, summed midway (Sum does not change
// the state), reset and reused; SHA-224 too; and the hash as an
// io.Writer for fmt.Fprintf and io.Copy.
func TestStdDifferentialSHA256(t *testing.T) {
	src := `package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"strings"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

var vectors = []string{"", "a", "abc", "message digest", "abcdefghijklmnopqrstuvwxyz",
	"abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq",
	"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789",
	"sha256 this string"}

func feed(h hash.Hash, data []byte, r *rng) {
	for len(data) > 0 {
		n := int(r.next()%70) + 1
		if n > len(data) {
			n = len(data)
		}
		h.Write(data[:n])
		data = data[n:]
		if r.next()%5 == 0 {
			fmt.Printf("  mid %x\n", h.Sum(nil))
		}
	}
}

func main() {
	for _, v := range vectors {
		fmt.Printf("%x %x\n", sha256.Sum256([]byte(v)), sha256.Sum224([]byte(v)))
	}
	fmt.Printf("%x\n", sha256.Sum256([]byte(strings.Repeat("a", 1000000))))
	r := rng{88172645463325252}
	h := sha256.New()
	h2 := sha256.New224()
	fmt.Println(h.Size(), h.BlockSize(), h2.Size(), h2.BlockSize(), sha256.Size, sha256.Size224, sha256.BlockSize)
	for n := 0; n <= 300; n++ {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(r.next())
		}
		h.Reset()
		feed(h, data, &r)
		h2.Reset()
		feed(h2, data, &r)
		fmt.Printf("%d %x %x %x\n", n, h.Sum([]byte("prefix")), h2.Sum(nil), sha256.Sum256(data))
	}
	h.Reset()
	fmt.Fprintf(h, "%d bottles", 99)
	fmt.Printf("%x\n", h.Sum(nil))
	h.Reset()
	k, err := io.Copy(h, bytes.NewReader(bytes.Repeat([]byte("xyz"), 5000)))
	fmt.Printf("%d %v %x\n", k, err, h.Sum(nil))
}
`
	goDiffRun(t, src)
}
