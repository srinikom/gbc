// gocompat

package main

// Public-key crypto in use (M76 T7, docs/design/0077-public-key-crypto.md):
// a release file is written, hashed with SHA-256 as it is read back
// (io.Copy), and the hash signed with Ed25519; the signature verifies
// against the public key sent as bytes, and not for a changed file.
// Two parties agree on a key with X25519 (each side sees only the
// other's public key bytes), derive an AES-256-GCM key from it with
// HKDF-SHA256, and exchange a sealed record; a record sealed for
// another key does not open. The keys come from fixed seeds, so the
// output is fixed (the GCM nonces too).

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func hashFile(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

func signRelease(dir string) {
	name := filepath.Join(dir, "release.tar")
	content := strings.Repeat("release payload line\n", 500)
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		fmt.Println("write:", err)
		return
	}
	sum, err := hashFile(name)
	if err != nil {
		fmt.Println("hash:", err)
		return
	}
	fmt.Println("sha256", hex.EncodeToString(sum))

	priv := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	sig := ed25519.Sign(priv, sum)
	pubBytes := []byte(priv.Public().(ed25519.PublicKey))
	fmt.Println("public key", hex.EncodeToString(pubBytes))
	fmt.Println("signature", hex.EncodeToString(sig[:16]), len(sig))

	// the verifier has the public key's bytes, the file and the signature
	pub := ed25519.PublicKey(pubBytes)
	again, err := hashFile(name)
	if err != nil {
		fmt.Println("hash:", err)
		return
	}
	fmt.Println("verified", ed25519.Verify(pub, again, sig))

	if err := os.WriteFile(name, []byte(content+"tampered\n"), 0o644); err != nil {
		fmt.Println("write:", err)
		return
	}
	changed, err := hashFile(name)
	if err != nil {
		fmt.Println("hash:", err)
		return
	}
	fmt.Println("changed file verified", ed25519.Verify(pub, changed, sig))
}


func sessionKey(priv *ecdh.PrivateKey, peerBytes []byte) ([]byte, error) {
	peer, err := ecdh.X25519().NewPublicKey(peerBytes)
	if err != nil {
		return nil, err
	}
	shared, err := priv.ECDH(peer)
	if err != nil {
		return nil, err
	}
	return hkdf.Key(sha256.New, shared, []byte("salt"), "crypto_pubkey_usage session", 32)
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func exchange() {
	alice, err := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		fmt.Println(err)
		return
	}
	bob, err := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		fmt.Println(err)
		return
	}
	alicePub := alice.PublicKey().Bytes()
	bobPub := bob.PublicKey().Bytes()
	fmt.Println("alice", hex.EncodeToString(alicePub))
	fmt.Println("bob", hex.EncodeToString(bobPub))

	ka, err := sessionKey(alice, bobPub)
	if err != nil {
		fmt.Println(err)
		return
	}
	kb, err := sessionKey(bob, alicePub)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("session keys equal", bytes.Equal(ka, kb), hex.EncodeToString(ka))

	ga, err := newGCM(ka)
	if err != nil {
		fmt.Println(err)
		return
	}
	gb, err := newGCM(kb)
	if err != nil {
		fmt.Println(err)
		return
	}
	nonce := make([]byte, ga.NonceSize())
	record := ga.Seal(nil, nonce, []byte("meet at the usual place"), []byte("header"))
	fmt.Println("record", hex.EncodeToString(record))
	pt, err := gb.Open(nil, nonce, record, []byte("header"))
	fmt.Printf("bob opened %q %v\n", pt, err)

	carol, err := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		fmt.Println(err)
		return
	}
	kc, err := sessionKey(carol, alicePub)
	if err != nil {
		fmt.Println(err)
		return
	}
	gc, err := newGCM(kc)
	if err != nil {
		fmt.Println(err)
		return
	}
	_, err = gc.Open(nil, nonce, record, []byte("header"))
	fmt.Println("carol opened:", err)
}

func main() {
	dir, err := os.MkdirTemp("", "crypto_pubkey_usage")
	if err != nil {
		fmt.Println(err)
		return
	}
	defer os.RemoveAll(dir)
	signRelease(dir)
	exchange()
}
