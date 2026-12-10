// Command pubkey measures the public-key operations of M76 T7: Ed25519
// sign and verify, X25519 and P-256 key agreement (and P-256 key
// derivation from a private key), ML-KEM-768 key generation from a
// seed, encapsulation and decapsulation. Build it with `gbc build
// -release` and `go build` (also `-tags purego`, Go's portable code,
// which GBC lowers) and compare (docs/performance.md); the checksums
// printed first must match except for ML-KEM encapsulation's, which is
// randomized.
package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/mlkem"
	"crypto/sha256"
	"fmt"
	"os"
	"time"
)

func report(name string, n int, start time.Time) {
	us := float64(time.Since(start).Microseconds()) / float64(n)
	fmt.Fprintf(os.Stderr, "%-24s %10.1f µs/op\n", name, us)
}

func main() {
	n := 200
	msg := bytes.Repeat([]byte("message "), 16)
	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{1}, 32))
	pub := ed25519.PublicKey(bytes.Clone(priv[32:]))
	h := sha256.New()

	start := time.Now()
	var sig []byte
	for i := 0; i < n; i++ {
		sig = ed25519.Sign(priv, msg)
	}
	report("Ed25519 sign", n, start)
	h.Write(sig)
	start = time.Now()
	ok := true
	for i := 0; i < n; i++ {
		ok = ok && ed25519.Verify(pub, msg, sig)
	}
	report("Ed25519 verify", n, start)
	fmt.Println("ed25519", ok)

	for _, c := range []ecdh.Curve{ecdh.X25519(), ecdh.P256()} {
		size := 32
		a, err := c.NewPrivateKey(bytes.Repeat([]byte{3}, size))
		if err != nil {
			panic(err)
		}
		start = time.Now()
		var b *ecdh.PrivateKey
		for i := 0; i < n; i++ {
			b, err = c.NewPrivateKey(bytes.Repeat([]byte{byte(4 + i%2)}, size))
			if err != nil {
				panic(err)
			}
		}
		report(fmt.Sprint(c, " new key"), n, start)
		peer, err := c.NewPublicKey(b.PublicKey().Bytes())
		if err != nil {
			panic(err)
		}
		start = time.Now()
		var s []byte
		for i := 0; i < n; i++ {
			s, err = a.ECDH(peer)
			if err != nil {
				panic(err)
			}
		}
		report(fmt.Sprint(c, " ECDH"), n, start)
		h.Write(s)
	}

	seed := bytes.Repeat([]byte{5}, mlkem.SeedSize)
	start = time.Now()
	var dk *mlkem.DecapsulationKey768
	for i := 0; i < n; i++ {
		k, err := mlkem.NewDecapsulationKey768(seed)
		if err != nil {
			panic(err)
		}
		dk = k
	}
	report("ML-KEM-768 key from seed", n, start)
	ek := dk.EncapsulationKey()
	start = time.Now()
	var ct []byte
	for i := 0; i < n; i++ {
		_, ct = ek.Encapsulate()
	}
	report("ML-KEM-768 encapsulate", n, start)
	start = time.Now()
	var key []byte
	for i := 0; i < n; i++ {
		k, err := dk.Decapsulate(ct)
		if err != nil {
			panic(err)
		}
		key = k
	}
	report("ML-KEM-768 decapsulate", n, start)
	fmt.Println("mlkem", len(key))
	fmt.Printf("checksum %x\n", h.Sum(nil))
}
