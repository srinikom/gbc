package constanttime

import (
	"math"
	"math/rand"
	"testing"
)

// TestBranchFree (M72 T1): the arithmetic forms GBC uses instead of Go's
// boolToUint8 intrinsic give Go's results on edge and random inputs.
func TestBranchFree(t *testing.T) {
	b := func(c bool) int {
		if c {
			return 1
		}
		return 0
	}
	vals := []int{0, 1, -1, 2, -2, math.MaxInt64, math.MinInt64, math.MaxInt64 - 1, math.MinInt64 + 1, 1 << 31, -(1 << 31), 1<<31 - 1}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 500; i++ {
		vals = append(vals, int(r.Uint64()), r.Intn(100)-50, r.Intn(1<<31))
	}
	for _, x := range vals {
		for _, y := range vals {
			if got, want := LessOrEq(x, y), b(x <= y); got != want {
				t.Fatalf("LessOrEq(%d, %d) = %d, want %d", x, y, got, want)
			}
			if got, want := Eq(int32(x), int32(y)), b(int32(x) == int32(y)); got != want {
				t.Fatalf("Eq(%d, %d) = %d, want %d", int32(x), int32(y), got, want)
			}
		}
		want := y0(x)
		if got := Select(x, 7, 9); got != want {
			t.Fatalf("Select(%d, 7, 9) = %d, want %d", x, got, want)
		}
	}
	for x := 0; x < 256; x++ {
		for y := 0; y < 256; y++ {
			if got, want := ByteEq(uint8(x), uint8(y)), b(x == y); got != want {
				t.Fatalf("ByteEq(%d, %d) = %d, want %d", x, y, got, want)
			}
		}
	}
}

// y0 is Go's Select(v, 7, 9) for any v: 7 when v != 0.
func y0(v int) int {
	if v != 0 {
		return 7
	}
	return 9
}
