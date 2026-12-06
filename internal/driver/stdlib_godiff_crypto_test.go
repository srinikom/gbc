package driver_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
// stays suspect once it held loaded data).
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
	header := regexp.MustCompile(`^[0-9a-f]+ <([^>]+)>:$`)
	insn := regexp.MustCompile(`^\s*[0-9a-f]+:\s+(\S+)\s*(.*)$`)
	reg := regexp.MustCompile(`%([a-z0-9]+)`)
	for obj, want := range funcs {
		out, err := exec.Command("objdump", "-d", "--no-show-raw-insn", filepath.Join(work, filepath.FromSlash(obj))).Output()
		if err != nil {
			t.Fatalf("objdump %s: %v", obj, err)
		}
		seen := map[string]bool{}
		fn := ""
		var tainted map[string]bool
		var lastFlags string // the last flag-setting instruction
		for _, line := range strings.Split(string(out), "\n") {
			if m := header.FindStringSubmatch(line); m != nil {
				fn = strings.TrimSuffix(m[1], ".cold")
				seen[fn] = true
				tainted, lastFlags = map[string]bool{}, ""
				continue
			}
			loop, ok := want[fn]
			m := insn.FindStringSubmatch(line)
			if !ok || m == nil {
				continue
			}
			op, args := m[1], m[2]
			if strings.HasPrefix(op, "j") && op != "jmp" {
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
			}
			// the destination (AT&T: last operand) is tainted if any
			// source is memory or tainted
			regs := reg.FindAllStringSubmatch(args, -1)
			if len(regs) == 0 || strings.HasSuffix(strings.TrimSpace(args), ")") {
				continue // no register destination (stores, jumps)
			}
			dst := canonReg(regs[len(regs)-1][1])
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
