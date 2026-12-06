package driver_test

import (
	"bufio"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Fuzz targets for the crypto packages (M72 T6): one program, built by
// gbc and by go, answers queries "KIND HEX" for hashes (h), MACs and
// KDFs (m), block ciphers and modes (c) and GCM (g); the two answers
// must be equal. Run each with
//
//	go test ./internal/driver -run '^$' -fuzz FuzzCryptoHashes -fuzztime 60s
//
// (and FuzzCryptoMACs, FuzzCryptoCiphers, FuzzCryptoGCM).

// startGoCoproc is startCoproc for the program built by go.
func startGoCoproc(t testing.TB, name, src string) *coproc {
	t.Helper()
	coprocMu.Lock()
	defer coprocMu.Unlock()
	if c := coprocs[name]; c != nil {
		return c
	}
	dir, err := os.MkdirTemp("", "gbc-gocoproc-")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "prog")
	build := exec.Command("go", "build", "-o", exe, file)
	build.Dir = dir
	build.Env = append(os.Environ(), "GO111MODULE=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	cmd := exec.Command(exe)
	cmd.Stderr = os.Stderr
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &coproc{in: in, out: bufio.NewReaderSize(out, 1<<20)}
	coprocs[name] = c
	return c
}

const cryptoProg = `package main

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/md5"
	"crypto/pbkdf2"
	"crypto/rc4"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"os"
	"strings"
)

func newHash(i int) hash.Hash {
	switch i {
	case 0:
		return md5.New()
	case 1:
		return sha1.New()
	case 2:
		return sha256.New224()
	case 3:
		return sha256.New()
	case 4:
		return sha512.New384()
	case 5:
		return sha512.New()
	case 6:
		return sha512.New512_224()
	case 7:
		return sha512.New512_256()
	case 8:
		return sha3.New224()
	case 9:
		return sha3.New256()
	case 10:
		return sha3.New384()
	}
	return sha3.New512()
}

func hashes(data []byte) {
	cut := 0
	if len(data) > 0 {
		cut = int(data[0]) % (len(data) + 1)
	}
	for i := 0; i < 12; i++ {
		h := newHash(i)
		h.Write(data[:cut])
		mid := h.Sum([]byte{})
		h.Write(data[cut:])
		fmt.Printf("%x %x\n", mid, h.Sum([]byte{}))
	}
	s := sha3.NewSHAKE128()
	s.Write(data)
	out := make([]byte, 1+cut)
	s.Read(out)
	fmt.Printf("%x\n", out)
	fmt.Printf("%x\n", sha3.SumSHAKE256(data, 64))
}

func newSHA256() hash.Hash { return sha256.New() }
func newSHA1() hash.Hash   { return sha1.New() }
func newSHA512() hash.Hash { return sha512.New() }

func macs(data []byte) {
	k := 0
	if len(data) > 0 {
		k = int(data[0]) % (len(data) + 1)
	}
	key, msg := data[:k], data[k:]
	for i := 0; i < 3; i++ {
		h := newSHA1
		if i == 1 {
			h = newSHA256
		} else if i == 2 {
			h = newSHA512
		}
		m := hmac.New(h, key)
		m.Write(msg)
		sum := m.Sum([]byte{})
		fmt.Printf("%x %v\n", sum, hmac.Equal(sum, sum[:len(sum)-1]))
	}
	n := 1 + len(data)%100
	out, err := hkdf.Key(newSHA256, msg, key, string(key), n)
	fmt.Printf("%x %v\n", out, err)
	prk, err := hkdf.Extract(newSHA512, msg, key)
	fmt.Printf("%x %v\n", prk, err)
	out, err = pbkdf2.Key(newSHA1, string(key), msg, 1+len(data)%3, 1+len(data)%64)
	fmt.Printf("%x %v\n", out, err)
}

func block(kind int, key []byte) cipher.Block {
	switch kind {
	case 0:
		b, _ := aes.NewCipher(key[:16])
		return b
	case 1:
		b, _ := aes.NewCipher(key[:24])
		return b
	case 2:
		b, _ := aes.NewCipher(key[:32])
		return b
	case 3:
		b, _ := des.NewCipher(key[:8])
		return b
	}
	b, _ := des.NewTripleDESCipher(key[:24])
	return b
}

func ciphers(data []byte) {
	sum := sha512.Sum512(data)
	key, iv := sum[:32], sum[32:]
	for kind := 0; kind < 5; kind++ {
		bs := block(kind, key).BlockSize()
		full := data[:len(data)/bs*bs]
		ct := make([]byte, len(full))
		cipher.NewCBCEncrypter(block(kind, key), iv[:bs]).CryptBlocks(ct, full)
		pt := make([]byte, len(ct))
		cipher.NewCBCDecrypter(block(kind, key), iv[:bs]).CryptBlocks(pt, ct)
		fmt.Printf("cbc %x %v\n", ct, bytes.Equal(pt, full))
		out := make([]byte, len(data))
		cipher.NewCTR(block(kind, key), iv[:bs]).XORKeyStream(out, data)
		fmt.Printf("ctr %x\n", out)
		cipher.NewOFB(block(kind, key), iv[:bs]).XORKeyStream(out, data)
		fmt.Printf("ofb %x\n", out)
		cipher.NewCFBEncrypter(block(kind, key), iv[:bs]).XORKeyStream(out, data)
		back := make([]byte, len(out))
		cipher.NewCFBDecrypter(block(kind, key), iv[:bs]).XORKeyStream(back, out)
		fmt.Printf("cfb %x %v\n", out, bytes.Equal(back, data))
	}
	if len(data) >= 1 && len(data) <= 256 {
		r, _ := rc4.NewCipher(data)
		out := make([]byte, len(data))
		r.XORKeyStream(out, data)
		fmt.Printf("rc4 %x\n", out)
	}
}

func gcms(data []byte) {
	sum := sha512.Sum512(data)
	ns := 12
	if len(data) > 0 && data[0]%4 == 0 {
		ns = 1 + int(data[0])%40
	}
	var g cipher.AEAD
	var err error
	if ns == 12 {
		g, err = cipher.NewGCM(block(int(sum[0])%3, sum[:]))
	} else {
		g, err = cipher.NewGCMWithNonceSize(block(int(sum[0])%3, sum[:]), ns)
	}
	if err != nil {
		fmt.Println(err)
		return
	}
	nonce := sum[64-ns:]
	ad := data[:len(data)/3]
	sealed := g.Seal([]byte{}, nonce, data, ad)
	fmt.Printf("%x\n", sealed)
	opened, err := g.Open([]byte{}, nonce, sealed, ad)
	fmt.Println(bytes.Equal(opened, data), err)
	sealed[int(sum[1])%len(sealed)] ^= 1 << (sum[2] % 8)
	opened, err = g.Open([]byte{}, nonce, sealed, ad)
	fmt.Println(len(opened), err)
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
		case "h":
			hashes(data)
		case "m":
			macs(data)
		case "c":
			ciphers(data)
		case "g":
			gcms(data)
		}
		fmt.Println(".")
	}
}
`

func fuzzCrypto(f *testing.F, kind string, seeds ...string) {
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	g := startCoproc(f, "crypto", cryptoProg)
	o := startGoCoproc(f, "crypto-go", cryptoProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<16 {
			return
		}
		q := kind + " " + hex.EncodeToString(data)
		if got, want := g.ask(t, q), o.ask(t, q); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// FuzzCryptoHashes: every hash, written in two parts with a Sum between,
// and SHAKE (M72 T6).
func FuzzCryptoHashes(f *testing.F) {
	fuzzCrypto(f, "h", "", "a", "abc", "The quick brown fox jumps over the lazy dog", string(make([]byte, 200)))
}

// FuzzCryptoMACs: HMAC over SHA-1, SHA-256 and SHA-512, hkdf.Key,
// hkdf.Extract and pbkdf2.Key, the input split into key and message.
func FuzzCryptoMACs(f *testing.F) {
	fuzzCrypto(f, "m", "", "\x04Jefewhat do ya want for nothing?", string(make([]byte, 300)))
}

// FuzzCryptoCiphers: AES-128/192/256, DES and 3DES in CBC, CTR, OFB and
// CFB, and RC4, with a key and IV derived from the input.
func FuzzCryptoCiphers(f *testing.F) {
	fuzzCrypto(f, "c", "", "x", "0123456789abcdef", string(make([]byte, 100)))
}

// FuzzCryptoGCM: AES-GCM seal, open and a tampered open, standard and
// other nonce sizes.
func FuzzCryptoGCM(f *testing.F) {
	fuzzCrypto(f, "g", "", "\x00", "\x04nonce size", string(make([]byte, 100)))
}
