package driver_test

import "testing"

// TestStdDifferentialBits: math/bits (M41 T2, Go's source) on edge
// cases and pseudo-random values, every function; Div's panics are
// recovered and printed.
func TestStdDifferentialBits(t *testing.T) {
	src := `package main

import (
	"fmt"
	"math/bits"
)

var edges = []uint64{0, 1, 2, 3, 7, 8, 0x80, 0xff, 0x100, 0x7fff, 0x8000, 0xffff, 0x10000, 0x7fffffff, 0x80000000, 0xffffffff, 1 << 32, 1<<63 - 1, 1 << 63, 1<<64 - 1, 0x0123456789abcdef, 0xfedcba9876543210}

// rng is a xorshift generator: the same values in both programs.
type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s ^= r.s << 13
	r.s ^= r.s >> 7
	r.s ^= r.s << 17
	return r.s
}

func div64(hi, lo, y uint64) (q, r uint64, msg string) {
	defer func() {
		if e := recover(); e != nil {
			msg = fmt.Sprint(e)
		}
	}()
	q, r = bits.Div64(hi, lo, y)
	return q, r, ""
}

func div32(hi, lo, y uint32) (q, r uint32, msg string) {
	defer func() {
		if e := recover(); e != nil {
			msg = fmt.Sprint(e)
		}
	}()
	q, r = bits.Div32(hi, lo, y)
	return q, r, ""
}

func main() {
	fmt.Println(bits.UintSize)
	r := rng{88172645463325252}
	var xs []uint64
	for _, e := range edges {
		xs = append(xs, e)
	}
	for i := 0; i < 300; i++ {
		v := r.next()
		xs = append(xs, v>>(v%64))
	}
	for _, x := range xs {
		u, u32, u16, u8 := uint(x), uint32(x), uint16(x), uint8(x)
		fmt.Println(bits.LeadingZeros(u), bits.LeadingZeros8(u8), bits.LeadingZeros16(u16), bits.LeadingZeros32(u32), bits.LeadingZeros64(x))
		fmt.Println(bits.TrailingZeros(u), bits.TrailingZeros8(u8), bits.TrailingZeros16(u16), bits.TrailingZeros32(u32), bits.TrailingZeros64(x))
		fmt.Println(bits.OnesCount(u), bits.OnesCount8(u8), bits.OnesCount16(u16), bits.OnesCount32(u32), bits.OnesCount64(x))
		fmt.Println(bits.Len(u), bits.Len8(u8), bits.Len16(u16), bits.Len32(u32), bits.Len64(x))
		fmt.Println(bits.Reverse(u), bits.Reverse8(u8), bits.Reverse16(u16), bits.Reverse32(u32), bits.Reverse64(x))
		fmt.Println(bits.ReverseBytes(u), bits.ReverseBytes16(u16), bits.ReverseBytes32(u32), bits.ReverseBytes64(x))
		for _, k := range []int{-65, -9, -1, 0, 1, 5, 31, 64, 100} {
			fmt.Println(bits.RotateLeft(u, k), bits.RotateLeft8(u8, k), bits.RotateLeft16(u16, k), bits.RotateLeft32(u32, k), bits.RotateLeft64(x, k))
		}
	}
	for i := 0; i+2 < len(xs); i++ {
		a, b, c := xs[i], xs[i+1], xs[i+2]
		for carry := uint64(0); carry < 2; carry++ {
			s, co := bits.Add64(a, b, carry)
			d, bo := bits.Sub64(a, b, carry)
			s32, co32 := bits.Add32(uint32(a), uint32(b), uint32(carry))
			d32, bo32 := bits.Sub32(uint32(a), uint32(b), uint32(carry))
			su, cu := bits.Add(uint(a), uint(b), uint(carry))
			du, bu := bits.Sub(uint(a), uint(b), uint(carry))
			fmt.Println(s, co, d, bo, s32, co32, d32, bo32, su, cu, du, bu)
		}
		hi, lo := bits.Mul64(a, b)
		hi32, lo32 := bits.Mul32(uint32(a), uint32(b))
		hu, lu := bits.Mul(uint(a), uint(b))
		fmt.Println(hi, lo, hi32, lo32, hu, lu)
		fmt.Println(div64(a%(c|1), b, c|1))
		fmt.Println(div64(a, b, c))
		fmt.Println(div32(uint32(a)%(uint32(c)|1), uint32(b), uint32(c)|1))
		fmt.Println(div32(uint32(a), uint32(b), uint32(c)))
		if c != 0 {
			fmt.Println(bits.Rem64(a, b, c), bits.Rem32(uint32(a), uint32(b), uint32(c)|1), bits.Rem(uint(a), uint(b), uint(c)))
		}
	}
	fmt.Println(div64(0, 1, 0))
	fmt.Println(div32(0, 1, 0))
}
`
	goDiffRun(t, src)
}
