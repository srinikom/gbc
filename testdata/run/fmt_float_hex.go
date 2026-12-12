// gocompat
package main

// fmt %x, %X and %b of float64, float32 and complex values, with
// precisions, widths and the +, space, 0, - and # flags (strconv's 'x' and
// 'b' formats; they printed as %g before, maintenance 2026-12-11), and
// strconv.FormatFloat/AppendFloat with 'x' and 'X' (they panicked); the
// output is Go's.

import (
	"fmt"
	"math"
	"strconv"
)

func main() {
	vals := []float64{1.5, -0.1, 0, math.Copysign(0, -1), 1e300, -1e-300, 5e-324, math.MaxFloat64, 1.0 / 3, 2, 255.9375, 0.999999999, math.NaN(), math.Inf(1), math.Inf(-1)}
	formats := []string{"%x", "%X", "%b", "%#x", "%#X", "%.0x", "%.1x", "%.3X", "%.14x", "%.20x", "%+x", "% x", "%20x", "%-20X|", "%020x", "%#.0x", "%#.3x", "%#b", "%+b"}
	for _, f := range formats {
		for _, v := range vals {
			fmt.Printf(f+" ", v)
		}
		fmt.Println()
	}
	f32s := []float32{1.5, 0.1, -3.25e-40, math.MaxFloat32, 0, 16777216}
	for _, f := range formats {
		for _, v := range f32s {
			fmt.Printf(f+" ", v)
		}
		fmt.Println()
	}
	fmt.Printf("%x %X %b %#x\n", complex(1.5, -2), complex64(complex(0.1, 3)), complex(1, 1), complex(2, 0))
	fmt.Println(fmt.Sprintf("%x|%8.2X", 1.5, 3.0))
	for _, prec := range []int{-1, 0, 2, 13, 16} {
		for _, v := range vals {
			fmt.Print(strconv.FormatFloat(v, 'x', prec, 64), " ", strconv.FormatFloat(v, 'X', prec, 32), " ")
		}
		fmt.Println()
	}
	fmt.Println(string(strconv.AppendFloat([]byte("f="), -0.1, 'x', -1, 64)))
}
