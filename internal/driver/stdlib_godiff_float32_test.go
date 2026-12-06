package driver_test

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
)

// float32FmtVals are the float32 values the fmt test formats: their
// shortest forms differ from their float64 widenings' (0.1, 1/3, 1e-7),
// special values, a power of two (whose shortest form searches the
// wider gap above it) and extremes.
const float32FmtVals = `float32(0.1), float32(-1.0 / 3), float32(0), float32(math.Copysign(0, -1)), float32(1e-7), float32(16777216),
		float32(math.Inf(1)), float32(math.NaN()), float32(3.4028235e38), float32(1e-45), float32(0x1p-60), float32(123456.79)`

// TestFloat32DifferentialFmt: fmt's formatting of float32 values (0056
// decision 7) with the float verbs of complexFormats as constant formats (each directive applied to every
// value), run-time formats through []any, Println, %T, %#v, %v of
// composites and named types, and the shortest forms of every float32
// in [1, 1.0001) and of every power of two and its neighbours.
func TestFloat32DifferentialFmt(t *testing.T) {
	var static, formats strings.Builder
	for _, f := range complexFormats() {
		if !strings.ContainsAny(f[len(f)-1:], "vgGeEfF") {
			continue // a verb that does not fit a float: docs/limitations.md
		}
		fmt.Fprintf(&formats, "\t%s,\n", strconv.Quote(f))
		fmt.Fprintf(&static, "\tfmt.Printf(%s, v0, v1, v2, v3, v4, v5, v6, v7, v8, v9, v10, v11)\n", strconv.Quote(strings.Repeat(f+"|", 12)+"\n"))
	}
	src := `package main

import (
	"fmt"
	"math"
	"strings"
)

type F float32

type S struct {
	A float32
	B F
	C []float32
}

var formats = []string{
` + formats.String() + `}

func main() {
	vals := []float32{` + float32FmtVals + `}
	v0, v1, v2, v3, v4, v5, v6, v7, v8, v9, v10, v11 := vals[0], vals[1], vals[2], vals[3], vals[4], vals[5], vals[6], vals[7], vals[8], vals[9], vals[10], vals[11]
` + static.String() + `
	anys := []any{v0, v1, v2, v3, v4, v5, v6, v7, v8, v9, v10, v11, F(v0)}
	for _, f := range formats {
		for i := range anys {
			fmt.Print(fmt.Sprintf(f, anys[i]), "|")
		}
		fmt.Println()
	}
	fmt.Println(v0, v1, v2, v3, v4, v5, v6, v7, v8, v9, v10, v11)
	fmt.Println(anys...)
	fmt.Printf("%T %T %#v %#v %+v %v\n", v0, F(v1), F(v1), S{v0, 2.5, vals[:3]}, S{v1, F(v4), vals[3:4]}, vals)
	fmt.Printf("%v %#v\n", map[float32]F{v0: 1, v1: 2, v6: 3, v7: 4}, map[F]bool{0.25: true})
	fmt.Printf("%6.2f|%-12.3e|%+g|%x\n", v0, v1, v2, 7)
	s := fmt.Sprint(v0, F(v1))
	fmt.Println(s, len(s))
	var b strings.Builder
	for u := math.Float32bits(1); u < math.Float32bits(1.0001); u++ {
		fmt.Fprint(&b, math.Float32frombits(u), " ")
	}
	fmt.Println(b.String())
	b.Reset()
	for e := uint32(0); e < 255; e++ {
		u := e << 23
		if e == 0 {
			u = 1
		}
		for _, d := range []uint32{u - 1, u, u + 1} {
			if d != 1<<32-1 {
				fmt.Fprint(&b, math.Float32frombits(d), " ")
			}
		}
	}
	for k := uint32(0); k < 23; k++ {
		fmt.Fprint(&b, math.Float32frombits(uint32(1)<<k), " ", -math.Float32frombits(uint32(3)<<k), " ")
	}
	fmt.Println(b.String())
}
`
	goDiffRun(t, src)
}

// float32Inputs are ParseFloat inputs: decimal and hexadecimal forms,
// values that round to even at float32's precision (17 digits around a
// tie), overflow and underflow thresholds, special values and syntax
// errors.
var float32Inputs = []string{
	"", "0", "-0", "+0", "1", "0.1", "-0.1", "3.4028235e38", "3.4028236e38", "3.40282356779733661637539395458142568448e38",
	"3.40282356779733661637539395458142568447e38", "-3.5e38", "1e39", "1e-45", "7e-46", "7.006492321624085e-46",
	"7.006492321624086e-46", "1.401298464324817e-45", "2.1e-45", "1e-46", "1.17549435e-38", "1.1754942e-38",
	"16777217", "16777219", "16777218.5", "1.00000005960464477539062", "1.00000005960464477539063",
	"0x1p-149", "0x1p-150", "0x1.8p-150", "0x1.fffffep127", "0x1.ffffffp127", "0x1p128", "0x1.000001p0",
	"0x1.0000018p0", "1_000.5", "1__0", "inf", "-Inf", "+infinity", "NaN", "nan", "1e", "1e+", ".5", "5.", "..5",
	"1.5e10", "123456789", "1e-7", "100000000000000000000000000000000000001", "0.000000000000000000000000000000000000000000000000001",
}

// TestFloat32DifferentialStrconv: strconv.FormatFloat and AppendFloat
// with bitSize 32 over formats and precisions, ParseFloat(s, 32) over
// valid and invalid inputs (values and errors), round trips, and
// math.Float32bits/Float32frombits and the float32 constants (0056
// decisions 8, 9).
func TestFloat32DifferentialStrconv(t *testing.T) {
	var in strings.Builder
	for _, s := range float32Inputs {
		fmt.Fprintf(&in, "\t%s,\n", strconv.Quote(s))
	}
	src := `package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
)

var inputs = []string{
` + in.String() + `}

func bits(f float64) uint64 {
	if f != f {
		return 0 // a NaN's bits are not specified by Go
	}
	return math.Float64bits(f)
}

func main() {
	for _, s := range inputs {
		f, err := strconv.ParseFloat(s, 32)
		fmt.Printf("%q: %v %x %v %v %v %v\n", s, f, bits(f), float32(f) == float32(f), err, errors.Is(err, strconv.ErrSyntax), errors.Is(err, strconv.ErrRange))
	}
	vals := []float32{0, float32(math.Copysign(0, -1)), 1, -1.5, 0.1, 1.0 / 3, 1e-7, 123456.79, 16777216, 3.4028235e38, 1e-45, 1.1754944e-38,
		float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN()), 2.5e-5, 1e21, 999999.94}
	for _, v := range vals {
		f := float64(v)
		for _, c := range []byte{'e', 'E', 'f', 'g', 'G', 'b'} {
			for _, prec := range []int{-1, 0, 1, 3, 8, 17} {
				fmt.Print(strconv.FormatFloat(f, c, prec, 32), " ")
			}
		}
		buf := []byte("x=")
		buf = strconv.AppendFloat(buf, f, 'g', -1, 32)
		buf = strconv.AppendFloat(buf, f, 'e', 3, 32)
		s := strconv.FormatFloat(f, 'g', -1, 32)
		back, err := strconv.ParseFloat(s, 32)
		fmt.Println(string(buf), s, back == f || f != f, err, math.Float32bits(v), math.Float32frombits(math.Float32bits(v)) == v)
	}
	fmt.Println(math.MaxFloat32, math.SmallestNonzeroFloat32, float32(math.MaxFloat32), float32(math.SmallestNonzeroFloat32))
	fmt.Println(math.Float32frombits(0x7f800000), math.Float32frombits(0x00000001), math.Float32frombits(0x3dcccccd), math.Float32bits(-0.0), math.Float32bits(float32(math.Copysign(0, -1))))
	// a float64 not representable as float32 is formatted as its float32 rounding
	fmt.Println(strconv.FormatFloat(0.1, 'g', -1, 32), strconv.FormatFloat(1e39, 'g', -1, 32), strconv.FormatFloat(1e-50, 'e', -1, 32))
}
`
	goDiffRun(t, src)
}

const float32StrconvProg = `package main

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"os"
)

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	for sc.Scan() {
		data, err := hex.DecodeString(sc.Text())
		if err != nil {
			fmt.Println(err)
			fmt.Println(".")
			continue
		}
		s := string(data)
		f, err := strconv.ParseFloat(s, 32)
		fmt.Println(f, err)
		fmt.Println(strconv.FormatFloat(f, 'g', -1, 32), strconv.FormatFloat(f, 'e', -1, 32), strconv.FormatFloat(f, 'f', -1, 32), strconv.FormatFloat(f, 'e', 5, 32))
		if len(data) >= 4 {
			u := uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24
			v := math.Float32frombits(u)
			fmt.Println(v, strconv.FormatFloat(float64(v), 'e', -1, 32), strconv.FormatFloat(float64(v), 'f', -1, 32), fmt.Sprintf("%.3g %e", v, v))
		}
		fmt.Println(".")
	}
}
`

func goFloat32StrconvAnswer(data []byte) string {
	var b strings.Builder
	s := string(data)
	f, err := strconv.ParseFloat(s, 32)
	fmt.Fprintln(&b, f, err)
	fmt.Fprintln(&b, strconv.FormatFloat(f, 'g', -1, 32), strconv.FormatFloat(f, 'e', -1, 32), strconv.FormatFloat(f, 'f', -1, 32), strconv.FormatFloat(f, 'e', 5, 32))
	if len(data) >= 4 {
		u := uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24
		v := math.Float32frombits(u)
		fmt.Fprintln(&b, v, strconv.FormatFloat(float64(v), 'e', -1, 32), strconv.FormatFloat(float64(v), 'f', -1, 32), fmt.Sprintf("%.3g %e", v, v))
	}
	return b.String()
}

// FuzzFloat32Strconv: strconv.ParseFloat(s, 32) of arbitrary text and
// FormatFloat with bitSize 32 of the result, and the shortest forms of
// the float32 whose bits are the input's first four bytes, equal Go's
// (M88 T3). Run with go test ./internal/driver -run '^$' -fuzz
// FuzzFloat32Strconv.
func FuzzFloat32Strconv(f *testing.F) {
	for _, s := range float32Inputs {
		f.Add([]byte(s))
	}
	c := startCoproc(f, "float32strconv", float32StrconvProg)
	f.Fuzz(func(t *testing.T, data []byte) {
		got := c.ask(t, hex.EncodeToString(data))
		if want := goFloat32StrconvAnswer(data); got != want {
			t.Errorf("input %q:\ngbc:\n%s\ngo:\n%s", data, got, want)
		}
	})
}

// Differential tests of float32 (M88, docs/design/0056-float32.md)
// against Go.

// float32Vals are the operands the arithmetic test combines: zeros of
// both signs, ordinary values, values next to 1, the largest and
// smallest normal and subnormal magnitudes, infinities and NaN.
const float32Vals = `[]float32{0, float32(math.Copysign(0, -1)), 1, -1, 0.5, -3, 0.1, 1.0 / 3, 16777216, 1 + 0x1p-23, 1 - 0x1p-24,
		1 + 0x1p-12, 1 + 0x1p-11, math.MaxFloat32, -math.MaxFloat32, 0x1p-126, 0x1p-149, -0x1p-148, 3e-39, 1e20, -1e-20, 7,
		float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN())}`

// TestFloat32DifferentialArith: + - * / (each rounded to float32, no
// fused multiply-add), unary minus, comparisons, conversions (float64
// and integers to float32 around rounding ties, overflow and underflow;
// float32 to integers), constant folding against the same operations at
// run time, and min/max; every result printed as the bits of its float64
// widening (exact), NaNs as NaN (their sign and payload are not
// specified by Go).
func TestFloat32DifferentialArith(t *testing.T) {
	src := `package main

import (
	"fmt"
	"math"
	"strings"
)

type F float32

func bits(f float32) string {
	if f != f {
		return "NaN"
	}
	return fmt.Sprintf("%016x", math.Float64bits(float64(f)))
}

func b64(f float64) string {
	if f != f {
		return "NaN"
	}
	return fmt.Sprintf("%016x", math.Float64bits(f))
}

func main() {
	vals := ` + float32Vals + `
	for i, x := range vals {
		fmt.Println(i, bits(x), bits(-x), bits(+x), bits(float32(F(x))), b64(float64(x)))
		var b strings.Builder
		for _, y := range vals {
			b.WriteString(bits(x * y))
			b.WriteByte(' ')
			b.WriteString(bits(x / y))
			b.WriteByte(' ')
			b.WriteString(bits(x + y))
			b.WriteByte(' ')
			b.WriteString(bits(x - y))
			b.WriteByte(' ')
			b.WriteString(bits(min(x, y)) + bits(max(x, y)))
			fmt.Fprint(&b, " ", x == y, x != y, x < y, x <= y, x > y, x >= y, "|")
		}
		fmt.Println(b.String())
	}
	// no fused multiply-add: a*b rounds before the subtraction
	a, c := float32(1+0x1p-12), float32(1+0x1p-11)
	fmt.Println(bits(a*a-c), bits(a*a+(-c)), bits((a*a)-c))
	// float64 -> float32: ties to even, overflow and underflow thresholds
	f64s := []float64{1 + 0x1p-24, 1 + 3*0x1p-24, 1 + 0x1p-24 + 0x1p-60, 1 - 0x1p-25, 0.1, -0.1, 1.0 / 3,
		math.MaxFloat32, math.MaxFloat32 * (1 + 0x1p-25), math.MaxFloat32 * (1 + 0x1p-24), math.MaxFloat32 * (1 + 0x1p-24 - 0x1p-50),
		0x1p-150, 0x1p-150 + 0x1p-200, 3 * 0x1p-150, 0x1p-149 * 1.5, -0x1p-151, 0x1p-126 * (1 - 0x1p-24), 1e-46, 1e39, -1e39,
		math.SmallestNonzeroFloat64, math.MaxFloat64, math.Inf(-1), math.NaN(), math.Copysign(0, -1)}
	for _, f := range f64s {
		fmt.Print(bits(float32(f)), " ")
	}
	fmt.Println()
	// integers -> float32
	i64s := []int64{0, 1, -1, 1<<24 + 1, 1<<24 + 3, 1<<25 + 2, 1<<25 + 6, 1<<62 + 1, -(1 << 53) - 1, math.MaxInt64, math.MinInt64, 0x7fffff80_00000000, 0x7fffff7f_ffffffff}
	for _, n := range i64s {
		fmt.Print(bits(float32(n)), bits(float32(int32(n))), bits(float32(int16(n))), bits(float32(int8(n))), " ")
	}
	fmt.Println()
	u64s := []uint64{0, 1, 1<<64 - 1, 1<<63 + 1, 1<<63 + 1<<39, 1<<63 + 1<<39 + 1, 1<<63 + 3<<39, 1<<24 + 1, math.MaxUint32, 1<<32 - 129}
	for _, n := range u64s {
		fmt.Print(bits(float32(n)), bits(float32(uint32(n))), bits(float32(uint16(n))), bits(float32(uint8(n))), bits(float32(uint(n))), " ")
	}
	fmt.Println()
	// float32 -> integers (in range: Go leaves the rest implementation-defined)
	f32s := []float32{0, 3.7, -3.7, 0.5, -0.5, 255.9, 2147483520, -2147483648, 1e9, 1e18, -1e18, 16777217, 65535.5, 127.99}
	for _, f := range f32s {
		s := fmt.Sprint(int64(f), int(f), " ")
		if f >= 0 {
			s += fmt.Sprint(uint64(f), uint(f), " ")
		}
		if f > -2147483649 && f < 2147483648 {
			s += fmt.Sprint(int32(f), " ")
		}
		if f >= 0 && f < 256 {
			s += fmt.Sprint(uint8(f), " ")
		}
		if f > -32769 && f < 32768 {
			s += fmt.Sprint(int16(f), " ")
		}
		fmt.Print(s, "|")
	}
	fmt.Println()
	// constants folded at compile time against run time
	const k1 float32 = 0.1
	const k2 = k1 * 3
	const k3 float32 = 1 << 24
	const k4 = k3 + 1
	const k5 float32 = 1.0 / 3
	const k6 = k5*3 - 1
	const k7 float32 = 0x1p-149
	const k8 = k7 / 2
	const k9 = float64(k1)
	const k10 float64 = 0.1
	const k11 = k10*3 - 0.3
	x1, x3, x5, x7 := float32(0.1), float32(1<<24), float32(1.0/3), float32(0x1p-149)
	x10 := 0.1
	fmt.Println(bits(k1), bits(k2), bits(k4), bits(k6), bits(k8), b64(k9), b64(k11))
	fmt.Println(bits(x1), bits(x1*3), bits(x3+1), bits(x5*3-1), bits(x7/2), b64(float64(x1)), b64(x10*3-0.3))
	fmt.Println(k2 == x1*3, k4 == x3+1, k6 == x5*3-1, k8 == x7/2, k11 == x10*3-0.3)
	var u F = 1.1
	u++
	u *= 3
	u -= 0.3
	u /= 7
	u--
	fmt.Println(bits(float32(u)), u, F(0.1)+0.2)
	// a float32 sum loses what a float64 sum keeps
	var s32 float32
	var s64 float64
	for i := 0; i < 1000; i++ {
		s32 += 0.001
		s64 += 0.001
	}
	fmt.Println(s32, s64, bits(s32), float32(s64) == s32)
}
`
	goDiffRun(t, src)
}
