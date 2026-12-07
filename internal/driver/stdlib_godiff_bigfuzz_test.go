package driver_test

import (
	"encoding/hex"
	"testing"
)

// Fuzz targets for math/big (M73 T6): one program, built by gbc and by
// go, answers queries "KIND HEX" for Int arithmetic, Exp, ModInverse,
// GCD, ProbablyPrime and Sqrt (i), Int SetString/Text in every base (s),
// Rat arithmetic and conversions (r) and Float arithmetic, Text and
// ParseFloat (f); the two answers must be equal. Run each with
//
//	go test ./internal/driver -run '^$' -fuzz FuzzBigInt -fuzztime 60s
//
// (and FuzzBigIntText, FuzzBigRat, FuzzBigFloat).

const bigProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"math/big"
	"os"
	"strings"
)

// split copies data into n parts at offsets taken from its first bytes.
func split(data []byte, n int) [][]byte {
	var parts [][]byte
	off := 0
	for i := 0; i < n-1; i++ {
		k := 0
		if len(data) > off {
			k = int(data[off]) % (len(data) - off + 1)
		}
		parts = append(parts, append([]byte(nil), data[off:off+k]...))
		off += k
	}
	parts = append(parts, append([]byte(nil), data[off:]...))
	return parts
}

func signed(b []byte) *big.Int {
	z := new(big.Int).SetBytes(b)
	if len(b) > 0 && b[0]&1 == 1 {
		z.Neg(z)
	}
	return z
}

func ints(data []byte) {
	p := split(data, 3)
	a := signed(p[0])
	b := signed(p[1])
	m := new(big.Int).SetBytes(p[2])
	fmt.Println(new(big.Int).Add(a, b), new(big.Int).Sub(a, b), new(big.Int).Mul(a, b))
	if b.Sign() != 0 {
		q, r := new(big.Int), new(big.Int)
		q.QuoRem(a, b, r)
		fmt.Println("quorem", q, r)
		d, md := new(big.Int), new(big.Int)
		d.DivMod(a, b, md)
		fmt.Println("divmod", d, md)
	}
	fmt.Println("bits", new(big.Int).And(a, b), new(big.Int).Or(a, b), new(big.Int).Xor(a, b), new(big.Int).AndNot(a, b), new(big.Int).Not(a))
	sh := uint(len(data) % 200)
	fmt.Println("shift", new(big.Int).Lsh(a, sh), new(big.Int).Rsh(a, sh), a.Cmp(b), a.CmpAbs(b), a.BitLen(), a.TrailingZeroBits())
	z := new(big.Int).Set(a)
	z.Mul(z, z)
	z.Sub(z, b)
	fmt.Println("alias", z)
	x, y := new(big.Int), new(big.Int)
	g := new(big.Int).GCD(x, y, new(big.Int).Abs(a), new(big.Int).Abs(b))
	fmt.Println("gcd", g, x, y)
	if m.Sign() > 0 && m.BitLen() <= 4096 { // larger moduli: seconds per input
		e := new(big.Int).Abs(b)
		if e.BitLen() > 2048 {
			sh := uint(e.BitLen() - 2048)
			e.Rsh(e, sh)
		}
		fmt.Println("exp", new(big.Int).Exp(a, e, m))
		inv := new(big.Int)
		if m.Cmp(big.NewInt(1)) > 0 && new(big.Int).GCD(nil, nil, new(big.Int).Abs(a), m).Cmp(big.NewInt(1)) == 0 && a.Sign() != 0 {
			inv.ModInverse(a, m)
			fmt.Println("modinv", inv)
		}
		if m.BitLen() <= 512 {
			fmt.Println("prime", m.ProbablyPrime(10))
		}
	}
	fmt.Println("sqrt", new(big.Int).Sqrt(new(big.Int).Abs(a)))
}

func strs(data []byte) {
	s := string(data)
	for base := 0; base <= 62; base++ {
		if base == 1 {
			continue
		}
		z, ok := new(big.Int).SetString(s, base)
		if ok {
			fmt.Println(base, z.Text(base+boolInt(base == 0)*10), z.String())
		} else {
			fmt.Println(base, "fail")
		}
	}
	z := new(big.Int).SetBytes(data)
	for base := 2; base <= 62; base += 7 {
		t := z.Text(base)
		back, ok := new(big.Int).SetString(t, base)
		fmt.Println(t, ok && back.Cmp(z) == 0)
	}
}

// hugeExp reports an exponent of more than four digits (1e9999999):
// parsing it takes Go and GBC minutes, so the fuzz targets skip it.
func hugeExp(s string) bool {
	run := 0
	exp := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == 'e' || c == 'E' || c == 'p' || c == 'P':
			exp, run = true, 0
		case exp && c >= '0' && c <= '9':
			run++
			if run > 4 {
				return true
			}
		case exp && (c == '+' || c == '-' || c == '_'):
		default:
			exp, run = false, 0
		}
	}
	return false
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func rats(data []byte) {
	p := split(data, 4)
	a := new(big.Rat).SetFrac(signed(p[0]), new(big.Int).Add(new(big.Int).SetBytes(p[1]), big.NewInt(1)))
	b := new(big.Rat).SetFrac(signed(p[2]), new(big.Int).Add(new(big.Int).SetBytes(p[3]), big.NewInt(1)))
	fmt.Println(new(big.Rat).Add(a, b), new(big.Rat).Sub(a, b), new(big.Rat).Mul(a, b), a.Cmp(b))
	if b.Sign() != 0 {
		fmt.Println("quo", new(big.Rat).Quo(a, b))
	}
	f, exact := a.Float64()
	f32, exact32 := a.Float32()
	fmt.Println("float", f, exact, f32, exact32, a.FloatString(20), a.RatString())
	n, ex := a.FloatPrec()
	fmt.Println("prec", n, ex)
	if hugeExp(string(data)) {
		return
	}
	r, ok := new(big.Rat).SetString(string(data))
	if ok {
		fmt.Println("set", r)
	} else {
		fmt.Println("set fail")
	}
}

func floats(data []byte) {
	p := split(data, 2)
	prec := uint(1 + len(data)%300)
	mode := big.RoundingMode(len(data) % 6)
	a := new(big.Float).SetPrec(prec).SetMode(mode)
	a.SetInt(signed(p[0]))
	b := new(big.Float).SetPrec(prec).SetMode(mode)
	b.SetRat(new(big.Rat).SetFrac(signed(p[1]), new(big.Int).Add(new(big.Int).SetBytes(p[0]), big.NewInt(1))))
	z := new(big.Float).SetPrec(prec).SetMode(mode)
	fmt.Println("add", z.Add(a, b).Text('g', -1), z.Acc())
	fmt.Println("sub", z.Sub(a, b).Text('e', 20), z.Acc())
	fmt.Println("mul", z.Mul(a, b).Text('p', 0), z.Acc())
	if b.Sign() != 0 {
		fmt.Println("quo", z.Quo(a, b).Text('x', -1), z.Acc())
	}
	if a.Sign() > 0 {
		fmt.Println("sqrt", z.Sqrt(a).Text('f', 30))
	}
	for _, c := range []byte{'e', 'f', 'g', 'b'} {
		fmt.Println(string(c), b.Text(c, len(data)%40), b.Text(c, -1))
	}
	f, acc := b.Float64()
	fmt.Println("f64", f, acc)
	if hugeExp(string(data)) {
		return
	}
	x, base, err := big.ParseFloat(string(data), 0, prec, mode)
	if err == nil {
		fmt.Println("parse", x.Text('g', -1), base)
	} else {
		fmt.Println("parse fail")
	}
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
		case "i":
			ints(data)
		case "s":
			strs(data)
		case "r":
			rats(data)
		case "f":
			floats(data)
		}
		fmt.Println(".")
	}
}
`

func fuzzBig(f *testing.F, kind string, seeds ...string) {
	for _, s := range seeds {
		f.Add([]byte(s))
	}
	g := startCoproc(f, "big", bigProg)
	o := startGoCoproc(f, "big-go", bigProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) > 1<<12 {
			return
		}
		q := kind + " " + hex.EncodeToString(data)
		if got, want := g.ask(t, q), o.ask(t, q); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// FuzzBigInt: Int arithmetic, QuoRem/DivMod, bit operations, shifts, an
// aliased chain, GCD with cofactors, Exp, ModInverse, ProbablyPrime and
// Sqrt of operands cut from the input.
func FuzzBigInt(f *testing.F) {
	fuzzBig(f, "i", "", "\x0a\x0b\x0c\x0d\x0e\x0f\x10\x11", "\x05\xff", string(make([]byte, 300)))
}

// FuzzBigIntText: SetString of the input in bases 0 and 2..62, and
// Text/SetString round trips.
func FuzzBigIntText(f *testing.F) {
	fuzzBig(f, "s", "", "-0x1_fF", "0b101", "123456789012345678901234567890", "zZ")
}

// FuzzBigRat: Rat arithmetic, Float64/Float32, FloatString, FloatPrec
// and SetString of the input.
func FuzzBigRat(f *testing.F) {
	fuzzBig(f, "r", "", "\x01\x02\x03\x04\x05\x06", "-17/51", "1.25e-3")
}

// FuzzBigFloat: Float arithmetic at a precision and rounding mode taken
// from the input, Text in several formats, Float64 and ParseFloat.
func FuzzBigFloat(f *testing.F) {
	fuzzBig(f, "f", "", "1.5e100", "0x1p-3", "-Inf", string(make([]byte, 40)))
}
