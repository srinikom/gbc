package driver_test

import "testing"

// TestStdDifferentialBigInt: math/big's Int (M73 T3) against Go's:
// arithmetic (Add, Sub, Mul, Quo/Rem, Div/Mod, QuoRem, DivMod) on
// pseudo-random operands of up to 70, 600 and 6000 bits (Karatsuba and
// recursive division), receiver-aliased forms (0070 decision 1), bit
// operations, GCD with cofactors, ModInverse, Exp with and without a
// modulus, Sqrt, Text/SetString in bases 2..62, SetString with
// prefixes and underscores, Bytes/SetBytes/FillBytes, MarshalText and
// JSON round trips, Jacobi, ModSqrt (the three algorithms),
// ProbablyPrime, Binomial, MulRange, 300! and Fibonacci(500).
func TestStdDifferentialBigInt(t *testing.T) {
	src := `package main

import (
	"encoding/json"
	"fmt"
	"math/big"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

// rnd returns a pseudo-random Int of up to bits bits, negative half the time.
func rnd(r *rng, bits int) *big.Int {
	n := int(r.next()%uint64(bits)) + 1
	z := new(big.Int)
	for z.BitLen() < n {
		z.Lsh(z, 64)
		w := new(big.Int).SetUint64(r.next())
		z.Or(z, w)
	}
	sh := uint(z.BitLen() - n)
	z.Rsh(z, sh)
	if r.next()%2 == 0 {
		z.Neg(z)
	}
	return z
}

func show(name string, x *big.Int) {
	fmt.Println(name, x.String())
}

func arith(r *rng, bits int) {
	a := rnd(r, bits)
	b := rnd(r, bits)
	show("a", a)
	show("b", b)
	show("add", new(big.Int).Add(a, b))
	show("sub", new(big.Int).Sub(a, b))
	show("mul", new(big.Int).Mul(a, b))
	fmt.Println("cmp", a.Cmp(b), a.CmpAbs(b), a.Sign(), b.Sign())
	if b.Sign() != 0 {
		show("quo", new(big.Int).Quo(a, b))
		show("rem", new(big.Int).Rem(a, b))
		show("div", new(big.Int).Div(a, b))
		show("mod", new(big.Int).Mod(a, b))
		q, m := new(big.Int), new(big.Int)
		q.QuoRem(a, b, m)
		show("quorem", q)
		show("quorem", m)
		q2, m2 := new(big.Int).DivMod(a, b, new(big.Int))
		show("divmod", q2)
		show("divmod", m2)
	}
	// aliased forms
	c := new(big.Int).Set(a)
	c.Add(c, c)
	show("c+c", c)
	c.Mul(c, c)
	show("c*c", c)
	c.Sub(c, b)
	show("c-b", c)
	if b.Sign() != 0 {
		c.Quo(c, b)
		show("c/b", c)
	}
	c.Abs(c)
	c.Sqrt(c)
	show("sqrt", c)
	// bit operations
	s := uint(r.next() % 130)
	show("lsh", new(big.Int).Lsh(a, s))
	show("rsh", new(big.Int).Rsh(a, s))
	show("and", new(big.Int).And(a, b))
	show("or", new(big.Int).Or(a, b))
	show("xor", new(big.Int).Xor(a, b))
	show("andnot", new(big.Int).AndNot(a, b))
	show("not", new(big.Int).Not(a))
	fmt.Println("bit", a.Bit(int(s)), a.BitLen(), a.TrailingZeroBits())
	show("setbit", new(big.Int).SetBit(a, int(s), 1-a.Bit(int(s))))
	fmt.Println("int64", a.Int64(), a.Uint64(), a.IsInt64(), a.IsUint64())
	// GCD, ModInverse, Exp
	x, y := new(big.Int), new(big.Int)
	g := new(big.Int).GCD(x, y, a, b)
	show("gcd", g)
	show("gcdx", x)
	show("gcdy", y)
	show("gcd-nil", new(big.Int).GCD(nil, nil, a, b))
	m := new(big.Int).Abs(b)
	if m.Sign() != 0 {
		if g.Cmp(big.NewInt(1)) == 0 {
			show("modinv", new(big.Int).ModInverse(a, m))
		}
		e := new(big.Int).Abs(rnd(r, 64))
		show("expmod", new(big.Int).Exp(a, e, m))
	}
	show("exp", new(big.Int).Exp(a, big.NewInt(int64(r.next()%9)), nil))
	// conversions
	for _, base := range []int{2, 3, 8, 10, 16, 36, 62} {
		t := a.Text(base)
		fmt.Println("text", base, t)
		z, ok := new(big.Int).SetString(t, base)
		fmt.Println("back", ok, z.Cmp(a))
	}
	fmt.Println("append", string(a.Append([]byte("x="), 10)))
	bs := a.Bytes()
	fmt.Printf("bytes %x\n", bs)
	show("setbytes", new(big.Int).SetBytes(bs))
	if len(bs) < 40 {
		fmt.Printf("fill %x\n", a.FillBytes(make([]byte, 40)))
	}
	txt, _ := a.MarshalText()
	fmt.Println("marshal", string(txt))
	var u big.Int
	fmt.Println(u.UnmarshalText(txt), u.Cmp(a))
	js, _ := json.Marshal(a)
	fmt.Println("json", string(js))
	var v big.Int
	fmt.Println(json.Unmarshal(js, &v), v.Cmp(a))
}

func main() {
	r := &rng{88172645463325252}
	for i := 0; i < 40; i++ {
		arith(r, 70)
	}
	for i := 0; i < 20; i++ {
		arith(r, 600)
	}
	for i := 0; i < 6; i++ {
		arith(r, 6000) // Karatsuba and recursive division
	}
	for _, s := range []string{"0x_1f", "0b1010", "0o777", "-077", "1_000_000", "12a", "", "0x", "+42", "1__0"} {
		z, ok := new(big.Int).SetString(s, 0)
		if ok {
			fmt.Println("setstring", s, z)
		} else {
			fmt.Println("setstring", s, "fail")
		}
	}
	z, ok := new(big.Int).SetString("zz", 36)
	fmt.Println(z, ok)
	// ModSqrt, Jacobi, ProbablyPrime, Binomial, MulRange
	p := big.NewInt(1000003)
	for i := int64(2); i < 30; i++ {
		x := big.NewInt(i)
		j := big.Jacobi(x, p)
		fmt.Print(j, " ")
		if j == 1 {
			fmt.Print(new(big.Int).ModSqrt(x, p), " ")
		}
	}
	fmt.Println()
	for _, q := range []int64{13, 17, 1000003} { // 3 mod 4, 5 mod 8, Tonelli-Shanks
		bq := big.NewInt(q)
		sq := new(big.Int).Mul(big.NewInt(12345), big.NewInt(12345))
		sq.Mod(sq, bq) // a square mod q (GBC's ModSqrt returns z, not nil, for a non-square)
		rt := new(big.Int).ModSqrt(sq, bq)
		chk := new(big.Int).Mul(rt, rt)
		chk.Mod(chk, bq)
		fmt.Println("modsqrt", q, sq, rt, chk.Cmp(sq))
	}
	for i := int64(0); i < 60; i++ {
		fmt.Print(big.NewInt(i).ProbablyPrime(10), " ")
	}
	fmt.Println()
	m127 := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 127), big.NewInt(1))
	fmt.Println("m127", m127.ProbablyPrime(20), new(big.Int).Add(m127, big.NewInt(2)).ProbablyPrime(20))
	fmt.Println("binomial", new(big.Int).Binomial(100, 37), new(big.Int).MulRange(10, 40))
	f := big.NewInt(1)
	for i := int64(1); i <= 300; i++ {
		bi := big.NewInt(i)
		f.Mul(f, bi)
	}
	fmt.Println("300!", f)
	fmt.Println("300!", f.Text(16))
	a, b := big.NewInt(0), big.NewInt(1)
	for i := 0; i < 500; i++ {
		a.Add(a, b)
		a, b = b, a
	}
	fmt.Println("fib", a)
}
`
	goDiffRun(t, src)
}
