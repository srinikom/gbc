package driver_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// HPKE and its AEAD (M76 T6, docs/design/0077-public-key-crypto.md).

// TestStdDifferentialChaCha20Poly1305 (M76 T6): Go's vendored
// golang.org/x/crypto chacha20poly1305, chacha20 and poly1305 (internal
// library packages) against Go's own sources: the RFC 8439 vectors
// (ChaCha20 section 2.4.2 and the AEAD 2.8.2, whose tag is Poly1305's),
// pseudo-random round trips of every length up to 300 with and without
// a dst prefix, tampered ciphertexts, tags and additional data,
// XChaCha20-Poly1305, wrong key sizes, and Go's panics on bad nonces and
// overlapping buffers.
func TestStdDifferentialChaCha20Poly1305(t *testing.T) {
	goDiffInternal(t, "chachaprobe", chachaProbe,
		[]string{"vendor/golang.org/x/crypto/chacha20poly1305", "vendor/golang.org/x/crypto/chacha20",
			"vendor/golang.org/x/crypto/internal/poly1305", "vendor/golang.org/x/crypto/internal/alias"}, nil)
}

const chachaProbe = `package chachaprobe

import (
	"bytes"
	"encoding/hex"
	"fmt"

	"gbc/stdlib/gosrc/govendor/golang.org/x/crypto/chacha20"
	"gbc/stdlib/gosrc/govendor/golang.org/x/crypto/chacha20poly1305"
)

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

type rng struct{ s uint64 }

func (r *rng) bytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		r.s ^= r.s << 13
		r.s ^= r.s >> 7
		r.s ^= r.s << 17
		b[i] = byte(r.s)
	}
	return b
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "panic:", r)
		}
	}()
	f()
}

const sunscreen = "Ladies and Gentlemen of the class of '99: If I could offer you only one tip for the future, sunscreen would be it."

func rfc() {
	// RFC 8439 2.4.2: ChaCha20 with counter 1
	key := unhex("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	s, err := chacha20.NewUnauthenticatedCipher(key, unhex("000000000000004a00000000"))
	fmt.Println("chacha20 new", err)
	s.SetCounter(1)
	ct := make([]byte, len(sunscreen))
	s.XORKeyStream(ct, []byte(sunscreen))
	want := "6e2e359a2568f98041ba0728dd0d6981e97e7aec1d4360c20a27afccfd9fae0bf91b65c5524733ab8f593dabcd62b3571639d624e65152ab8f530c359f0861d807ca0dbf500d6a6156a38e088a22b65e52bc514d16ccf806818ce91ab77937365af90bbf74a35be6b40b8eedf2785e42874d"
	fmt.Println("chacha20 2.4.2", hex.EncodeToString(ct), hex.EncodeToString(ct) == want)
	if hex.EncodeToString(ct) != want {
		panic("RFC 8439 2.4.2 mismatch")
	}

	// RFC 8439 2.8.2: the AEAD
	aead, err := chacha20poly1305.New(unhex("808182838485868788898a8b8c8d8e8f909192939495969798999a9b9c9d9e9f"))
	fmt.Println("aead new", err, aead.NonceSize(), aead.Overhead())
	nonce := unhex("070000004041424344454647")
	ad := unhex("50515253c0c1c2c3c4c5c6c7")
	sealed := aead.Seal(nil, nonce, []byte(sunscreen), ad)
	want = "d31a8d34648e60db7b86afbc53ef7ec2a4aded51296e08fea9e2b5a736ee62d63dbea45e8ca9671282fafb69da92728b1a71de0a9e060b2905d6a5b67ecd3b3692ddbd7f2d778b8c9803aee328091b58fab324e4fad675945585808b4831d7bc3ff4def08e4b7a9de576d26586cec64b61161ae10b594f09e26a7e902ecbd0600691"
	fmt.Println("aead 2.8.2", hex.EncodeToString(sealed), hex.EncodeToString(sealed) == want)
	if hex.EncodeToString(sealed) != want {
		panic("RFC 8439 2.8.2 mismatch")
	}
	opened, err := aead.Open(nil, nonce, sealed, ad)
	fmt.Println("aead 2.8.2 open", string(opened), err)

}

func roundTrips(r *rng) {
	aead, _ := chacha20poly1305.New(r.bytes(32))
	xaead, _ := chacha20poly1305.NewX(r.bytes(32))
	var all []byte
	for n := 0; n <= 300; n++ {
		nonce := r.bytes(12)
		xnonce := r.bytes(24)
		pt := r.bytes(n)
		ad := r.bytes(n % 37)
		prefix := r.bytes(n % 5)
		ct := aead.Seal(bytes.Clone(prefix), nonce, pt, ad)
		all = append(all, ct...)
		if !bytes.Equal(ct[:len(prefix)], prefix) || len(ct) != len(prefix)+n+16 {
			fmt.Println("seal prefix wrong", n)
		}
		got, err := aead.Open(bytes.Clone(prefix), nonce, ct[len(prefix):], ad)
		if err != nil || !bytes.Equal(got[len(prefix):], pt) || !bytes.Equal(got[:len(prefix)], prefix) {
			fmt.Println("open failed", n, err)
		}
		xct := xaead.Seal(nil, xnonce, pt, ad)
		all = append(all, xct...)
		xgot, err := xaead.Open(nil, xnonce, xct, ad)
		if err != nil || !bytes.Equal(xgot, pt) {
			fmt.Println("x open failed", n, err)
		}
		if n%25 == 0 {
			bad := bytes.Clone(ct[len(prefix):])
			bad[n/2] ^= 0x80
			_, err := aead.Open(nil, nonce, bad, ad)
			fmt.Println("tampered", n, n/2, err)
			bad = bytes.Clone(ct[len(prefix):])
			bad[len(bad)-1] ^= 1
			_, err = aead.Open(nil, nonce, bad, ad)
			fmt.Println("tampered tag", n, err)
			_, err = aead.Open(nil, nonce, ct[len(prefix):], append(bytes.Clone(ad), 0))
			fmt.Println("wrong ad", n, err)
			_, err = xaead.Open(nil, xnonce, ct[len(prefix):], ad)
			fmt.Println("wrong key", n, err)
		}
	}
	fmt.Println("all", len(all), hex.EncodeToString(all[:64]), hex.EncodeToString(all[len(all)-64:]))
	var x byte
	for _, b := range all {
		x = x*31 + b
	}
	fmt.Println("hash", x)
}

func errors() {
	_, err := chacha20poly1305.New(make([]byte, 31))
	fmt.Println("short key", err)
	_, err = chacha20poly1305.NewX(make([]byte, 33))
	fmt.Println("long x key", err)
	_, err = chacha20.NewUnauthenticatedCipher(make([]byte, 32), make([]byte, 11))
	fmt.Println("bad nonce", err)
	_, err = chacha20.NewUnauthenticatedCipher(make([]byte, 16), make([]byte, 12))
	fmt.Println("bad key", err)
	s, err := chacha20.NewUnauthenticatedCipher(make([]byte, 32), make([]byte, 24))
	fmt.Println("xchacha nonce", err)
	ks := make([]byte, 70)
	s.XORKeyStream(ks, make([]byte, 70))
	fmt.Println("xchacha stream", hex.EncodeToString(ks))
	h, err := chacha20.HChaCha20(make([]byte, 32), make([]byte, 16))
	fmt.Println("hchacha", hex.EncodeToString(h), err)
	aead, _ := chacha20poly1305.New(make([]byte, 32))
	try("seal bad nonce", func() { aead.Seal(nil, make([]byte, 11), nil, nil) })
	try("open bad nonce", func() { aead.Open(nil, make([]byte, 13), make([]byte, 16), nil) })
	_, err = aead.Open(nil, make([]byte, 12), make([]byte, 15), nil)
	fmt.Println("short ciphertext", err)
	s2, _ := chacha20.NewUnauthenticatedCipher(make([]byte, 32), make([]byte, 12))
	try("rollback", func() { s2.SetCounter(0); s2.XORKeyStream(make([]byte, 65), make([]byte, 65)); s2.SetCounter(0) })
}

func Main() {
	rfc()
	roundTrips(&rng{s: 0x9e3779b97f4a7c15})
	errors()
}
`

// hpkeVectors renders Go's crypto/hpke test vectors (testdata/rfc9180.json
// and hpke-pq.json, mode 0 only as Go's) as a Go composite literal body
// of the probe's vector type.
func hpkeVectors(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, name := range []string{"rfc9180", "hpke-pq"} {
		data, err := os.ReadFile(filepath.Join(runtime.GOROOT(), "src", "crypto", "hpke", "testdata", name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var vs []struct {
			Mode        uint16 `json:"mode"`
			KEM         uint16 `json:"kem_id"`
			KDF         uint16 `json:"kdf_id"`
			AEAD        uint16 `json:"aead_id"`
			Info        string `json:"info"`
			IkmR        string `json:"ikmR"`
			SkRm        string `json:"skRm"`
			PkRm        string `json:"pkRm"`
			Enc         string `json:"enc"`
			Encryptions []struct {
				Aad string `json:"aad"`
				Ct  string `json:"ct"`
				Pt  string `json:"pt"`
			} `json:"encryptions"`
			Exports []struct {
				Context string `json:"exporter_context"`
				L       int    `json:"L"`
				Value   string `json:"exported_value"`
			} `json:"exports"`
			AccEncryptions string `json:"encryptions_accumulated"`
			AccExports     string `json:"exports_accumulated"`
		}
		if err := json.Unmarshal(data, &vs); err != nil {
			t.Fatal(err)
		}
		for _, v := range vs {
			if v.Mode != 0 {
				continue
			}
			fmt.Fprintf(&b, "\t{%q, 0x%04x, 0x%04x, 0x%04x, %q, %q, %q, %q, %q, %q, []encryption{", name, v.KEM, v.KDF, v.AEAD, v.Info, v.IkmR, v.SkRm, v.PkRm, v.Enc, v.AccExports)
			for _, e := range v.Encryptions {
				fmt.Fprintf(&b, "{%q, %q, %q}, ", e.Aad, e.Ct, e.Pt)
			}
			b.WriteString("}, []export{")
			for _, e := range v.Exports {
				fmt.Fprintf(&b, "{%q, %d, %q}, ", e.Context, e.L, e.Value)
			}
			b.WriteString("}},\n")
		}
	}
	return b.String()
}

// TestStdDifferentialHPKE (M76 T6): crypto/hpke against Go. For every
// mode-0 vector of Go's testdata (RFC 9180: DHKEM P-256, P-521 and
// X25519 with HKDF-SHA256/512 and every AEAD including export-only; the
// hpke-pq draft: ML-KEM-768/1024, the three hybrid KEMs, the SHAKE KDFs;
// the KEMs and KDFs Go lacks report Go's errors): the public and private
// key encodings, DeriveKeyPair, the recipient context from the vector's
// enc (Go's sender side uses a testing hook GBC leaves out; the
// recipient's context is the sender's), Open of each vector ciphertext,
// the exports (each value, or Go's accumulated SHAKE of 1000 exports),
// and sender/recipient and single-shot Seal/Open round trips with fresh
// ephemeral keys and generated keys; then wrong-key, tampered, wrong-aad,
// wrong-info and short-ciphertext errors, export lengths, unknown IDs and
// the New*PublicKey/New*PrivateKey constructors over ecdh and mlkem keys.
func TestStdDifferentialHPKE(t *testing.T) {
	goDiffRun(t, strings.Replace(hpkeProbe, "VECTORS", hpkeVectors(t), 1))
}

const hpkeProbe = `package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha3"
	"encoding/hex"
	"fmt"
	"io"
)

type encryption struct{ aad, ct, pt string }

type export struct {
	context string
	l       int
	value   string
}

type vector struct {
	file                                 string
	kem, kdf, aead                       uint16
	info, ikmR, skRm, pkRm, enc, accExps string
	encs                                 []encryption
	exps                                 []export
}

var vectors = []vector{
VECTORS}

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

func draw(r io.Reader) []byte {
	l := make([]byte, 1)
	r.Read(l)
	b := make([]byte, int(l[0]))
	r.Read(b)
	return b
}

func checkVector(v vector) {
	name := fmt.Sprintf("%s kem %04x kdf %04x aead %04x", v.file, v.kem, v.kdf, v.aead)
	kdf, err := hpke.NewKDF(v.kdf)
	if err != nil {
		fmt.Println(name, "kdf:", err)
		return
	}
	aead, err := hpke.NewAEAD(v.aead)
	if err != nil {
		fmt.Println(name, "aead:", err)
		return
	}
	kem, err := hpke.NewKEM(v.kem)
	if err != nil {
		fmt.Println(name, "kem:", err)
		return
	}
	fmt.Printf("%s ids %04x %04x %04x\n", name, kem.ID(), kdf.ID(), aead.ID())
	pkRm := unhex(v.pkRm)
	pub, err := kem.NewPublicKey(pkRm)
	if err != nil {
		fmt.Println(name, "NewPublicKey:", err)
		return
	}
	fmt.Println(name, "public", pub.KEM().ID() == kem.ID(), bytes.Equal(pub.Bytes(), pkRm))
	priv, err := kem.NewPrivateKey(unhex(v.skRm))
	if err != nil {
		fmt.Println(name, "NewPrivateKey:", err)
		return
	}
	privBytes, err := priv.Bytes()
	fmt.Println(name, "private", priv.KEM().ID() == kem.ID(), hex.EncodeToString(privBytes), err, bytes.Equal(priv.PublicKey().Bytes(), pkRm))
	derived, err := kem.DeriveKeyPair(unhex(v.ikmR))
	if err != nil {
		fmt.Println(name, "DeriveKeyPair:", err)
		return
	}
	derivedBytes, err := derived.Bytes()
	fmt.Println(name, "derived", bytes.Equal(derivedBytes, privBytes), err, bytes.Equal(derived.PublicKey().Bytes(), pkRm))

	r, err := hpke.NewRecipient(unhex(v.enc), priv, kdf, aead, unhex(v.info))
	if err != nil {
		fmt.Println(name, "NewRecipient:", err)
		return
	}
	for i, e := range v.encs {
		pt, err := r.Open(unhex(e.aad), unhex(e.ct))
		fmt.Println(name, "open", i, bytes.Equal(pt, unhex(e.pt)), err)
	}
	if aead.ID() == 0xFFFF {
		_, err := r.Open(nil, nil)
		fmt.Println(name, "export-only open:", err)
	}
	if v.accExps != "" {
		source, sink := sha3.NewSHAKE128(), sha3.NewSHAKE128()
		for l := 0; l < 1000; l++ {
			value, err := r.Export(string(draw(source)), l)
			if err != nil {
				fmt.Println(name, "export", l, err)
				return
			}
			sink.Write(value)
		}
		acc := make([]byte, 16)
		sink.Read(acc)
		fmt.Println(name, "accumulated exports", hex.EncodeToString(acc), hex.EncodeToString(acc) == v.accExps)
	}
	for i, e := range v.exps {
		value, err := r.Export(string(unhex(e.context)), e.l)
		fmt.Println(name, "export", i, e.l, bytes.Equal(value, unhex(e.value)), err)
	}

	// a sender with a fresh ephemeral key and a matching recipient
	enc, s, err := hpke.NewSender(pub, kdf, aead, unhex(v.info))
	if err != nil {
		fmt.Println(name, "NewSender:", err)
		return
	}
	r2, err := hpke.NewRecipient(enc, priv, kdf, aead, unhex(v.info))
	if err != nil {
		fmt.Println(name, "NewRecipient (round trip):", err)
		return
	}
	source := sha3.NewSHAKE128()
	ok := true
	for i := 0; i < 20; i++ {
		aad, pt := draw(source), draw(source)
		ct, err := s.Seal(aad, pt)
		if err != nil {
			fmt.Println(name, "seal:", err)
			ok = false
			break
		}
		got, err := r2.Open(aad, ct)
		if err != nil || !bytes.Equal(got, pt) {
			fmt.Println(name, "round trip", i, err)
			ok = false
			break
		}
		if i == 3 {
			bad := bytes.Clone(ct)
			bad[0] ^= 1
			_, err := r2.Open(aad, bad)
			fmt.Println(name, "tampered:", err)
			_, err = r2.Open(append(bytes.Clone(aad), 1), ct)
			fmt.Println(name, "wrong aad:", err)
		}
	}
	fmt.Println(name, "round trips", ok, len(enc))
	for _, l := range []int{0, 1, 32, 255, 65535} {
		a, err1 := s.Export("ctx", l)
		b, err2 := r2.Export("ctx", l)
		fmt.Println(name, "exports agree", l, len(a), bytes.Equal(a, b), err1, err2)
	}
	_, err = s.Export("ctx", -1)
	fmt.Println(name, "export -1:", err)
	_, err = r2.Export("ctx", 65536)
	fmt.Println(name, "export 65536:", err)

	// single-shot Seal and Open, wrong info, a wrong key, a short message
	msg := []byte("a message to the recipient")
	sealed, err := hpke.Seal(pub, kdf, aead, unhex(v.info), msg)
	if err != nil {
		fmt.Println(name, "Seal:", err)
	} else {
		opened, err := hpke.Open(priv, kdf, aead, unhex(v.info), sealed)
		fmt.Println(name, "single shot", len(sealed)-len(msg), string(opened), err)
		_, err = hpke.Open(priv, kdf, aead, []byte("other info"), sealed)
		fmt.Println(name, "wrong info:", err)
		other, err := kem.GenerateKey()
		if err != nil {
			fmt.Println(name, "GenerateKey:", err)
			return
		}
		_, err = hpke.Open(other, kdf, aead, unhex(v.info), sealed)
		fmt.Println(name, "wrong key:", err)
		_, err = hpke.Open(priv, kdf, aead, unhex(v.info), sealed[:len(enc)-1])
		fmt.Println(name, "short:", err)
		sealed2, err := hpke.Seal(other.PublicKey(), kdf, aead, nil, msg)
		if err != nil {
			fmt.Println(name, "Seal to generated:", err)
			return
		}
		opened, err = hpke.Open(other, kdf, aead, nil, sealed2)
		fmt.Println(name, "generated key", string(opened), err)
	}
}

func constructors() {
	for _, id := range []uint16{0, 0x0013, 0x0021, 0x0040, 0x0052, 0xffff} {
		_, err := hpke.NewKEM(id)
		fmt.Printf("NewKEM %04x %v\n", id, err)
	}
	for _, id := range []uint16{0, 0x0004, 0x0012, 0x0013} {
		_, err := hpke.NewKDF(id)
		fmt.Printf("NewKDF %04x %v\n", id, err)
	}
	for _, id := range []uint16{0, 0x0004, 0xfffe} {
		_, err := hpke.NewAEAD(id)
		fmt.Printf("NewAEAD %04x %v\n", id, err)
	}
	for _, c := range []ecdh.Curve{ecdh.P256(), ecdh.P384(), ecdh.P521(), ecdh.X25519()} {
		kem := hpke.DHKEM(c)
		fmt.Printf("DHKEM %v %04x\n", c, kem.ID())
		k, err := c.GenerateKey(rand.Reader)
		if err != nil {
			fmt.Println(err)
			return
		}
		pub, err := hpke.NewDHKEMPublicKey(k.PublicKey())
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Printf("NewDHKEMPublicKey %04x %v\n", pub.KEM().ID(), bytes.Equal(pub.Bytes(), k.PublicKey().Bytes()))
		priv, err := hpke.NewDHKEMPrivateKey(k)
		if err != nil {
			fmt.Println(err)
			return
		}
		ct, err := hpke.Seal(pub, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), nil, []byte("dh"))
		if err != nil {
			fmt.Println(err)
			return
		}
		pt, err := hpke.Open(priv, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), nil, ct)
		fmt.Printf("NewDHKEMPrivateKey %04x %s %v\n", priv.KEM().ID(), pt, err)
	}

	dk768, _ := mlkem.GenerateKey768()
	dk1024, _ := mlkem.GenerateKey1024()
	pub, err := hpke.NewMLKEMPublicKey(dk768.EncapsulationKey())
	fmt.Printf("NewMLKEMPublicKey %04x %v\n", pub.KEM().ID(), err)
	pub, err = hpke.NewMLKEMPublicKey(dk1024.EncapsulationKey())
	fmt.Printf("NewMLKEMPublicKey %04x %v\n", pub.KEM().ID(), err)
	priv, err := hpke.NewMLKEMPrivateKey(dk1024)
	fmt.Printf("NewMLKEMPrivateKey %04x %v\n", priv.KEM().ID(), err)
	ct, err := hpke.Seal(pub, hpke.SHAKE256(), hpke.AES256GCM(), []byte("info"), []byte("mlkem"))
	if err != nil {
		fmt.Println(err)
		return
	}
	pt, err := hpke.Open(priv, hpke.SHAKE256(), hpke.AES256GCM(), []byte("info"), ct)
	fmt.Println("ML-KEM-1024 round trip", string(pt), err)
	b, err := priv.Bytes()
	fmt.Println("ML-KEM private bytes", len(b), err)

	x, _ := ecdh.X25519().GenerateKey(rand.Reader)
	p256, _ := ecdh.P256().GenerateKey(rand.Reader)
	p384, _ := ecdh.P384().GenerateKey(rand.Reader)
	dkX, _ := mlkem.GenerateKey768()
	dkB, _ := mlkem.GenerateKey1024()
	_, err = hpke.NewHybridPublicKey(dkB.EncapsulationKey(), x.PublicKey())
	fmt.Println("hybrid wrong PQ:", err)
	_, err = hpke.NewHybridPublicKey(dkX.EncapsulationKey(), p384.PublicKey())
	fmt.Println("hybrid wrong PQ P-384:", err)
	_, err = hpke.NewHybridPublicKey(dkX.EncapsulationKey(), p256.PublicKey())
	fmt.Println("hybrid P-256:", err)
	hpub, err := hpke.NewHybridPublicKey(dkX.EncapsulationKey(), x.PublicKey())
	if err != nil {
		fmt.Println(err)
		return
	}
	hpriv, err := hpke.NewHybridPrivateKey(dkX, x)
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = hpriv.Bytes()
	fmt.Printf("hybrid %04x %04x private bytes: %v\n", hpub.KEM().ID(), hpriv.KEM().ID(), err)
	enc, s, err := hpke.NewSender(hpub, hpke.HKDFSHA384(), hpke.AES128GCM(), nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	r, err := hpke.NewRecipient(enc, hpriv, hpke.HKDFSHA384(), hpke.AES128GCM(), nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	for i := 0; i < 3; i++ {
		c, _ := s.Seal([]byte("aad"), []byte(fmt.Sprint("hybrid ", i)))
		p, err := r.Open([]byte("aad"), c)
		fmt.Println(string(p), err, len(enc))
	}
	_, err = r.Open(nil, make([]byte, 16))
	fmt.Println("hybrid replay:", err)
	_, err = hpke.NewRecipient(enc[:10], hpriv, hpke.HKDFSHA384(), hpke.AES128GCM(), nil)
	fmt.Println("hybrid short enc:", err)
	e1, s1, err := hpke.NewSender(hpub, hpke.SHAKE128(), hpke.ExportOnly(), nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = s1.Seal(nil, nil)
	fmt.Println("export-only seal:", err)
	r1, err := hpke.NewRecipient(e1, hpriv, hpke.SHAKE128(), hpke.ExportOnly(), nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	a, _ := s1.Export("label", 40)
	b2, _ := r1.Export("label", 40)
	fmt.Println("export-only exports agree", len(a), bytes.Equal(a, b2))
	_, err = hpke.Seal(hpub, hpke.SHAKE128(), hpke.ExportOnly(), nil, nil)
	fmt.Println("export-only single shot:", err)
}

func main() {
	for _, v := range vectors {
		checkVector(v)
	}
	constructors()
}
`
