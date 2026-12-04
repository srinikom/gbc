//go:build gbc

package pass

import (
	"fmt"
	"testing"
)

// FuzzSum written in GBC: testing.F.Fuzz takes an adapter of the seed's
// T and values, which asserts each value out of the slice and clones it
// (a []byte is held as a box), followed by Go's names of the argument
// types (0040 "Fuzz targets as seed tests").
func FuzzSum(f mut[testing.F]) {
	b1 := new([]byte)
	*b1 = []byte{1, 2, 3}
	f.Add(b1, 6)
	b2 := new([]byte)
	*b2 = []byte("a")
	f.Add(b2, 97)
	f.Fuzz(func(t mut[testing.T], args ref[[]any]) {
		b := clone(*args[0].(*[]byte))
		want := *args[1].(int)
		if got := Sum(&b); got != want {
			t.Errorf(&"%s", fmt.Sprintf("Sum(%v) = %d, want %d", b, got, want))
		}
	}, "[]uint8", "int")
}
