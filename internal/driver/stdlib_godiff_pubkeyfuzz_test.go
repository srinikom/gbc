package driver_test

import (
	"encoding/hex"
	"testing"
)

// Fuzz targets for the public-key packages (M76 T7): one program, built
// by gbc and by go, answers queries "KIND HEX" for Ed25519 signatures
// (e), X25519 (x), the NIST curves' ECDH (p), ML-KEM-768 decapsulation
// (k) and HPKE open (o); the two answers must be equal. Randomized
// operations (HPKE's sender) print only what does not depend on the
// randomness. Run each with
//
//	go test ./internal/driver -run '^$' -fuzz FuzzPubkeyEd25519 -fuzztime 60s -parallel 2
//
// (and FuzzPubkeyX25519, FuzzPubkeyNIST, FuzzPubkeyMLKEM, FuzzPubkeyHPKE).

const pubkeyProg = `package main

import (
	"bufio"
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hpke"
	"crypto/mlkem"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

// pad returns b's first n bytes, zero-padded to n.
func pad(b []byte, n int) []byte {
	out := make([]byte, n)
	copy(out, b)
	return out
}

// rest is b after its first n bytes.
//
//gbc:result borrows(b)
func rest(b []byte, n int) []byte {
	return b[min(n, len(b)):]
}

// signatures: a key from the first 32 bytes signs the rest (plain and
// with a context), the signatures verify, and a signature with a bit
// chosen by the input flipped does not; the input read as public key,
// signature and message is verified as is.
func signatures(data []byte) {
	priv := ed25519.NewKeyFromSeed(pad(data, 32))
	pub := ed25519.PublicKey(bytes.Clone(priv[32:]))
	msg := rest(data, 32)
	sig := ed25519.Sign(priv, msg)
	fmt.Printf("%x %x %v\n", pub, sig, ed25519.Verify(pub, msg, sig))
	ctx := string(msg[:len(msg)%40])
	opts := &ed25519.Options{Context: ctx}
	csig, err := priv.Sign(nil, msg, opts)
	fmt.Printf("%x %v %v\n", csig, err, ed25519.VerifyWithOptions(pub, msg, csig, opts))
	if len(data) > 0 {
		bit := int(data[0])
		sig[bit/8%64] ^= 1 << (bit % 8)
		fmt.Println(ed25519.Verify(pub, msg, sig))
	}
	if len(data) >= 96 {
		fmt.Println(ed25519.Verify(ed25519.PublicKey(bytes.Clone(data[:32])), data[96:], data[32:96]))
	}
}

// x25519: a private key from the first 32 bytes agrees with the peer
// given by the rest (as is, then padded to 32 bytes).
func x25519(data []byte) {
	c := ecdh.X25519()
	k, err := c.NewPrivateKey(pad(data, 32))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%x\n", k.PublicKey().Bytes())
	agree(c, k, rest(data, 32))
	agree(c, k, pad(rest(data, 32), 32))
}

func agree(c ecdh.Curve, k *ecdh.PrivateKey, peer []byte) {
	p, err := c.NewPublicKey(peer)
	if err != nil {
		fmt.Println(err)
		return
	}
	s, err := k.ECDH(p)
	fmt.Printf("%x %v\n", s, err)
}

// nist: the curve chosen by the first byte; a private key from the
// next bytes, a peer's private key from the rest; the rest is also
// read as a public key.
func nist(data []byte) {
	if len(data) == 0 {
		return
	}
	var c ecdh.Curve
	n := 32
	switch data[0] % 3 {
	case 0:
		c = ecdh.P256()
	case 1:
		c, n = ecdh.P384(), 48
	default:
		c, n = ecdh.P521(), 66
	}
	k, err := c.NewPrivateKey(pad(data[1:], n))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%x\n", k.PublicKey().Bytes())
	other := rest(data, 1+n)
	agree(c, k, other)
	o, err := c.NewPrivateKey(pad(other, n))
	if err != nil {
		fmt.Println(err)
		return
	}
	s, err := k.ECDH(o.PublicKey())
	fmt.Printf("%x %v\n", s, err)
}

// decapsulate: an ML-KEM-768 key from the first 64 bytes decapsulates
// the rest (as is, then padded to a ciphertext's length).
func decapsulate(data []byte) {
	dk, err := mlkem.NewDecapsulationKey768(pad(data, 64))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%x\n", dk.EncapsulationKey().Bytes()[:16])
	s, err := dk.Decapsulate(rest(data, 64))
	fmt.Printf("%x %v\n", s, err)
	s, err = dk.Decapsulate(pad(rest(data, 64), mlkem.CiphertextSize768))
	fmt.Printf("%x %v\n", s, err)
}

// open: a recipient of the KEM chosen by the first byte, its key
// derived from fixed input, opens the rest with the KDF and AEAD the
// second byte chooses; a message sealed to it opens, and does not once
// a byte chosen by the input is changed.
func open(data []byte) {
	if len(data) < 2 {
		return
	}
	var kem hpke.KEM
	switch data[0] % 3 {
	case 0:
		kem = hpke.DHKEM(ecdh.X25519())
	case 1:
		kem = hpke.DHKEM(ecdh.P256())
	default:
		kem = hpke.MLKEM768X25519()
	}
	var kdf hpke.KDF
	var aead hpke.AEAD
	switch data[1] % 3 {
	case 0:
		kdf, aead = hpke.HKDFSHA256(), hpke.AES128GCM()
	case 1:
		kdf, aead = hpke.HKDFSHA384(), hpke.ChaCha20Poly1305()
	default:
		kdf, aead = hpke.SHAKE256(), hpke.AES256GCM()
	}
	priv, err := kem.DeriveKeyPair([]byte("fuzz recipient input keying material"))
	if err != nil {
		fmt.Println(err)
		return
	}
	info := []byte("fuzz")
	pt, err := hpke.Open(priv, kdf, aead, info, data[2:])
	fmt.Printf("%x %v\n", pt, err)
	pub, err := kem.NewPublicKey(priv.PublicKey().Bytes())
	if err != nil {
		fmt.Println(err)
		return
	}
	ct, err := hpke.Seal(pub, kdf, aead, info, data[2:])
	if err != nil {
		fmt.Println(err)
		return
	}
	pt, err = hpke.Open(priv, kdf, aead, info, ct)
	fmt.Println(string(pt) == string(data[2:]), err)
	i := int(data[1]) * 7 % len(ct)
	ct[i] ^= 0x80
	pt, err = hpke.Open(priv, kdf, aead, info, ct)
	fmt.Printf("%x %v\n", pt, err)
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<22)
	for sc.Scan() {
		kind, text, _ := strings.Cut(sc.Text(), " ")
		data, err := hex.DecodeString(text)
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		switch kind {
		case "e":
			signatures(data)
		case "x":
			x25519(data)
		case "p":
			nist(data)
		case "k":
			decapsulate(data)
		case "o":
			open(data)
		}
		fmt.Println(".")
	}
}
`

func fuzzPubkey(f *testing.F, kind string, seeds ...string) {
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	g := startCoproc(f, "pubkey", pubkeyProg)
	o := startGoCoproc(f, "pubkey-go", pubkeyProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<14 {
			return
		}
		q := kind + " " + hex.EncodeToString(data)
		if got, want := g.ask(t, q), o.ask(t, q); got != want {
			t.Errorf("input %x:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// FuzzPubkeyEd25519: a key from the input signs the rest (plain and with
// a context) and verifies; a flipped signature bit; the input verified
// as public key, signature and message.
func FuzzPubkeyEd25519(f *testing.F) {
	fuzzPubkey(f, "e", "", "\x00", "0123456789abcdef0123456789abcdefmessage", string(make([]byte, 120)))
}

// FuzzPubkeyX25519: a private key from the input agrees with the peer
// the rest encodes (as is and padded): low-order points, lengths.
func FuzzPubkeyX25519(f *testing.F) {
	fuzzPubkey(f, "x", "", "\x01", string(make([]byte, 64)), "0123456789abcdef0123456789abcdef\x09")
}

// FuzzPubkeyNIST: P-256, P-384 or P-521 (the first byte): private keys
// from the input (zero, >= N), a public key read from the rest, ECDH.
func FuzzPubkeyNIST(f *testing.F) {
	fuzzPubkey(f, "p", "", "\x00\x01", "\x01\xff", "\x02\xaa", "\x00"+string(make([]byte, 32))+"\x04")
}

// FuzzPubkeyMLKEM: an ML-KEM-768 key from the input decapsulates the
// rest (as is and padded to a ciphertext: implicit rejection).
func FuzzPubkeyMLKEM(f *testing.F) {
	fuzzPubkey(f, "k", "", "\x00", string(make([]byte, 64+1088)), "seed")
}

// FuzzPubkeyHPKE: a recipient (DHKEM X25519 or P-256, or X-Wing) opens
// the input (enc || ciphertext) with HKDF-SHA256/AES-128-GCM,
// HKDF-SHA384/ChaCha20-Poly1305 or SHAKE256/AES-256-GCM; a message
// sealed to it opens, a tampered one does not.
func FuzzPubkeyHPKE(f *testing.F) {
	fuzzPubkey(f, "o", "", "\x00\x00", "\x01\x01abc", "\x02\x02"+string(make([]byte, 1200)))
}
