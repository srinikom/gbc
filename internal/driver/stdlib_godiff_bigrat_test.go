package driver_test

import "testing"

// TestStdDifferentialBigRat: math/big's Rat (M73 T4) against Go's:
// arithmetic on pseudo-random fractions of up to 80 and 1000 bits,
// receiver-aliased forms, Cmp/Abs/Neg/Inv, String/RatString/
// FloatString, Float64/Float32 with exactness, FloatPrec, Num/Denom
// (also of an uninitialized Rat), SetString with fractions, decimals,
// exponents, prefixes and underscores, SetFloat64, SetFrac64, NewRat,
// MarshalText/UnmarshalText and JSON.
func TestStdDifferentialBigRat(t *testing.T) {
	src := `package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
)

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func rndInt(r *rng, bits int) *big.Int {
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

func rndRat(r *rng, bits int) *big.Rat {
	a := rndInt(r, bits)
	b := rndInt(r, bits)
	if b.Sign() == 0 {
		b.SetInt64(1)
	}
	return new(big.Rat).SetFrac(a, b)
}

func rats(r *rng, bits int) {
	x := rndRat(r, bits)
	y := rndRat(r, bits)
	fmt.Println("x", x, x.RatString(), x.FloatString(10), x.Sign(), x.IsInt())
	fmt.Println("y", y)
	fmt.Println("num", y.Num()) // Num and Denom borrow y mutably in GBC
	fmt.Println("denom", y.Denom())
	fmt.Println("add", new(big.Rat).Add(x, y))
	fmt.Println("sub", new(big.Rat).Sub(x, y))
	fmt.Println("mul", new(big.Rat).Mul(x, y))
	if y.Sign() != 0 {
		fmt.Println("quo", new(big.Rat).Quo(x, y))
	}
	fmt.Println("cmp", x.Cmp(y), new(big.Rat).Abs(x), new(big.Rat).Neg(y))
	if x.Sign() != 0 {
		fmt.Println("inv", new(big.Rat).Inv(x))
	}
	f64, exact := x.Float64()
	f32, exact32 := x.Float32()
	fmt.Println("float", f64, exact, f32, exact32)
	n, ex := x.FloatPrec()
	fmt.Println("prec", n, ex)
	z := new(big.Rat).Set(x)
	z.Add(z, z)
	z.Mul(z, y)
	fmt.Println("alias", z)
	txt, _ := x.MarshalText()
	var u big.Rat
	fmt.Println("text", string(txt), u.UnmarshalText(txt), u.Cmp(x))
}

func main() {
	r := &rng{88172645463325252}
	for i := 0; i < 30; i++ {
		rats(r, 80)
	}
	for i := 0; i < 5; i++ {
		rats(r, 1000)
	}
	for _, s := range []string{"3/4", "-17/51", "1.25", "1e10", "-2.5e-3", "0x1p-3", "1_000/3", "bad", "1/0", "0.1", "  1"} {
		x, ok := new(big.Rat).SetString(s)
		if ok {
			fmt.Println("ratset", s, x)
		} else {
			fmt.Println("ratset", s, "fail")
		}
	}
	for _, f := range []float64{0, 1, -1.5, 0.1, 1e300, 5e-324, math.Pi} {
		fmt.Println("setfloat", f, new(big.Rat).SetFloat64(f))
	}
	fmt.Println("frac64", new(big.Rat).SetFrac64(6, -4), new(big.Rat).SetInt64(7), big.NewRat(10, 4))
	var zr big.Rat
	fmt.Println("zero", zr.String(), zr.IsInt())
	fmt.Println("zerodenom", zr.Denom())
	js, _ := json.Marshal(big.NewRat(1, 3))
	fmt.Println("json", string(js))

}
`
	goDiffRun(t, src)
}

// TestStdDifferentialBigFloat: math/big's Float (M73 T4) against Go's:
// Add/Sub/Mul/Quo/Sqrt at precisions 0..1000 in every rounding mode
// with Accuracy, Text in every format with fixed and shortest
// precision, Int/Int64/Uint64/Float64/Float32/Rat with Accuracy,
// MantExp, MinPrec, SetString and ParseFloat (bases 0, 2, 16, Inf,
// errors), Inf values, 500 digits of sqrt(2), an ErrNaN panic
// recovered as big.ErrNaN, MarshalText/UnmarshalText and JSON.
func TestStdDifferentialBigFloat(t *testing.T) {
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

func rndInt(r *rng, bits int) *big.Int {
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

func rndRat(r *rng, bits int) *big.Rat {
	a := rndInt(r, bits)
	b := rndInt(r, bits)
	if b.Sign() == 0 {
		b.SetInt64(1)
	}
	return new(big.Rat).SetFrac(a, b)
}

func floats(r *rng, prec uint, mode big.RoundingMode) {
	a := new(big.Float).SetPrec(prec).SetMode(mode)
	a.SetInt(rndInt(r, 300))
	b := new(big.Float).SetPrec(prec).SetMode(mode)
	b.SetRat(rndRat(r, 100))
	fmt.Println("a", a.Text('g', 20), a.Prec(), a.Mode(), a.Acc(), a.MinPrec())
	fmt.Println("b", b.Text('e', 15), b.Acc())
	z := new(big.Float).SetPrec(prec).SetMode(mode)
	fmt.Println("add", z.Add(a, b).Text('g', 30), z.Acc())
	fmt.Println("sub", z.Sub(a, b).Text('g', 30), z.Acc())
	fmt.Println("mul", z.Mul(a, b).Text('g', 30), z.Acc())
	if b.Sign() != 0 {
		fmt.Println("quo", z.Quo(a, b).Text('g', 30), z.Acc())
	}
	fmt.Println("cmp", a.Cmp(b), a.Sign(), a.IsInt(), a.Signbit())
	s := new(big.Float).SetPrec(prec).SetMode(mode)
	if a.Sign() > 0 {
		s.Sqrt(a)
		fmt.Println("sqrt", s.Text('g', 25))
	}
	for _, f := range []byte{'e', 'E', 'f', 'g', 'G', 'b', 'p', 'x', 'X'} {
		fmt.Println("text", string(f), b.Text(f, 12), b.Text(f, -1))
	}
	i, acc := b.Int(nil)
	fmt.Println("int", i, acc)
	i64, acc := b.Int64()
	fmt.Println("int64", i64, acc)
	u64, acc := a.Uint64()
	fmt.Println("uint64", u64, acc)
	f64, acc := b.Float64()
	fmt.Println("float64", f64, acc)
	f32, acc := b.Float32()
	fmt.Println("float32", f32, acc)
	rt, acc := b.Rat(nil)
	fmt.Println("rat", rt, acc)
	var m big.Float
	exp := b.MantExp(&m)
	fmt.Println("mantexp", exp, m.Text('g', 20))
	txt, _ := b.MarshalText()
	var back big.Float
	fmt.Println("marshal", string(txt), back.UnmarshalText(txt), back.Cmp(b))
}

func main() {
	r := &rng{88172645463325252}
	modes := []big.RoundingMode{big.ToNearestEven, big.ToNearestAway, big.ToZero, big.AwayFromZero, big.ToNegativeInf, big.ToPositiveInf}
	for _, prec := range []uint{0, 1, 2, 10, 24, 53, 64, 100, 300, 1000} {
		for _, mode := range modes {
			floats(r, prec, mode)
		}
	}
	for _, s := range []string{"1.5", "-0", "+Inf", "-inf", "0x1.8p1", "1e-1000", "123456789.123456789e5", "0b101.1", "abc", "1.5e", "1_0"} {
		f, ok := new(big.Float).SetString(s)
		if ok {
			fmt.Println("floatset", s, f.Text('g', 30))
		} else {
			fmt.Println("floatset", s, "fail")
		}
		f2, b, err := big.ParseFloat(s, 0, 100, big.ToNearestEven)
		if err == nil {
			fmt.Println("parse", s, f2.Text('g', 30), b)
		} else {
			fmt.Println("parse", s, err)
		}
	}
	inf := new(big.Float).SetInf(true)
	fmt.Println("inf", inf, inf.IsInf(), inf.Sign())
	ii, acc := inf.Int(nil)
	fmt.Println("infint", ii == nil, acc)
	pi := new(big.Float).SetPrec(2000)
	pi.SetString("3.14159265358979323846264338327950288419716939937510582097494459230781640628620899862803482534211706798214808651328230664709384460955058223172535940812848111745028410270193852110555964462294895493038196")
	two := new(big.Float).SetPrec(2000).SetInt64(2)
	sq := new(big.Float).SetPrec(2000)
	sq.Sqrt(two)
	fmt.Println("sqrt2", sq.Text('f', 500))
	fmt.Println("pi", pi.Text('f', 150))
	fmt.Println("newfloat", big.NewFloat(1.5).Text('g', -1), new(big.Float).SetFloat64(0.1).Text('g', -1))
	func() {
		defer func() {
			e := recover()
			if nan, ok := e.(big.ErrNaN); ok {
				fmt.Println("nan", nan.Error())
			} else {
				fmt.Println("recovered", e)
			}
		}()
		var z big.Float
		z.Sub(new(big.Float).SetInf(false), new(big.Float).SetInf(false))
	}()
	js2, _ := json.Marshal(big.NewFloat(2.5))
	fmt.Println("json", string(js2))
}
`
	goDiffRun(t, src)
}
