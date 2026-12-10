package driver_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gbc/internal/driver"
	"gbc/internal/frontend"
)

// Curve-based public-key crypto (M76, docs/design/0077-public-key-crypto.md):
// differential tests of the internal packages against Go's own sources.

// goDiffInternal runs a probe of internal library packages with GBC and
// with Go and compares the outputs. src is a Go package named name with
// a func Main(), importing library packages spelled
// gbc/stdlib/gosrc/<path> (the stdlib/gosrc spelling). GBC lowers it as
// the library package crypto/<name> (under crypto/, so it may import
// crypto/internal/...) and runs it from a main package. Go builds the
// same source in a module gbc holding Go's sources of the packages in
// goroot (from $GOROOT, with the purego tag, their imports of each other
// and of shims respelled, the FIPS check import dropped) and the shims
// (import path to source: small stand-ins for Go's internal helpers,
// written over Go's public API).
func goDiffInternal(t *testing.T, name, src string, goroot []string, shims map[string]string) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go unavailable")
	}
	dir := t.TempDir()
	path := "crypto/" + name

	// GBC: the probe as a library package
	pdir := filepath.Join(dir, "gbcprobe")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pdir, name+".go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	registerProbe(t, pdir, path)
	res := driver.CompileSource("main.go", []byte("package main\n\nimport \""+path+"\"\n\nfunc main() {\n\t"+name+".Main()\n}\n"))
	if !res.OK() {
		t.Fatalf("compile errors:\n%s", res.Diags.String())
	}
	exe := filepath.Join(dir, "prog")
	sanitize := os.Getenv("GBC_SANITIZE") == "1"
	if err := driver.BuildBinary(res.Out, exe, driver.BuildOptions{LeakCheck: true, Opt: "-O1", Sanitize: sanitize}); err != nil {
		t.Fatal(err)
	}
	got := runProg(t, exe, dir, nil)

	// Go: Go's sources in a module gbc
	mod := filepath.Join(dir, "gomod")
	write := func(rel string, data []byte) {
		t.Helper()
		p := filepath.Join(mod, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", []byte("module gbc\n\ngo 1.26\n"))
	respell := func(s string) string {
		s = strings.ReplaceAll(s, "\t_ \"crypto/internal/fips140/check\"\n", "")
		s = strings.ReplaceAll(s, "import _ \"crypto/internal/fips140/check\"\n", "")
		for _, p := range goroot {
			s = strings.ReplaceAll(s, "\""+p+"\"", "\"gbc/stdlib/gosrc/"+frontend.GoSrcDir(p)+"\"")
			if r, ok := strings.CutPrefix(p, "vendor/"); ok {
				// Go's vendored packages import each other unprefixed
				s = strings.ReplaceAll(s, "\""+r+"\"", "\"gbc/stdlib/gosrc/"+frontend.GoSrcDir(p)+"\"")
			}
		}
		for p := range shims {
			s = strings.ReplaceAll(s, "\""+p+"\"", "\"gbc/stdlib/gosrc/"+p+"\"")
		}
		return s
	}
	for _, p := range goroot {
		out, err := exec.Command("go", "list", "-tags", "purego", "-f", "{{.Dir}}\n{{range .GoFiles}}{{.}}\n{{end}}", p).Output()
		if err != nil {
			t.Fatalf("go list %s: %v", p, err)
		}
		lines := strings.Fields(string(out))
		for _, f := range lines[1:] {
			data, err := os.ReadFile(filepath.Join(lines[0], f))
			if err != nil {
				t.Fatal(err)
			}
			write("stdlib/gosrc/"+frontend.GoSrcDir(p)+"/"+f, []byte(respell(string(data))))
		}
	}
	for p, s := range shims {
		write("stdlib/gosrc/"+p+"/shim.go", []byte(s))
	}
	write("stdlib/gosrc/"+path+"/"+name+".go", []byte(src))
	write("main.go", []byte("package main\n\nimport \"gbc/stdlib/gosrc/"+path+"\"\n\nfunc main() {\n\t"+name+".Main()\n}\n"))
	goExe := filepath.Join(dir, "goprog")
	build := exec.Command("go", "build", "-tags", "purego", "-o", goExe, ".")
	build.Dir = mod
	build.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	want := runProg(t, goExe, dir, nil)
	t.Logf("%d lines compared", strings.Count(want, "\n"))
	compareLines(t, got, want)
}

// Shims of Go's internal helpers for the Go side of goDiffInternal.
const (
	shimByteorder = `package byteorder

import "encoding/binary"

func LEUint16(b []byte) uint16        { return binary.LittleEndian.Uint16(b) }
func LEUint32(b []byte) uint32        { return binary.LittleEndian.Uint32(b) }
func LEUint64(b []byte) uint64        { return binary.LittleEndian.Uint64(b) }
func LEPutUint16(b []byte, v uint16)  { binary.LittleEndian.PutUint16(b, v) }
func LEPutUint32(b []byte, v uint32)  { binary.LittleEndian.PutUint32(b, v) }
func LEPutUint64(b []byte, v uint64)  { binary.LittleEndian.PutUint64(b, v) }
func BEUint16(b []byte) uint16        { return binary.BigEndian.Uint16(b) }
func BEUint32(b []byte) uint32        { return binary.BigEndian.Uint32(b) }
func BEUint64(b []byte) uint64        { return binary.BigEndian.Uint64(b) }
func BEPutUint16(b []byte, v uint16)  { binary.BigEndian.PutUint16(b, v) }
func BEPutUint32(b []byte, v uint32)  { binary.BigEndian.PutUint32(b, v) }
func BEPutUint64(b []byte, v uint64)  { binary.BigEndian.PutUint64(b, v) }
func BEAppendUint16(b []byte, v uint16) []byte { return binary.BigEndian.AppendUint16(b, v) }
func BEAppendUint32(b []byte, v uint32) []byte { return binary.BigEndian.AppendUint32(b, v) }
func BEAppendUint64(b []byte, v uint64) []byte { return binary.BigEndian.AppendUint64(b, v) }
func LEAppendUint64(b []byte, v uint64) []byte { return binary.LittleEndian.AppendUint64(b, v) }
`
	shimSubtle = `package subtle

import "crypto/subtle"

func ConstantTimeCompare(x, y []byte) int { return subtle.ConstantTimeCompare(x, y) }
func ConstantTimeLessOrEq(x, y int) int   { return subtle.ConstantTimeLessOrEq(x, y) }
func ConstantTimeCopy(v int, x, y []byte) { subtle.ConstantTimeCopy(v, x, y) }
func XORBytes(dst, x, y []byte) int       { return subtle.XORBytes(dst, x, y) }

// ConstantTimeLessOrEqBytes: 1 if x <= y as big-endian numbers of equal
// length (not constant time: the Go side only computes values)
func ConstantTimeLessOrEqBytes(x, y []byte) int {
	for i := range x {
		if x[i] != y[i] {
			if x[i] < y[i] {
				return 1
			}
			return 0
		}
	}
	return 1
}
`
	shimConstanttime = `package constanttime

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func Select(v, x, y int) int  { return ^(v-1)&x | (v-1)&y }
func ByteEq(x, y uint8) int   { return b2i(x == y) }
func Eq(x, y int32) int       { return b2i(x == y) }
func LessOrEq(x, y int) int   { return b2i(x <= y) }
`
)

// TestStdDifferentialEdwards25519 (M76 T1): the lowered
// crypto/internal/fips140/edwards25519 and its field package against Go's
// on Go's test vectors and pseudo-random inputs: field.Element
// arithmetic, inversion, square roots, encodings, Scalar arithmetic and
// encodings, point addition, doubling, negation, encodings,
// ScalarBaseMult, ScalarMult and VarTimeDoubleScalarBaseMult, the
// arguments aliasing the receiver as Go allows.
func TestStdDifferentialEdwards25519(t *testing.T) {
	goDiffInternal(t, "edprobe", edwardsProbe,
		[]string{"crypto/internal/fips140/edwards25519", "crypto/internal/fips140/edwards25519/field"},
		map[string]string{
			"crypto/internal/fips140deps/byteorder": shimByteorder,
			"crypto/internal/fips140/subtle":        shimSubtle,
			"crypto/internal/constanttime":          shimConstanttime,
		})
}

const edwardsProbe = `package edprobe

import (
	"encoding/hex"
	"fmt"

	"gbc/stdlib/gosrc/crypto/internal/fips140/edwards25519"
	"gbc/stdlib/gosrc/crypto/internal/fips140/edwards25519/field"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func (r *rng) bytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.next())
	}
	return b
}

func show(name string, b []byte) {
	fmt.Println(name, hex.EncodeToString(b))
}

func element(r *rng) *field.Element {
	e := new(field.Element)
	if _, err := e.SetBytes(r.bytes(32)); err != nil {
		panic(err)
	}
	return e
}

func fieldOps(r *rng) {
	fmt.Println("field")
	edge := [][]byte{make([]byte, 32), {1}, {2}}
	ff := make([]byte, 32)
	for i := range ff {
		ff[i] = 0xff
	}
	edge = append(edge, ff)
	p := make([]byte, 32) // 2^255-19, non-canonical zero
	for i := range p {
		p[i] = 0xff
	}
	p[0] = 0xed
	p[31] = 0x7f
	edge = append(edge, p)
	for _, b := range edge {
		full := make([]byte, 32)
		copy(full, b)
		e := new(field.Element)
		e.SetBytes(full)
		show("edge", e.Bytes())
		inv := new(field.Element)
		inv.Invert(e)
		show(" inv", inv.Bytes())
		fmt.Println(" neg", e.IsNegative())
	}
	if _, err := new(field.Element).SetBytes(make([]byte, 31)); err != nil {
		fmt.Println("err", err)
	}
	for i := 0; i < 60; i++ {
		a, b := element(r), element(r)
		var x field.Element
		show("add", x.Add(a, b).Bytes())
		show("sub", x.Subtract(a, b).Bytes())
		show("neg", x.Negate(a).Bytes())
		show("mul", x.Multiply(a, b).Bytes())
		show("sqr", x.Square(a).Bytes())
		show("m32", x.Mult32(a, uint32(r.next())).Bytes())
		show("inv", x.Invert(a).Bytes())
		show("p22", x.Pow22523(a).Bytes())
		show("abs", x.Absolute(a).Bytes())
		fmt.Println("eq", a.Equal(b), a.Equal(a), a.IsNegative())
		show("sel1", x.Select(a, b, 1).Bytes())
		show("sel0", x.Select(a, b, 0).Bytes())
		c := new(field.Element).Set(a)
		d := new(field.Element).Set(b)
		c.Swap(d, int(r.next()&1))
		show("swap", c.Bytes())
		show("swap", d.Bytes())
		sq := new(field.Element)
		sq.Square(a)
		rr := new(field.Element)
		_, was := rr.SqrtRatio(sq, b)
		show("sqrt", rr.Bytes())
		fmt.Println("was", was)
		_, was = rr.SqrtRatio(a, b)
		show("sqrt", rr.Bytes())
		fmt.Println("was", was)
		// arguments aliasing the receiver
		a.Multiply(a, a)
		a.Add(a, b)
		a.Subtract(b, a)
		a.Invert(a)
		show("alias", a.Bytes())
	}
}

func scalar(r *rng) *edwards25519.Scalar {
	s := edwards25519.NewScalar()
	if _, err := s.SetUniformBytes(r.bytes(64)); err != nil {
		panic(err)
	}
	return s
}

func scalarOps(r *rng) {
	fmt.Println("scalar")
	for _, n := range []int{0, 31, 33, 63, 65} {
		_, err1 := edwards25519.NewScalar().SetUniformBytes(make([]byte, n))
		_, err2 := edwards25519.NewScalar().SetCanonicalBytes(make([]byte, n))
		_, err3 := edwards25519.NewScalar().SetBytesWithClamping(make([]byte, n))
		fmt.Println(n, err1, err2, err3)
	}
	nc := make([]byte, 32)
	for i := range nc {
		nc[i] = 0xff
	}
	_, err := edwards25519.NewScalar().SetCanonicalBytes(nc)
	fmt.Println("noncanonical", err)
	for i := 0; i < 60; i++ {
		a, b, c := scalar(r), scalar(r), scalar(r)
		x := edwards25519.NewScalar()
		show("add", x.Add(a, b).Bytes())
		show("sub", x.Subtract(a, b).Bytes())
		show("neg", x.Negate(a).Bytes())
		show("mul", x.Multiply(a, b).Bytes())
		show("mad", x.MultiplyAdd(a, b, c).Bytes())
		fmt.Println("eq", a.Equal(b), a.Equal(a))
		cb := r.bytes(32)
		cb[31] &= 0x0f
		y := edwards25519.NewScalar()
		if _, err := y.SetCanonicalBytes(cb); err != nil {
			fmt.Println("canon", err)
		} else {
			show("canon", y.Bytes())
		}
		z := edwards25519.NewScalar()
		if _, err := z.SetBytesWithClamping(r.bytes(32)); err != nil {
			panic(err)
		}
		show("clamp", z.Bytes())
		a.MultiplyAdd(a, a, a)
		a.Add(a, a)
		a.Multiply(a, b)
		show("alias", a.Bytes())
	}
}

func pointOps(r *rng) {
	fmt.Println("point")
	dalekScalar := edwards25519.NewScalar()
	dalekScalar.SetCanonicalBytes([]byte{219, 106, 114, 9, 174, 249, 155, 89, 69, 203, 201, 93, 92, 116, 234, 187, 78, 115, 103, 172, 182, 98, 62, 103, 187, 136, 13, 100, 248, 110, 12, 4})
	B := edwards25519.NewGeneratorPoint()
	I := edwards25519.NewIdentityPoint()
	show("B", B.Bytes())
	show("I", I.Bytes())
	p := edwards25519.NewIdentityPoint()
	show("dalek sbm", p.ScalarBaseMult(dalekScalar).Bytes())
	show("dalek sm", p.ScalarMult(dalekScalar, B).Bytes())
	zero := edwards25519.NewScalar()
	show("dalek vt", p.VarTimeDoubleScalarBaseMult(dalekScalar, B, zero).Bytes())
	show("dalek vt", p.VarTimeDoubleScalarBaseMult(zero, B, dalekScalar).Bytes())
	invalid := 0
	for i := 0; i < 40; i++ {
		q := edwards25519.NewIdentityPoint()
		if _, err := q.SetBytes(r.bytes(32)); err != nil {
			invalid++
			fmt.Println("setbytes", err)
			continue
		}
		show("q", q.Bytes())
		a, b := scalar(r), scalar(r)
		v := edwards25519.NewIdentityPoint()
		show("add", v.Add(q, B).Bytes())
		show("sub", v.Subtract(q, B).Bytes())
		show("neg", v.Negate(q).Bytes())
		show("dbl", v.Add(q, q).Bytes())
		fmt.Println("eq", v.Equal(q), q.Equal(q))
		show("sbm", v.ScalarBaseMult(a).Bytes())
		show("sm", v.ScalarMult(a, q).Bytes())
		show("vt", v.VarTimeDoubleScalarBaseMult(a, q, b).Bytes())
		// a*q + b*B two ways
		w1 := edwards25519.NewIdentityPoint().ScalarMult(a, q)
		w2 := edwards25519.NewIdentityPoint().ScalarBaseMult(b)
		w1.Add(w1, w2)
		fmt.Println("vt eq", w1.Equal(v))
		q.Add(q, q)
		q.Subtract(q, B)
		q.ScalarMult(a, q)
		show("alias", q.Bytes())
	}
	fmt.Println("invalid", invalid)
	if _, err := edwards25519.NewIdentityPoint().SetBytes(make([]byte, 31)); err != nil {
		fmt.Println("short", err)
	}
	func() {
		defer func() { fmt.Println("recovered", recover()) }()
		var u edwards25519.Point
		u.Bytes()
	}()
}

func Main() {
	r := &rng{88172645463325252}
	fieldOps(r)
	scalarOps(r)
	pointOps(r)
}
`

// TestStdDifferentialMLKEM (M76 T5): crypto/mlkem and mlkemtest against
// Go: Go's accumulated vector test (a SHAKE-128 stream of 10 000 seeds
// and messages through NewDecapsulationKey768, EncapsulationKey,
// mlkemtest.Encapsulate768, Decapsulate and the implicit rejection of
// a random ciphertext, all hashed, with Go's expected hash), the same
// over 1024 (300 rounds, hash compared with Go's run), the encodings of
// a few keys, every invalid key, seed and ciphertext length, a
// tampered ciphertext, random-key round trips and the error messages.
func TestStdDifferentialMLKEM(t *testing.T) {
	goDiffRun(t, `package main

import (
	"bytes"
	"crypto/mlkem"
	"crypto/mlkem/mlkemtest"
	"crypto/sha3"
	"encoding/hex"
	"fmt"
)

func acc768(n int) string {
	s := sha3.NewSHAKE128()
	o := sha3.NewSHAKE128()
	seed := make([]byte, mlkem.SeedSize)
	msg := make([]byte, 32)
	ct1 := make([]byte, mlkem.CiphertextSize768)
	for i := 0; i < n; i++ {
		s.Read(seed)
		dk, err := mlkem.NewDecapsulationKey768(seed)
		if err != nil {
			panic(err)
		}
		ek := dk.EncapsulationKey()
		o.Write(ek.Bytes())
		s.Read(msg)
		k, ct, err := mlkemtest.Encapsulate768(ek, msg)
		if err != nil {
			panic(err)
		}
		o.Write(ct)
		o.Write(k)
		kk, err := dk.Decapsulate(ct)
		if err != nil {
			panic(err)
		}
		if !bytes.Equal(kk, k) {
			panic("mismatch")
		}
		s.Read(ct1)
		k1, err := dk.Decapsulate(ct1)
		if err != nil {
			panic(err)
		}
		o.Write(k1)
	}
	out := make([]byte, 32)
	o.Read(out)
	return hex.EncodeToString(out)
}

func acc1024(n int) string {
	s := sha3.NewSHAKE128()
	o := sha3.NewSHAKE128()
	seed := make([]byte, mlkem.SeedSize)
	msg := make([]byte, 32)
	ct1 := make([]byte, mlkem.CiphertextSize1024)
	for i := 0; i < n; i++ {
		s.Read(seed)
		dk, err := mlkem.NewDecapsulationKey1024(seed)
		if err != nil {
			panic(err)
		}
		ek := dk.EncapsulationKey()
		o.Write(ek.Bytes())
		s.Read(msg)
		k, ct, err := mlkemtest.Encapsulate1024(ek, msg)
		if err != nil {
			panic(err)
		}
		o.Write(ct)
		o.Write(k)
		kk, err := dk.Decapsulate(ct)
		if err != nil {
			panic(err)
		}
		if !bytes.Equal(kk, k) {
			panic("mismatch")
		}
		s.Read(ct1)
		k1, err := dk.Decapsulate(ct1)
		if err != nil {
			panic(err)
		}
		o.Write(k1)
	}
	out := make([]byte, 32)
	o.Read(out)
	return hex.EncodeToString(out)
}

func main() {
	fmt.Println("acc768 100", acc768(100))
	h := acc768(10000)
	fmt.Println("acc768 10000", h, h == "8a518cc63da366322a8e7a818c7a0d63483cb3528d34a4cf42f35d5ad73f22fc")
	fmt.Println("acc1024 300", acc1024(300))

	seed := make([]byte, mlkem.SeedSize)
	for i := range seed {
		seed[i] = byte(i * 7)
	}
	dk, _ := mlkem.NewDecapsulationKey768(seed)
	fmt.Println(bytes.Equal(dk.Bytes(), seed), len(dk.EncapsulationKey().Bytes()))
	fmt.Println(hex.EncodeToString(dk.EncapsulationKey().Bytes()[:64]))
	dk2, _ := mlkem.NewDecapsulationKey1024(seed)
	fmt.Println(bytes.Equal(dk2.Bytes(), seed), len(dk2.EncapsulationKey().Bytes()))
	fmt.Println(hex.EncodeToString(dk2.EncapsulationKey().Bytes()[:64]))

	m := make([]byte, 32)
	k, ct, err := mlkemtest.Encapsulate768(dk.EncapsulationKey(), m)
	fmt.Println(hex.EncodeToString(k), len(ct), err)
	ct[5] ^= 1
	k2, err := dk.Decapsulate(ct)
	fmt.Println(hex.EncodeToString(k2), bytes.Equal(k, k2), err)
	_, _, err = mlkemtest.Encapsulate768(dk.EncapsulationKey(), m[:31])
	fmt.Println(err)
	_, _, err = mlkemtest.Encapsulate1024(dk2.EncapsulationKey(), m[:3])
	fmt.Println(err)

	for _, n := range []int{0, 1, 63, 65, 128} {
		_, err := mlkem.NewDecapsulationKey768(make([]byte, n))
		_, err2 := mlkem.NewDecapsulationKey1024(make([]byte, n))
		fmt.Println("seed", n, err, err2)
	}
	ekb := dk.EncapsulationKey().Bytes()
	for _, n := range []int{0, 1, len(ekb) - 1, len(ekb) + 1} {
		b := make([]byte, n)
		copy(b, ekb)
		_, err := mlkem.NewEncapsulationKey768(b)
		_, err2 := mlkem.NewEncapsulationKey1024(b)
		fmt.Println("ek", n, err, err2)
	}
	bad := make([]byte, len(ekb))
	copy(bad, ekb)
	bad[0], bad[1] = 0xff, 0xff // an unreduced coefficient
	_, err = mlkem.NewEncapsulationKey768(bad)
	fmt.Println("unreduced", err)
	for _, n := range []int{0, 1, mlkem.CiphertextSize768 - 1, mlkem.CiphertextSize768 + 1} {
		_, err := dk.Decapsulate(make([]byte, n))
		_, err2 := dk2.Decapsulate(make([]byte, n))
		fmt.Println("ct", n, err, err2)
	}

	// random keys: the round trips agree (values differ from Go's)
	for i := 0; i < 20; i++ {
		d, err := mlkem.GenerateKey768()
		if err != nil {
			panic(err)
		}
		e, err := mlkem.NewEncapsulationKey768(d.EncapsulationKey().Bytes())
		if err != nil {
			panic(err)
		}
		k, c := e.Encapsulate()
		k2, err := d.Decapsulate(c)
		d2, _ := mlkem.NewDecapsulationKey768(d.Bytes())
		k3, _ := d2.Decapsulate(c)
		fmt.Print(bytes.Equal(k, k2), bytes.Equal(k, k3), len(c), err, " ")
		D, _ := mlkem.GenerateKey1024()
		K, C := D.EncapsulationKey().Encapsulate()
		K2, err := D.Decapsulate(C)
		fmt.Println(bytes.Equal(K, K2), len(C), err)
	}
}
`)
}

// TestStdDifferentialEd25519 (M76 T2): crypto/ed25519 against Go: the
// RFC 8032 vectors (Ed25519, Ed25519ph, Ed25519ctx), every case of Go's
// testdata/sign.input.gz (signatures are deterministic: each compared
// with the file and the whole run hashed), pseudo-random seeds and
// messages, PrivateKey.Sign through a crypto.Signer with each Options,
// invalid keys, signatures, hashes and contexts, and Go's panic
// messages.
func TestStdDifferentialEd25519(t *testing.T) {
	goDiffRun(t, `package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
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

func signInput(path string) {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(r)
	h := sha512.New()
	n, bad := 0, 0
	for sc.Scan() {
		parts := strings.Split(sc.Text(), ":")
		if len(parts) != 5 {
			panic("bad line")
		}
		privBytes := unhex(parts[0])
		pubKey := ed25519.PublicKey(unhex(parts[1]))
		msg := unhex(parts[2])
		sig := unhex(parts[3])
		sig = sig[:ed25519.SignatureSize]
		priv := ed25519.NewKeyFromSeed(privBytes[:32])
		if !bytes.Equal(priv[32:], pubKey) {
			bad++
		}
		sig2 := ed25519.Sign(priv, msg)
		if !bytes.Equal(sig, sig2) {
			bad++
		}
		if !ed25519.Verify(pubKey, msg, sig2) {
			bad++
		}
		h.Write(sig2)
		n++
	}
	fmt.Println("sign.input", n, "cases,", bad, "mismatches", hex.EncodeToString(h.Sum(nil))[:32])
}

func main() {
	signInput(os.Args[1])

	// RFC 8032 7.1 test 3
	seed := unhex("c5aa8df43f9f837bedb7442f31dcb7b166d38535076f094b85ce3a2e0b4458f7")
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	fmt.Println(hex.EncodeToString(pub))
	sig := ed25519.Sign(priv, unhex("af82"))
	fmt.Println(hex.EncodeToString(sig), ed25519.Verify(pub, unhex("af82"), sig))
	fmt.Println(bytes.Equal(priv.Seed(), seed), priv.Equal(ed25519.NewKeyFromSeed(seed)), pub.Equal(priv.Public()), pub.Equal(seed))

	// RFC 8032 7.3 (Ed25519ph)
	phSeed := unhex("833fe62409237b9d62ec77587520911e9a759cec1d19755b7da901b96dca3d42")
	phPriv := ed25519.NewKeyFromSeed(phSeed)
	digest := sha512.Sum512(unhex("616263"))
	var signer crypto.Signer = phPriv
	phSig, err := signer.Sign(nil, digest[:], &ed25519.Options{Hash: crypto.SHA512})
	fmt.Println(hex.EncodeToString(phSig), err)
	fmt.Println(ed25519.VerifyWithOptions(signer.Public().(ed25519.PublicKey), digest[:], phSig, &ed25519.Options{Hash: crypto.SHA512}))

	// RFC 8032 7.2 (Ed25519ctx)
	ctxSeed := unhex("0305334e381af78f141cb666f6199f57bc3495335a256a95bd2a55bf546663f6")
	ctxPriv := ed25519.NewKeyFromSeed(ctxSeed)
	ctxMsg := unhex("f726936d19c800494e3fdaff20b276a8")
	ctxSig, err := ctxPriv.Sign(nil, ctxMsg, &ed25519.Options{Context: "foo"})
	fmt.Println(hex.EncodeToString(ctxSig), err)
	ctxPub := ctxPriv.Public().(ed25519.PublicKey)
	fmt.Println(ed25519.VerifyWithOptions(ctxPub, ctxMsg, ctxSig, &ed25519.Options{Context: "foo"}))
	fmt.Println(ed25519.VerifyWithOptions(ctxPub, ctxMsg, ctxSig, &ed25519.Options{Context: "bar"}))

	// Sign with crypto.Hash(0) and a plain message
	s0, err := priv.Sign(nil, unhex("af82"), crypto.Hash(0))
	fmt.Println(bytes.Equal(s0, sig), err)
	_, err = priv.Sign(nil, unhex("af82"), crypto.SHA256)
	fmt.Println(err)
	_, err = priv.Sign(nil, unhex("af82"), &ed25519.Options{Hash: crypto.SHA512})
	fmt.Println(err)
	_, err = priv.Sign(nil, digest[:], &ed25519.Options{Hash: crypto.SHA512, Context: strings.Repeat("x", 256)})
	fmt.Println(err)
	_, err = priv.Sign(nil, digest[:], &ed25519.Options{Context: strings.Repeat("x", 256)})
	fmt.Println(err)
	fmt.Println(ed25519.VerifyWithOptions(pub, unhex("af82"), sig, &ed25519.Options{Hash: crypto.SHA256}))

	// pseudo-random seeds and messages
	h := sha512.New()
	state := sha512.Sum512([]byte("ed25519"))
	for i := 0; i < 64; i++ {
		state = sha512.Sum512(state[:])
		k := ed25519.NewKeyFromSeed(state[:32])
		m := state[32 : 32+i%33]
		s := ed25519.Sign(k, m)
		p := k.Public().(ed25519.PublicKey)
		ok := ed25519.Verify(p, m, s)
		s[i%64] ^= 1
		h.Write(s)
		fmt.Print(ok, ed25519.Verify(p, m, s), " ")
	}
	fmt.Println(hex.EncodeToString(h.Sum(nil))[:32])

	// invalid keys and signatures
	fmt.Println(ed25519.Verify(pub, unhex("af82"), sig[:63]))
	bad := make([]byte, 64)
	copy(bad, sig)
	bad[63] |= 0xe0
	fmt.Println(ed25519.VerifyWithOptions(pub, unhex("af82"), bad, &ed25519.Options{}))
	badPub := make([]byte, 32)
	for i := range badPub {
		badPub[i] = 0xff
	}
	fmt.Println(ed25519.VerifyWithOptions(ed25519.PublicKey(badPub), unhex("af82"), sig, &ed25519.Options{}))
	try("short public key", func() { ed25519.Verify(pub[:31], unhex("af82"), sig) })
	try("short seed", func() { ed25519.NewKeyFromSeed(seed[:31]) })
	try("short private key", func() { ed25519.Sign(priv[:63], unhex("af82")) })
	short := make(ed25519.PrivateKey, 63)
	copy(short, priv)
	_, err = short.Sign(nil, unhex("af82"), crypto.Hash(0))
	fmt.Println(err)

	// random keys round-trip (values differ from Go's)
	for i := 0; i < 4; i++ {
		p, k, err := ed25519.GenerateKey(nil)
		s := ed25519.Sign(k, []byte("hello"))
		fmt.Print(len(p), len(k), err, ed25519.Verify(p, []byte("hello"), s), " ")
	}
	fmt.Println()
}
`, filepath.Join(runtime.GOROOT(), "src", "crypto", "ed25519", "testdata", "sign.input.gz"))
}

// TestStdDifferentialNistec (M76 T3): the lowered
// crypto/internal/fips140/nistec and its fiat package against Go's on
// P-224, P-256, P-384 and P-521: the generator's encodings, the point
// at infinity, ScalarBaseMult and ScalarMult (also of a non-generator
// point) on pseudo-random and edge scalars (0, 1, all ones, the order n
// and n-1, whose multiple of G has G's x), Add (also of a point and
// itself, and with the identity), Double, Negate-free checks of
// SetBytes/Bytes/BytesCompressed/BytesX round trips, invalid encodings
// (lengths, prefixes, off-curve points, coordinates >= p, compressed x
// without a square root) and the errors.
func TestStdDifferentialNistec(t *testing.T) {
	var probe strings.Builder
	probe.WriteString(nistecProbeHead)
	for _, c := range []struct{ name, size, order string }{
		{"P224", "28", "ffffffffffffffffffffffffffff16a2e0b8f03e13dd29455c5c2a3d"},
		{"P256", "32", "ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551"},
		{"P384", "48", "ffffffffffffffffffffffffffffffffffffffffffffffffc7634d81f4372ddf581a0db248b0a77aecec196accc52973"},
		{"P521", "66", "01fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffa51868783bf2f966b7fcc0148f709a5d03bb5c9b8899c47aebb6fb71e91386409"},
	} {
		probe.WriteString(strings.NewReplacer("PXXX", c.name, "SIZE", c.size, "ORDER", c.order).Replace(nistecProbeCurve))
	}
	probe.WriteString(nistecProbeMain)
	goDiffInternal(t, "nistecprobe", probe.String(),
		[]string{"crypto/internal/fips140/nistec", "crypto/internal/fips140/nistec/fiat"},
		map[string]string{
			"crypto/internal/fips140deps/byteorder": shimByteorder,
			"crypto/internal/fips140/subtle":        shimSubtle,
			"crypto/internal/constanttime":          shimConstanttime,
			"crypto/internal/fips140deps/cpu":       "package cpu\n\nconst BigEndian = false\n",
		})
}

const nistecProbeHead = `package nistecprobe

import (
	"encoding/hex"
	"fmt"
	"strings"

	"gbc/stdlib/gosrc/crypto/internal/fips140/nistec"
)

// errText is err's message with the pure-Go P-256 coordinate error
// spelled as Go's assembly P-256 spells it, which GBC follows (Go's side
// of this test is built with purego).
func errText(err error) string {
	if err == nil {
		return "<nil>"
	}
	return strings.Replace(err.Error(), "invalid P256Element encoding", "invalid P256 element encoding", 1)
}

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func (r *rng) bytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.next())
	}
	return b
}

func show(name string, b []byte) {
	fmt.Println(name, hex.EncodeToString(b))
}
`

const nistecProbeCurve = `
func runPXXX(r *rng) {
	g := nistec.NewPXXXPoint()
	g.SetGenerator()
	show("PXXX G", g.Bytes())
	show("PXXX Gc", g.BytesCompressed())
	gx, err := g.BytesX()
	fmt.Println("PXXX Gx", hex.EncodeToString(gx), err)
	inf := nistec.NewPXXXPoint()
	show("PXXX inf", inf.Bytes())
	show("PXXX infc", inf.BytesCompressed())
	_, err = inf.BytesX()
	fmt.Println("PXXX infX", err)

	edge := [][]byte{make([]byte, SIZE), make([]byte, SIZE), make([]byte, SIZE)}
	edge[1][SIZE-1] = 1
	for i := range edge[2] {
		edge[2][i] = 0xff
	}
	order, _ := hex.DecodeString("ORDER")
	orderMinus1, _ := hex.DecodeString("ORDER")
	orderMinus1[SIZE-1]--
	nm1 := nistec.NewPXXXPoint()
	nm1.ScalarBaseMult(orderMinus1)
	nm1x, _ := nm1.BytesX()
	fmt.Println("PXXX (n-1)G has G's x:", hex.EncodeToString(nm1x) == hex.EncodeToString(gx))
	edge = append(edge, order, orderMinus1)
	scalars := edge
	for i := 0; i < 6; i++ {
		scalars = append(scalars, r.bytes(SIZE))
	}
	for i, k := range scalars {
		p := nistec.NewPXXXPoint()
		if _, err := p.ScalarBaseMult(k); err != nil {
			fmt.Println("PXXX base", i, err)
		}
		show("PXXX kG", p.Bytes())
		q := nistec.NewPXXXPoint()
		if _, err := q.ScalarMult(g, k); err != nil {
			fmt.Println("PXXX mult", i, err)
		}
		show("PXXX kG'", q.Bytes())
		k2 := r.bytes(SIZE)
		q2 := nistec.NewPXXXPoint()
		if _, err := q2.ScalarMult(p, k2); err != nil {
			fmt.Println("PXXX mult2", i, err)
		}
		show("PXXX k2kG", q2.Bytes())
		s := nistec.NewPXXXPoint()
		s.Add(p, q2)
		show("PXXX add", s.Bytes())
		s.Add(s, s)
		show("PXXX add self", s.Bytes())
		s.Add(s, inf)
		show("PXXX add inf", s.Bytes())
		d := nistec.NewPXXXPoint()
		d.Double(p)
		show("PXXX dbl", d.Bytes())
		d.Double(d)
		show("PXXX dbl self", d.Bytes())

		u := nistec.NewPXXXPoint()
		_, err := u.SetBytes(q2.Bytes())
		fmt.Println("PXXX rt", hex.EncodeToString(u.Bytes()), err)
		c := nistec.NewPXXXPoint()
		_, err = c.SetBytes(q2.BytesCompressed())
		fmt.Println("PXXX rtc", hex.EncodeToString(c.Bytes()), err)
		x, err := q2.BytesX()
		fmt.Println("PXXX x", hex.EncodeToString(x), err)
	}

	gb := g.Bytes()
	offCurve := make([]byte, len(gb))
	copy(offCurve, gb)
	offCurve[len(offCurve)-1] ^= 1
	bigX := make([]byte, len(gb))
	copy(bigX, gb)
	for i := 1; i <= SIZE; i++ {
		bigX[i] = 0xff
	}
	badPrefix := make([]byte, len(gb))
	copy(badPrefix, gb)
	badPrefix[0] = 5
	short := make([]byte, len(gb)-1)
	copy(short, gb)
	shortc := make([]byte, SIZE)
	copy(shortc, g.BytesCompressed())
	bad := [][]byte{{}, {0}, {4}, {2}, {1}, short, offCurve, bigX, badPrefix, shortc}
	for i := 0; i < 8; i++ {
		cx := r.bytes(SIZE + 1)
		cx[0] = 2 + cx[0]&1
		bad = append(bad, cx)
	}
	for _, b := range bad {
		p := nistec.NewPXXXPoint()
		_, err := p.SetBytes(b)
		fmt.Println("PXXX set", len(b), hex.EncodeToString(p.Bytes()), errText(err))
	}
	p := nistec.NewPXXXPoint()
	_, err = p.ScalarBaseMult(make([]byte, SIZE-1))
	fmt.Println("PXXX short scalar", err)
}
`

const nistecProbeMain = `
func Main() {
	r := &rng{s: 0x9e3779b97f4a7c15}
	runP224(r)
	runP256(r)
	runP384(r)
	runP521(r)
	_, err := nistec.P256OrdInverse(make([]byte, 32))
	fmt.Println("P256OrdInverse", err)
}
`

// TestStdDifferentialECDH (M76 T4): crypto/ecdh against Go on X25519,
// P-256, P-384 and P-521: Go's test vectors (NIST CAVS 14.1, RFC 7748
// section 6.1) with the public keys and shared secrets, RFC 7748's
// iterated X25519 (1 and 1000 rounds), Go's invalid private and public
// keys, X25519's identity and low-order points, mismatched curves,
// pseudo-random private keys on all four curves (two parties, both
// shared secrets), Bytes round trips, Equal, Curve and String, and the
// errors.
func TestStdDifferentialECDH(t *testing.T) {
	goDiffRun(t, `package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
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

type vector struct {
	curve                         ecdh.Curve
	priv, pub, peer, shared       string
	badPrivs, badPubs             []string
}

func vectors() []vector {
	return []vector{
		{ecdh.P256(),
			"7d7dc5f71eb29ddaf80d6214632eeae03d9058af1fb6d22ed80badb62bc1a534",
			"04ead218590119e8876b29146ff89ca61770c4edbbf97d38ce385ed281d8a6b23028af61281fd35e2fa7002523acc85a429cb06ee6648325389f59edfce1405141",
			"04700c48f77f56584c5cc632ca65640db91b6bacce3a4df6b42ce7cc838833d287db71e509e3fd9b060ddb20ba5c51dcc5948d46fbf640dfe0441782cab85fa4ac",
			"46fc62106420ff012e54a434fbdd2d25ccc5852060561e68040dd7778997bd7b",
			[]string{"", "01", "01010101010101010101010101010101010101010101010101010101010101",
				"000101010101010101010101010101010101010101010101010101010101010101", strings.Repeat("01", 200),
				"0000000000000000000000000000000000000000000000000000000000000000",
				"ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551",
				"ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632552",
				"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"},
			[]string{"", "04", strings.Repeat("04", 200), "00",
				"036b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296",
				"02e2534a3532d08fbba02dde659ee62bd0031fe2db785596ef509302446b030852",
				"046b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c2964fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f6",
				"0400000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000",
				"04ffffffff00000001000000000000000000000001000000000000000000000004ba6dbc4555a7e7fa016ec431667e8521ee35afc49b265c3accbea3f7cdb70433"}},
		{ecdh.P384(),
			"3cc3122a68f0d95027ad38c067916ba0eb8c38894d22e1b15618b6818a661774ad463b205da88cf699ab4d43c9cf98a1",
			"049803807f2f6d2fd966cdd0290bd410c0190352fbec7ff6247de1302df86f25d34fe4a97bef60cff548355c015dbb3e5fba26ca69ec2f5b5d9dad20cc9da711383a9dbe34ea3fa5a2af75b46502629ad54dd8b7d73a8abb06a3a3be47d650cc99",
			"04a7c76b970c3b5fe8b05d2838ae04ab47697b9eaf52e764592efda27fe7513272734466b400091adbf2d68c58e0c50066ac68f19f2e1cb879aed43a9969b91a0839c4c38a49749b661efedf243451915ed0905a32b060992b468c64766fc8437a",
			"5f9d29dc5e31a163060356213669c8ce132e22f57c9a04f40ba7fcead493b457e5621e766c40a2e3d4d6a04b25e533f1",
			[]string{"", "01", strings.Repeat("01", 200),
				"000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000",
				"ffffffffffffffffffffffffffffffffffffffffffffffffc7634d81f4372ddf581a0db248b0a77aecec196accc52973",
				"ffffffffffffffffffffffffffffffffffffffffffffffffc7634d81f4372ddf581a0db248b0a77aecec196accc52974",
				"ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"},
			[]string{"", "04", strings.Repeat("04", 200), "00",
				"03aa87ca22be8b05378eb1c71ef320ad746e1d3b628ba79b9859f741e082542a385502f25dbf55296c3a545e3872760ab7",
				"04aa87ca22be8b05378eb1c71ef320ad746e1d3b628ba79b9859f741e082542a385502f25dbf55296c3a545e3872760ab73617de4a96262c6f5d9e98bf9292dc29f8f41dbd289a147ce9da3113b5f0b8c00a60b1ce1d7e819d7a431d7c90ea0e60",
				"04fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffeffffffff000000000000000100000001732152442fb6ee5c3e6ce1d920c059bc623563814d79042b903ce60f1d4487fccd450a86da03f3e6ed525d02017bfdb3"}},
		{ecdh.P521(),
			"017eecc07ab4b329068fba65e56a1f8890aa935e57134ae0ffcce802735151f4eac6564f6ee9974c5e6887a1fefee5743ae2241bfeb95d5ce31ddcb6f9edb4d6fc47",
			"0400602f9d0cf9e526b29e22381c203c48a886c2b0673033366314f1ffbcba240ba42f4ef38a76174635f91e6b4ed34275eb01c8467d05ca80315bf1a7bbd945f550a501b7c85f26f5d4b2d7355cf6b02117659943762b6d1db5ab4f1dbc44ce7b2946eb6c7de342962893fd387d1b73d7a8672d1f236961170b7eb3579953ee5cdc88cd2d",
			"0400685a48e86c79f0f0875f7bc18d25eb5fc8c0b07e5da4f4370f3a9490340854334b1e1b87fa395464c60626124a4e70d0f785601d37c09870ebf176666877a2046d01ba52c56fc8776d9e8f5db4f0cc27636d0b741bbe05400697942e80b739884a83bde99e0f6716939e632bc8986fa18dccd443a348b6c3e522497955a4f3c302f676",
			"005fc70477c3e63bc3954bd0df3ea0d1f41ee21746ed95fc5e1fdf90930d5e136672d72cc770742d1711c3c3a4c334a0ad9759436a4d3c5bf6e74b9578fac148c831",
			[]string{"", "01", strings.Repeat("01", 200),
				"01fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffa51868783bf2f966b7fcc0148f709a5d03bb5c9b8899c47aebb6fb71e91386409",
				"11fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffa51868783bf2f966b7fcc0148f709a5d03bb5c9b8899c47aebb6fb71e91386409",
				"03fffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff4a30d0f077e5f2cd6ff980291ee134ba0776b937113388f5d76df6e3d2270c812"},
			[]string{"", "04", "00",
				"030035b5df64ae2ac204c354b483487c9070cdc61c891c5ff39afc06c5d55541d3ceac8659e24afe3d0750e8b88e9f078af066a1d5025b08e5a5e2fbc87412871902f3",
				"0400c6858e06b70404e9cd9e3ecb662395b4429c648139053fb521f828af606b4d3dbaa14b5e77efe75928fe1dc127a2ffa8de3348b3c1856a429bf97e7e31c2e5bd66011839296a789a3bc0045c8a5fb42c7d1bd998f54449579b446817afbd17273e662c97ee72995ef42640c550b9013fad0761353c7086a272c24088be94769fd16651",
				"0402000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000100d9254fdf800496acb33790b103c5ee9fac12832fe546c632225b0f7fce3da4574b1a879b623d722fa8fc34d5fc2a8731aad691a9a8bb8b554c95a051d6aa505acf"}},
		{ecdh.X25519(),
			"77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a",
			"8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a",
			"de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f",
			"4a5d9d5ba4ce2de1728e3bf480350f25e07e21c947d19e3376f09b3c1e161742",
			[]string{"", "01", "01010101010101010101010101010101010101010101010101010101010101",
				"000101010101010101010101010101010101010101010101010101010101010101", strings.Repeat("01", 200)},
			[]string{"", "01", strings.Repeat("09", 33)}},
	}
}

func checkVector(v vector) {
	c := v.curve
	key, err := c.NewPrivateKey(unhex(v.priv))
	if err != nil {
		fmt.Println(c, "NewPrivateKey:", err)
		return
	}
	fmt.Println(c, "public ok:", bytes.Equal(key.PublicKey().Bytes(), unhex(v.pub)), "private round trip:", bytes.Equal(key.Bytes(), unhex(v.priv)))
	peer, err := c.NewPublicKey(unhex(v.peer))
	if err != nil {
		fmt.Println(c, "NewPublicKey:", err)
		return
	}
	secret, err := key.ECDH(peer)
	fmt.Println(c, "shared:", hex.EncodeToString(secret), err, bytes.Equal(secret, unhex(v.shared)))
	fmt.Println(c, "curves:", key.Curve(), peer.Curve(), fmt.Sprint(key.Curve()) == fmt.Sprint(c))
	for _, s := range v.badPrivs {
		k, err := c.NewPrivateKey(unhex(s))
		fmt.Println(c, "bad private", len(s)/2, k == nil, err)
	}
	for _, s := range v.badPubs {
		k, err := c.NewPublicKey(unhex(s))
		fmt.Println(c, "bad public", len(s)/2, k == nil, err)
	}
}

func parties(c ecdh.Curve, r *rng, size int) {
	for i := 0; i < 6; i++ {
		a, err := c.NewPrivateKey(r.bytes(size))
		if err != nil {
			fmt.Println(c, "party a:", err)
			continue
		}
		bb := r.bytes(size)
		if i == 0 {
			bb[0] = 0
		}
		b, err := c.NewPrivateKey(bb)
		if err != nil {
			fmt.Println(c, "party b:", err)
			continue
		}
		ab, err1 := a.ECDH(b.PublicKey())
		ba, err2 := b.ECDH(a.PublicKey())
		fmt.Println(c, "a", hex.EncodeToString(a.PublicKey().Bytes()))
		fmt.Println(c, "ab", hex.EncodeToString(ab), err1, bytes.Equal(ab, ba), err2)
		pub, err := c.NewPublicKey(b.PublicKey().Bytes())
		// one borrow of a key's PublicKey per statement: the result is a
		// mutable borrow of the key (GBC)
		eqB := pub.Equal(b.PublicKey())
		eqA := pub.Equal(a.PublicKey())
		fmt.Println(c, "pub round trip", err, eqB, eqA, b.Equal(a), a.Equal(a))
		pk := a.Public()
		pa, ok := pk.(*ecdh.PublicKey)
		fmt.Println(c, "Public", ok, pa.Equal(a.PublicKey()))
		priv2, err := c.NewPrivateKey(a.Bytes())
		fmt.Println(c, "priv round trip", err, priv2.Equal(a))
	}
}

func main() {
	for _, v := range vectors() {
		checkVector(v)
	}

	// RFC 7748 section 5.2: k = u = 9, iterated
	k := make([]byte, 32)
	k[0] = 9
	u := make([]byte, 32)
	copy(u, k)
	for i := 1; i <= 1000; i++ {
		priv, err := ecdh.X25519().NewPrivateKey(k)
		if err != nil {
			panic(err)
		}
		pub, err := ecdh.X25519().NewPublicKey(u)
		if err != nil {
			panic(err)
		}
		out, err := priv.ECDH(pub)
		if err != nil {
			panic(err)
		}
		u = k
		k = out
		if i == 1 || i == 1000 {
			fmt.Println("X25519 iterated", i, hex.EncodeToString(k))
		}
	}

	// low-order and identity points (Go's TestX25519Failure)
	r := &rng{s: 0x9e3779b97f4a7c15}
	scalar := r.bytes(32)
	for _, p := range []string{
		"0000000000000000000000000000000000000000000000000000000000000000",
		"e0eb7a7c3b41b8ae1656e3faf19fc46ada098deb9c32b1fd866205165f49b800",
		"0100000000000000000000000000000000000000000000000000000000000000",
	} {
		priv, _ := ecdh.X25519().NewPrivateKey(scalar)
		pub, err := ecdh.X25519().NewPublicKey(unhex(p))
		fmt.Println("X25519 low order public", err)
		secret, err := priv.ECDH(pub)
		fmt.Println("X25519 low order", secret == nil, err)
	}

	// mismatched curves
	p256, _ := ecdh.P256().NewPrivateKey(r.bytes(32))
	x, _ := ecdh.X25519().NewPrivateKey(r.bytes(32))
	p384, _ := ecdh.P384().NewPrivateKey(r.bytes(48))
	_, err := p256.ECDH(x.PublicKey())
	fmt.Println("mismatched", err)
	_, err = p384.ECDH(p256.PublicKey())
	fmt.Println("mismatched", err)
	eq := p256.PublicKey().Equal(p384.PublicKey())
	fmt.Println("mismatched Equal", p256.Equal(x), eq)

	parties(ecdh.X25519(), r, 32)
	parties(ecdh.P256(), r, 32)
	parties(ecdh.P384(), r, 48)
	parties(ecdh.P521(), r, 66)

	// GenerateKey: random keys, so only their agreement and sizes
	for _, c := range []ecdh.Curve{ecdh.X25519(), ecdh.P256(), ecdh.P384(), ecdh.P521()} {
		a, err := c.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		// (not nil: Go reads a nil reader when built without a module,
		// whose GODEBUG default is cryptocustomrand=1)
		b, err := c.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		ab, _ := a.ECDH(b.PublicKey())
		ba, _ := b.ECDH(a.PublicKey())
		fmt.Println(c, "GenerateKey", len(a.Bytes()), len(a.PublicKey().Bytes()), len(ab), bytes.Equal(ab, ba), a.Equal(b))
	}
}
`)
}
