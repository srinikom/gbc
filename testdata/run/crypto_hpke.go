// gocompat

package main

// crypto/hpke (M76 T6, docs/design/0077-public-key-crypto.md): a sender
// and a recipient agree on a context per suite (DHKEM(X25519) with
// ChaCha20-Poly1305, the X-Wing hybrid KEM with AES-128-GCM, ML-KEM-768
// with a SHAKE KDF, and DHKEM(P-256) export-only), exchange messages in
// order and export the same secrets; the recipient's key is derived
// from fixed input keying material, so its public key is printed. The
// KEM, KDF and AEAD values are reused across calls (borrowed), and a
// message opened out of order, a tampered one and a wrong recipient
// report Go's errors.

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hpke"
	"encoding/hex"
	"fmt"
)

type suite struct {
	name string
	kem  hpke.KEM
	kdf  hpke.KDF
	aead hpke.AEAD
}

func run(s suite, ikm []byte) {
	priv, err := s.kem.DeriveKeyPair(ikm)
	if err != nil {
		fmt.Println(s.name, "DeriveKeyPair:", err)
		return
	}
	pubBytes := priv.PublicKey().Bytes()
	fmt.Printf("%s: kem %04x kdf %04x aead %04x, public key %d bytes %s...\n",
		s.name, s.kem.ID(), s.kdf.ID(), s.aead.ID(), len(pubBytes), hex.EncodeToString(pubBytes[:8]))

	// the sender knows only the public key's bytes
	pub, err := s.kem.NewPublicKey(pubBytes)
	if err != nil {
		fmt.Println(s.name, "NewPublicKey:", err)
		return
	}
	info := []byte("crypto_hpke fixture")
	enc, sender, err := hpke.NewSender(pub, s.kdf, s.aead, info)
	if err != nil {
		fmt.Println(s.name, "NewSender:", err)
		return
	}
	recipient, err := hpke.NewRecipient(enc, priv, s.kdf, s.aead, info)
	if err != nil {
		fmt.Println(s.name, "NewRecipient:", err)
		return
	}
	fmt.Println(s.name, "encapsulated key:", len(enc), "bytes")

	var sealed [][]byte
	for i, m := range []string{"hello", "", "a longer message that spans more than one block of the cipher"} {
		ct, err := sender.Seal([]byte(fmt.Sprint("aad ", i)), []byte(m))
		if err != nil {
			fmt.Println(s.name, "Seal:", err)
			break
		}
		fmt.Println(s.name, "sealed", i, len(ct), "bytes")
		sealed = append(sealed, ct)
	}
	if len(sealed) == 3 {
		_, err := recipient.Open([]byte("aad 1"), sealed[1])
		fmt.Println(s.name, "out of order:", err)
		for i, ct := range sealed {
			pt, err := recipient.Open([]byte(fmt.Sprint("aad ", i)), ct)
			fmt.Printf("%s opened %d: %q %v\n", s.name, i, pt, err)
		}
		bad := bytes.Clone(sealed[0])
		bad[len(bad)-1] ^= 0x40
		_, err = recipient.Open(nil, bad)
		fmt.Println(s.name, "tampered:", err)
	}

	for _, l := range []int{16, 32, 100} {
		a, err := sender.Export("fixture export", l)
		if err != nil {
			fmt.Println(s.name, "Export:", err)
			return
		}
		b, err := recipient.Export("fixture export", l)
		fmt.Println(s.name, "export", l, len(a), bytes.Equal(a, b), err)
	}

	// single-shot Seal and Open, and a recipient with another key
	ct, err := hpke.Seal(pub, s.kdf, s.aead, info, []byte("one shot"))
	if err != nil {
		fmt.Println(s.name, "single-shot Seal:", err)
		return
	}
	pt, err := hpke.Open(priv, s.kdf, s.aead, info, ct)
	fmt.Printf("%s single shot: %q %v\n", s.name, pt, err)
	other, err := s.kem.DeriveKeyPair(append(bytes.Clone(ikm), 1))
	if err != nil {
		fmt.Println(s.name, "DeriveKeyPair:", err)
		return
	}
	_, err = hpke.Open(other, s.kdf, s.aead, info, ct)
	fmt.Println(s.name, "wrong recipient:", err)
}

func main() {
	ikm := bytes.Repeat([]byte{0x42}, 32)
	run(suite{"x25519", hpke.DHKEM(ecdh.X25519()), hpke.HKDFSHA256(), hpke.ChaCha20Poly1305()}, ikm)
	run(suite{"x-wing", hpke.MLKEM768X25519(), hpke.HKDFSHA256(), hpke.AES128GCM()}, ikm)
	run(suite{"ml-kem-768", hpke.MLKEM768(), hpke.SHAKE128(), hpke.AES256GCM()}, ikm)
	run(suite{"p-256", hpke.DHKEM(ecdh.P256()), hpke.HKDFSHA512(), hpke.ExportOnly()}, ikm)
}
