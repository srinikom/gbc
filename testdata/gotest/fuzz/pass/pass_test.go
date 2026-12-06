package pass

import (
	"fmt"
	"testing"
)

func TestReverse(t *testing.T) {
	if Reverse("ab") != "ba" {
		t.Error("Reverse")
	}
}

// Seeds from f.Add and testdata/fuzz/FuzzReverse; the fuzz function
// uses the target's locals.
func FuzzReverse(f *testing.F) {
	seeds := []string{"hello", ""}
	for _, s := range seeds {
		f.Add(s)
	}
	verb := "reversed is"
	calls := 0
	f.Fuzz(func(t *testing.T, s string) {
		calls++
		if r := Reverse(Reverse(s)); r != s {
			t.Errorf("Reverse(Reverse(%q)) = %q", s, r)
		}
		t.Logf("%d: %q %s %q (%d seeds)", calls, s, verb, Reverse(s), len(seeds))
	})
	f.Logf("%d calls", calls)
}

// Every type a fuzz function may take.
func FuzzTypes(f *testing.F) {
	f.Add("s", []byte("by"), 1, int8(-2), int16(3), int32(-4), int64(5), uint(6), uint8(7), uint16(8), uint32(9), uint64(10), float32(0.1), 2.25, true, 'r', byte('x'))
	f.Fuzz(func(t *testing.T, s string, b []byte, i int, i8 int8, i16 int16, i32 int32, i64 int64, u uint, u8 uint8, u16 uint16, u32 uint32, u64 uint64, f32 float32, f64 float64, ok bool, r rune, c byte) {
		t.Logf("%q %q %d %d %d %d %d", s, b, i, i8, i16, i32, i64)
		t.Logf("%d %d %d %d %d %v %v %v %c %c", u, u8, u16, u32, u64, f32, f64, ok, r, c)
		b[0] = 'X' // the function owns its arguments
		t.Log(Sum(b), len(s))
	})
}

// A target without seeds runs nothing and passes.
func FuzzNoSeeds(f *testing.F) {
	f.Fuzz(func(t *testing.T, n int) {
		t.Fatal("not called")
	})
}

// A target may log before f.Fuzz; a seed may run subtests.
func FuzzHelper(f *testing.F) {
	f.Logf("target %s", f.Name())
	f.Add(uint16(3), "x")
	f.Fuzz(func(t *testing.T, n uint16, s string) {
		t.Run("sub", func(t *testing.T) {
			t.Log(n, s)
		})
	})
}

func ExampleReverse() {
	fmt.Println(Reverse("fuzz"))
	// Output: zzuf
}
