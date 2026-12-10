package driver_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gbc/internal/driver"
)

// Crypto packages (M72, docs/design/0062-crypto-primitives.md):
// differential tests against Go, and the constant-time check.

// TestStdDifferentialSubtle: crypto/subtle (M72 T1) on edge and
// pseudo-random inputs: every function, XORBytes's and
// ConstantTimeCopy's panics, WithDataIndependentTiming.
func TestStdDifferentialSubtle(t *testing.T) {
	src := `package main

import (
	"crypto/subtle"
	"fmt"
	"math"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "panic:", r)
		}
	}()
	f()
}

func main() {
	r := rng{88172645463325252}
	ints := []int{0, 1, 2, 7, -1, -5, 1 << 30, 1<<31 - 1, 1 << 31, 1 << 40, -(1 << 62), math.MaxInt64, math.MinInt64}
	for i := 0; i < 40; i++ {
		ints = append(ints, int(r.next()), int(r.next()%64))
	}
	for _, x := range ints {
		for _, y := range ints {
			fmt.Print(subtle.ConstantTimeLessOrEq(x, y), subtle.ConstantTimeSelect(x, y, 22), subtle.ConstantTimeSelect(x&1, x, y), subtle.ConstantTimeEq(int32(x), int32(y)), subtle.ConstantTimeByteEq(uint8(x), uint8(y)))
		}
		fmt.Println()
	}
	for n := 0; n < 70; n++ {
		a := make([]byte, n)
		b := make([]byte, n)
		for i := range a {
			a[i] = byte(r.next())
			b[i] = a[i]
		}
		fmt.Print(subtle.ConstantTimeCompare(a, b), " ")
		if n > 0 {
			b[int(r.next()%uint64(n))] ^= byte(1 << (r.next() % 8))
			fmt.Print(subtle.ConstantTimeCompare(a, b), subtle.ConstantTimeCompare(a, b[:n-1]), " ")
		}
		dst := make([]byte, n+3)
		k := subtle.XORBytes(dst, a, b[:n/2])
		fmt.Printf("%d %x ", k, dst)
		c := make([]byte, n)
		copy(c, a)
		subtle.ConstantTimeCopy(0, c, b)
		fmt.Printf("%x ", c)
		subtle.ConstantTimeCopy(1, c, b)
		fmt.Printf("%x\n", c)
	}
	fmt.Println(subtle.XORBytes([]byte{}, []byte{}, []byte("abc")), subtle.XORBytes(make([]byte, 1), []byte("abc"), []byte{}))
	try("short", func() { subtle.XORBytes(make([]byte, 2), []byte("abc"), []byte("abcd")) })
	try("copy", func() { subtle.ConstantTimeCopy(1, make([]byte, 3), []byte("b")) })
	ran := false
	subtle.WithDataIndependentTiming(func() { ran = true })
	fmt.Println("dit", ran)
}
`
	goDiffRun(t, src)
}

// TestConstantTimeNoBranches (0062 decision 4): the machine code gcc
// -O2 makes of crypto/internal/constanttime's exported functions (its
// helpers are static and inlined into them) and of
// crypto/subtle's scalar functions has no conditional jump at all; in
// the loops of ConstantTimeCompare and ConstantTimeCopy every
// conditional jump tests registers that never held data loaded from
// memory (lengths and counters only; a conservative check: a register
// stays suspect once it held loaded data). M76 (0077 decision 5) adds
// the curve code's selects and conditional moves (curveCTFuncs); the
// panic check after a call and the stack protector's check read no
// secret and are allowed everywhere.
func TestConstantTimeNoBranches(t *testing.T) {
	if _, err := exec.LookPath("objdump"); err != nil {
		t.Skip("objdump unavailable")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	src := `package main

import (
	"crypto/subtle"
	"fmt"
)

func main() {
	fmt.Println(subtle.ConstantTimeLessOrEq(1, 2), subtle.ConstantTimeSelect(1, 2, 3), subtle.ConstantTimeEq(3, 4), subtle.ConstantTimeByteEq(1, 1))
	a := []byte("ab")
	subtle.ConstantTimeCopy(1, a, []byte("cd"))
	fmt.Println(subtle.ConstantTimeCompare(a, []byte("cd")))
}
`
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	res := compileFixture([]string{file}, "go", false)
	if !res.OK() {
		t.Fatal(res.Diags)
	}
	work := filepath.Join(dir, "work")
	if err := driver.BuildBinary(res.Out, filepath.Join(dir, "prog"), driver.BuildOptions{Opt: "-O2", Work: work}); err != nil {
		t.Fatal(err)
	}
	funcs := map[string]map[string]bool{ // object -> function -> loop (length-only jumps allowed)
		"std/crypto/internal/constanttime/constant_time.o": {
			"F_Pcrypto_internal_constanttime__Select": false, "F_Pcrypto_internal_constanttime__ByteEq": false,
			"F_Pcrypto_internal_constanttime__Eq": false, "F_Pcrypto_internal_constanttime__LessOrEq": false},
		"std/crypto/subtle/constant_time.o": {
			"F_Pcrypto_subtle__ConstantTimeSelect": false, "F_Pcrypto_subtle__ConstantTimeByteEq": false,
			"F_Pcrypto_subtle__ConstantTimeEq": false, "F_Pcrypto_subtle__ConstantTimeLessOrEq": false},
		"std/crypto/internal/fips140/subtle/constant_time.o": {
			"F_Pcrypto_internal_fips140_subtle__ConstantTimeCompare": true, "F_Pcrypto_internal_fips140_subtle__ConstantTimeCopy": true},
	}
	noBranches(t, work, funcs)

	// the curve code (M76, 0077 decision 5), through a probe library
	// package under crypto/ (the internal packages have no public API
	// of their own yet)
	pdir := filepath.Join(dir, "ctprobe")
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pdir, "ctprobe.go"), []byte(ctProbe), 0o644); err != nil {
		t.Fatal(err)
	}
	registerProbe(t, pdir, "crypto/ctprobe")
	res2 := driver.CompileSource("main.go", []byte("package main\n\nimport \"crypto/ctprobe\"\n\nfunc main() {\n\tctprobe.Main()\n}\n"))
	if !res2.OK() {
		t.Fatal(res2.Diags)
	}
	work2 := filepath.Join(dir, "work2")
	if err := driver.BuildBinary(res2.Out, filepath.Join(dir, "prog2"), driver.BuildOptions{Opt: "-O2", Work: work2}); err != nil {
		t.Fatal(err)
	}
	noBranches(t, work2, curveCTFuncs)

	// ML-KEM's fieldReduceOnce and compress (M76 T5) are static and
	// inlined at -O2 into callers whose appends and bounds checks
	// branch on lengths; a third build of the probe with the C
	// compiler's inlining off keeps them as functions to check
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	wrapper := filepath.Join(dir, "cc-noinline")
	if err := os.WriteFile(wrapper, []byte("#!/bin/sh\nexec "+cc+" \"$@\" -fno-inline\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	work3 := filepath.Join(dir, "work3")
	if err := driver.BuildBinary(res2.Out, filepath.Join(dir, "prog3"), driver.BuildOptions{Opt: "-O2", Work: work3, CC: wrapper}); err != nil {
		t.Fatal(err)
	}
	// compress and decompress check their public shift count d (the
	// second argument, %sil; d-1 in %cl in decompress) against the
	// width, as Go's shift semantics require; with inlining d is a
	// constant
	noBranches(t, work3, map[string]map[string]bool{
		"std/crypto/internal/fips140/mlkem/field.o": {
			"F_Pcrypto_internal_fips140_mlkem__fieldReduceOnce": false,
			"F_Pcrypto_internal_fips140_mlkem__fieldAdd":        false,
			"F_Pcrypto_internal_fips140_mlkem__fieldSub":        false,
			"F_Pcrypto_internal_fips140_mlkem__compress":        false,
			"F_Pcrypto_internal_fips140_mlkem__decompress":      false},
		"std/crypto/internal/fips140/nistec/p256.o": {
			"M_Pcrypto_internal_fips140_nistec__P256Point__Select": false},
	}, "cmp $0x1f,%sil", "cmp $0x1f,%cl")
}

// curveCTFuncs are the curve code's constant-time functions (0077
// decision 5): object -> function -> loop (length-only jumps allowed).
var curveCTFuncs = map[string]map[string]bool{
	"std/crypto/internal/fips140/edwards25519/field/fe.o": {
		"M_Pcrypto_internal_fips140_edwards25519_field__Element__Select": false,
		"M_Pcrypto_internal_fips140_edwards25519_field__Element__Swap":   false},
	"std/crypto/internal/fips140/edwards25519/tables.o": {
		"M_Pcrypto_internal_fips140_edwards25519__projLookupTable__SelectInto":   true,
		"M_Pcrypto_internal_fips140_edwards25519__affineLookupTable__SelectInto": true},
	// fiatScalarCmovznzU64 is static and inlined into its callers, the
	// straight-line fiat functions
	"std/crypto/internal/fips140/edwards25519/scalar_fiat.o": {
		"F_Pcrypto_internal_fips140_edwards25519__fiatScalarAdd":            false,
		"F_Pcrypto_internal_fips140_edwards25519__fiatScalarSub":            false,
		"F_Pcrypto_internal_fips140_edwards25519__fiatScalarOpp":            false,
		"F_Pcrypto_internal_fips140_edwards25519__fiatScalarMul":            false,
		"F_Pcrypto_internal_fips140_edwards25519__fiatScalarFromMontgomery": false,
		"F_Pcrypto_internal_fips140_edwards25519__fiatScalarToMontgomery":   false},
	// ML-KEM (M76 T5): additions and subtractions of secret polynomials
	// (fieldReduceOnce inlined); fieldReduceOnce and compress themselves
	// are checked in a build without inlining (below)
	"std/crypto/internal/fips140/mlkem/field.o": {
		"F_Pcrypto_internal_fips140_mlkem__polyAdd_u005bcrypto_u002finternal_u002ffips140_u002fmlkem_u002eringElement_u005d": true,
		"F_Pcrypto_internal_fips140_mlkem__polySub_u005bcrypto_u002finternal_u002ffips140_u002fmlkem_u002eringElement_u005d": true},
	// the NIST curves (M76 T3): fiat's conditional moves (p224's and
	// p256's CmovznzU64 are inlined into Selectznz), the elements' and
	// P256Point's Select (static and inlined here: checked in the
	// build without inlining below), and the table lookups (loops over the table;
	// their n >= 16 panic check, never taken, reads only the argument;
	// the nil checks of the template curves' boxed coordinates jump to
	// the cold section)
	"std/crypto/internal/fips140/nistec/fiat/p224_fiat64*.o": {
		"F_Pcrypto_internal_fips140_nistec_fiat__p224Selectznz": false},
	"std/crypto/internal/fips140/nistec/fiat/p224.o": {"M_Pcrypto_internal_fips140_nistec_fiat__P224Element__Select": false},
	"std/crypto/internal/fips140/nistec/fiat/p256_fiat64*.o": {
		"F_Pcrypto_internal_fips140_nistec_fiat__p256Selectznz": false},
	"std/crypto/internal/fips140/nistec/fiat/p256.o": {"M_Pcrypto_internal_fips140_nistec_fiat__P256Element__Select": false},
	"std/crypto/internal/fips140/nistec/fiat/p384_fiat64*.o": {
		"F_Pcrypto_internal_fips140_nistec_fiat__p384Selectznz":  false,
		"F_Pcrypto_internal_fips140_nistec_fiat__p384CmovznzU64": false},
	"std/crypto/internal/fips140/nistec/fiat/p384.o": {"M_Pcrypto_internal_fips140_nistec_fiat__P384Element__Select": false},
	"std/crypto/internal/fips140/nistec/fiat/p521_fiat64*.o": {
		"F_Pcrypto_internal_fips140_nistec_fiat__p521Selectznz":  false,
		"F_Pcrypto_internal_fips140_nistec_fiat__p521CmovznzU64": false},
	"std/crypto/internal/fips140/nistec/fiat/p521.o": {"M_Pcrypto_internal_fips140_nistec_fiat__P521Element__Select": false},
	"std/crypto/internal/fips140/nistec/p224.o":      {"M_Pcrypto_internal_fips140_nistec__p224Table__Select": true},
	"std/crypto/internal/fips140/nistec/p384.o":      {"M_Pcrypto_internal_fips140_nistec__p384Table__Select": true},
	"std/crypto/internal/fips140/nistec/p521.o":      {"M_Pcrypto_internal_fips140_nistec__p521Table__Select": true},
	"std/crypto/internal/fips140/nistec/p256.o": {
		"M_Pcrypto_internal_fips140_nistec__p256Table__Select":       true,
		"M_Pcrypto_internal_fips140_nistec__p256AffineTable__Select": true},
}

// ctProbe calls the curve code's and ML-KEM's constant-time functions.
const ctProbe = `package ctprobe

import (
	"fmt"

	"gbc/stdlib/gosrc/crypto/internal/fips140/edwards25519"
	"gbc/stdlib/gosrc/crypto/internal/fips140/edwards25519/field"
	"gbc/stdlib/gosrc/crypto/internal/fips140/mlkem"
	"gbc/stdlib/gosrc/crypto/internal/fips140/nistec"
)

func Main() {
	a := new(field.Element).One()
	b := new(field.Element).Zero()
	c := new(field.Element)
	c.Select(a, b, 1)
	a.Swap(b, 1)
	fmt.Println(c.Equal(b))
	s := edwards25519.NewScalar()
	s.SetUniformBytes(make([]byte, 64))
	s.Add(s, s)
	s.Subtract(s, s)
	s.Negate(s)
	s.Multiply(s, s)
	fmt.Println(len(s.Bytes()))
	p := edwards25519.NewGeneratorPoint()
	q := edwards25519.NewIdentityPoint()
	q.ScalarBaseMult(s)
	q.ScalarMult(s, p)
	fmt.Println(q.Equal(p))
	var d, z [32]byte
	dk := mlkem.GenerateKeyInternal768(&d, &z)
	ek := dk.EncapsulationKey()
	k, ct := ek.EncapsulateInternal(&d)
	k2, err := dk.Decapsulate(ct)
	fmt.Println(len(k), len(k2), err)
	k32 := make([]byte, 32)
	p256 := nistec.NewP256Point()
	p256.ScalarBaseMult(k32)
	p256.ScalarMult(p256, k32)
	p224 := nistec.NewP224Point()
	p224.ScalarBaseMult(make([]byte, 28))
	p224.ScalarMult(p224, k32)
	p384 := nistec.NewP384Point()
	p384.ScalarBaseMult(make([]byte, 48))
	p384.ScalarMult(p384, k32)
	p521 := nistec.NewP521Point()
	p521.ScalarBaseMult(make([]byte, 66))
	p521.ScalarMult(p521, k32)
	fmt.Println(len(p256.Bytes()), len(p224.Bytes()), len(p384.Bytes()), len(p521.Bytes()))
}
`

// noBranches checks the machine code of funcs (object or object pattern
// -> function -> loop) in the build directory work: no conditional jump at all, or in
// a loop, conditional jumps only on registers that never held data
// loaded from memory.
//
// public lists flag-setting instructions that read only public values
// (exactly as objdump prints them); a jump after one is allowed.
func noBranches(t *testing.T, work string, funcs map[string]map[string]bool, public ...string) {
	t.Helper()
	header := regexp.MustCompile(`^[0-9a-f]+ <([^>]+)>:$`)
	insn := regexp.MustCompile(`^\s*[0-9a-f]+:\s+(\S+)\s*(.*)$`)
	reg := regexp.MustCompile(`%([a-z0-9]+)`)
	clone := regexp.MustCompile(`\.(isra|constprop|part)\.[0-9]+$`)
	for obj, want := range funcs {
		// obj may be a pattern: a large generated file is split into
		// several objects (p521_fiat64.o, p521_fiat64#2.o, ...)
		objs, _ := filepath.Glob(filepath.Join(work, filepath.FromSlash(obj)))
		if len(objs) == 0 {
			t.Fatalf("%s: no object", obj)
		}
		var out []byte
		for _, o := range objs {
			b, err := exec.Command("objdump", "-dr", "--no-show-raw-insn", o).Output()
			if err != nil {
				t.Fatalf("objdump %s: %v", o, err)
			}
			out = append(out, b...)
		}
		seen := map[string]bool{}
		fn := ""
		var tainted map[string]bool
		var lastFlags string        // the last flag-setting instruction
		var lastInsn string         // the last instruction
		gsRegs := map[string]bool{} // registers holding gbc_curgs (the goroutine state)
		lines := strings.Split(string(out), "\n")
		// coldStub: function -> addresses of jumps into its cold section
		coldStub := map[string]map[string]bool{}
		addr := regexp.MustCompile(`^\s*([0-9a-f]+):\s+jmp\s`)
		for li, line := range lines {
			if m := header.FindStringSubmatch(line); m != nil {
				fn = clone.ReplaceAllString(strings.TrimSuffix(m[1], ".cold"), "")
				continue
			}
			if m := addr.FindStringSubmatch(line); m != nil && li+1 < len(lines) && strings.Contains(lines[li+1], "R_X86_64_PC32\t.text.unlikely.") {
				if coldStub[fn] == nil {
					coldStub[fn] = map[string]bool{}
				}
				coldStub[fn][m[1]] = true
			}
		}
		fn = ""
		for li, line := range lines {
			if m := header.FindStringSubmatch(line); m != nil {
				// a GCC clone (.isra.0, .constprop.0, .part.0) is checked
				// as its function
				fn = clone.ReplaceAllString(strings.TrimSuffix(m[1], ".cold"), "")
				seen[fn] = true
				tainted, lastFlags, lastInsn, gsRegs = map[string]bool{}, "", "", map[string]bool{}
				continue
			}
			loop, ok := want[fn]
			m := insn.FindStringSubmatch(line)
			if !ok || m == nil {
				continue
			}
			op, args := m[1], m[2]
			if strings.HasPrefix(op, "R_X86_64_") {
				// a relocation: the flag test of a call's panic check
				// (cmpb $0x0,gbc_panicking_, or through the goroutine
				// state gbc_curgs when the program has goroutines)
				// reads no secret
				if strings.HasPrefix(args, "gbc_panicking_") && strings.HasPrefix(lastFlags, "cmpb $0x0,0x0(%rip)") {
					lastFlags = "panicking"
				}
				if strings.HasPrefix(args, "gbc_curgs") && strings.HasPrefix(lastInsn, "mov %fs:0x0,%") {
					gsRegs[canonReg(strings.TrimPrefix(lastInsn, "mov %fs:0x0,%"))] = true
				}
				continue
			}
			lastInsn = op + " " + args
			if strings.HasPrefix(op, "j") && op != "jmp" {
				if lastFlags == "panicking" || strings.HasPrefix(lastFlags, "sub %fs:0x28,") {
					continue // the panic check after a call; the stack protector's
				}
				if slices.Contains(public, lastFlags) {
					continue
				}
				// a jump to the function's cold section (.text.unlikely:
				// a nil-box or bounds panic, a landing pad) is taken only
				// by an operation that does not complete
				if li+1 < len(lines) && strings.Contains(lines[li+1], "R_X86_64_PC32\t.text.unlikely.") {
					continue
				}
				if f := strings.Fields(args); len(f) > 0 && coldStub[fn][f[0]] {
					continue // through a jmp into the cold section
				}
				if !loop {
					t.Errorf("%s: conditional jump: %s", fn, strings.TrimSpace(line))
					continue
				}
				if !strings.HasPrefix(lastFlags, "cmp") && !strings.HasPrefix(lastFlags, "test") && !strings.HasPrefix(lastFlags, "add") && !strings.HasPrefix(lastFlags, "sub") {
					t.Errorf("%s: conditional jump after %q: %s", fn, lastFlags, strings.TrimSpace(line))
				}
				if strings.Contains(lastFlags, "(") {
					t.Errorf("%s: conditional jump on memory (%s): %s", fn, lastFlags, strings.TrimSpace(line))
				}
				for _, r := range reg.FindAllStringSubmatch(lastFlags, -1) {
					if tainted[canonReg(r[1])] {
						t.Errorf("%s: conditional jump on data (%s): %s", fn, lastFlags, strings.TrimSpace(line))
					}
				}
				continue
			}
			if strings.HasPrefix(op, "cmp") || strings.HasPrefix(op, "test") || op == "add" || op == "sub" || strings.HasPrefix(op, "xor") || strings.HasPrefix(op, "or") || strings.HasPrefix(op, "and") {
				lastFlags = op + " " + args
				if r := strings.TrimPrefix(args, "$0x0,(%"); op == "cmpb" && r != args && gsRegs[canonReg(strings.TrimSuffix(r, ")"))] {
					lastFlags = "panicking" // the panicking flag, first in gbc_curgs
				}
			}
			// the destination (AT&T: last operand) is tainted if any
			// source is memory or tainted
			regs := reg.FindAllStringSubmatch(args, -1)
			if len(regs) == 0 || strings.HasSuffix(strings.TrimSpace(args), ")") {
				continue // no register destination (stores, jumps)
			}
			dst := canonReg(regs[len(regs)-1][1])
			if !strings.HasPrefix(op, "cmp") && !strings.HasPrefix(op, "test") {
				delete(gsRegs, dst)
			}
			src := strings.Contains(args, "(")
			for _, r := range regs[:len(regs)-1] {
				src = src || tainted[canonReg(r[1])]
			}
			if src && !strings.HasPrefix(op, "cmp") && !strings.HasPrefix(op, "test") && !strings.HasPrefix(op, "lea") {
				tainted[dst] = true
			}
		}
		for f := range want {
			if !seen[f] {
				t.Errorf("%s: function %s not found", obj, f)
			}
		}
	}
}

// canonReg names the 64-bit register of an x86-64 register name.
func canonReg(r string) string {
	switch r {
	case "eax", "ax", "al", "ah":
		return "rax"
	case "ebx", "bx", "bl", "bh":
		return "rbx"
	case "ecx", "cx", "cl", "ch":
		return "rcx"
	case "edx", "dx", "dl", "dh":
		return "rdx"
	case "esi", "si", "sil":
		return "rsi"
	case "edi", "di", "dil":
		return "rdi"
	case "ebp", "bp", "bpl":
		return "rbp"
	case "esp", "sp", "spl":
		return "rsp"
	}
	if strings.HasPrefix(r, "r") {
		return strings.TrimRight(r, "dwb")
	}
	return r
}

// TestStdDifferentialCryptoHashes: crypto/sha1, md5, sha256, sha512 and sha3
// (M72 T2) on the FIPS and RFC test strings and pseudo-random inputs of
// every length up to 300 written in pseudo-random chunks, summed midway,
// reset, cloned (hash.Cloner) and marshaled and unmarshaled midway; the
// one-shot Sum functions; SHAKE and cSHAKE read in chunks; crypto.Hash's
// sizes and names.
func TestStdDifferentialCryptoHashes(t *testing.T) {
	src := `package main

import (
	"bytes"
	"crypto"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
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

type marshaler interface {
	MarshalBinary() ([]byte, error)
	//gbc:param b=view
	UnmarshalBinary(b []byte) error
}

var vectors = []string{"", "a", "abc", "message digest", "abcdefghijklmnopqrstuvwxyz",
	"abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq",
	"abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmnhijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrst",
	"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789",
	"The quick brown fox jumps over the lazy dog"}

const nHashes = 13

func mk(i int) hash.Hash {
	switch i {
	case 0:
		return md5.New()
	case 1:
		return sha1.New()
	case 2:
		return sha256.New()
	case 3:
		return sha256.New224()
	case 4:
		return sha512.New()
	case 5:
		return sha512.New384()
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
	case 11:
		return sha3.New512()
	}
	return new(sha3.SHA3) // the zero value: SHA3-256
}

func feed(h hash.Hash, data []byte, r *rng) {
	for len(data) > 0 {
		n := int(r.next()%150) + 1
		if n > len(data) {
			n = len(data)
		}
		h.Write(data[:n])
		data = data[n:]
		switch r.next() % 7 {
		case 0:
			fmt.Printf(" mid %x", h.Sum(nil))
		case 1:
			c, err := h.(hash.Cloner).Clone()
			c.Write([]byte("clone"))
			fmt.Printf(" clone %v %x", err, c.Sum(nil))
		case 2:
			m := h.(marshaler)
			st, err := m.MarshalBinary()
			fmt.Printf(" state %d %v", len(st), err)
			if err := m.UnmarshalBinary(st); err != nil {
				fmt.Print(" unmarshal error ", err)
			}
		}
	}
}

func oneShot(data []byte) {
	fmt.Printf("%x %x %x %x\n", md5.Sum(data), sha1.Sum(data), sha256.Sum256(data), sha256.Sum224(data))
	fmt.Printf("%x %x %x %x\n", sha512.Sum512(data), sha512.Sum384(data), sha512.Sum512_224(data), sha512.Sum512_256(data))
	fmt.Printf("%x %x %x %x\n", sha3.Sum224(data), sha3.Sum256(data), sha3.Sum384(data), sha3.Sum512(data))
	fmt.Printf("%x %x\n", sha3.SumSHAKE128(data, 40), sha3.SumSHAKE256(data, 100))
}

func main() {
	for _, v := range vectors {
		oneShot([]byte(v))
	}
	oneShot(bytes.Repeat([]byte("a"), 1000000))
	r := rng{88172645463325252}
	for i := 0; i < nHashes; i++ {
		h := mk(i)
		fmt.Println(i, h.Size(), h.BlockSize())
		for n := 0; n <= 300; n += int(r.next()%7) + 1 {
			data := make([]byte, n)
			for j := range data {
				data[j] = byte(r.next())
			}
			h.Reset()
			fmt.Print(n)
			feed(h, data, &r)
			fmt.Printf(" = %x\n", h.Sum([]byte("prefix")))
		}
		h.Reset()
		fmt.Fprintf(h, "%d bottles", 99)
		k, err := io.Copy(h, strings.NewReader(strings.Repeat("xyz", 5000)))
		fmt.Printf("%d %v %x\n", k, err, h.Sum(nil))
		err = h.(marshaler).UnmarshalBinary([]byte("bad state"))
		fmt.Println(err)
	}
	// marshaled state carried to a new hash
	h := sha512.New()
	h.Write([]byte("hello, "))
	st, _ := h.(marshaler).MarshalBinary()
	h2 := sha512.New()
	fmt.Println(h2.(marshaler).UnmarshalBinary(st))
	h2.Write([]byte("world"))
	fmt.Printf("%x\n", h2.Sum(nil))
	fmt.Println(sha256.New224().(marshaler).UnmarshalBinary(st))
	// SHAKE and cSHAKE
	for i := 0; i < 6; i++ {
		x := new(sha3.SHAKE) // the zero value: SHAKE256
		switch i {
		case 0:
			x = sha3.NewSHAKE128()
		case 1:
			x = sha3.NewSHAKE256()
		case 2:
			x = sha3.NewCSHAKE128([]byte("N"), []byte("S"))
		case 3:
			x = sha3.NewCSHAKE256([]byte{}, []byte("custom"))
		case 4:
			x = sha3.NewCSHAKE128([]byte{}, []byte{})
		}
		fmt.Print(x.BlockSize())
		x.Write([]byte("shake it"))
		st, err := x.MarshalBinary()
		fmt.Print(" ", len(st), err)
		for k := 1; k < 300; k *= 3 {
			out := make([]byte, k)
			x.Read(out)
			fmt.Printf(" %x", out)
		}
		x.Reset()
		x.Write([]byte("again"))
		out := make([]byte, 16)
		x.Read(out)
		fmt.Printf(" %x\n", out)
	}
	for c := crypto.MD4; c <= crypto.BLAKE2b_512; c++ {
		fmt.Println(int(c), c, c.Size(), c.HashFunc() == c, c.Available())
		if c.Available() {
			x := c.New()
			x.Write([]byte("registered"))
			fmt.Printf("%x %d\n", x.Sum(nil), x.BlockSize())
		}
	}
	fmt.Println(crypto.Hash(99))
}
`
	goDiffRun(t, src)
}
