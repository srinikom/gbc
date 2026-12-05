// gocompat

package main

// math/cmplx lowered from Go's source (docs/design/0053-complex-numbers.md
// decision 11): results that are exact in Go and GBC alike (GBC's libm
// may differ from Go's math in the last bits elsewhere), special values,
// and strconv's complex forms.

import (
	"fmt"
	"math"
	"math/cmplx"
	"strconv"
)

func main() {
	fmt.Println(cmplx.Abs(3+4i), cmplx.Abs(complex(math.Inf(-1), math.NaN())), cmplx.Sqrt(-4), cmplx.Sqrt(3+4i), cmplx.Conj(1-2i))
	fmt.Println(cmplx.Inf(), cmplx.IsInf(cmplx.Inf()), cmplx.IsNaN(cmplx.NaN()), cmplx.IsNaN(complex(math.Inf(1), math.NaN())))
	r, th := cmplx.Polar(-2)
	fmt.Println(r, th, cmplx.Phase(-1i), cmplx.Rect(2, 0), cmplx.Log(1), cmplx.Exp(0), cmplx.Pow(0, 0), cmplx.Pow(0, 2))
	fmt.Println(cmplx.Sin(0), cmplx.Cos(0), cmplx.Tanh(0), cmplx.Asin(0), cmplx.Atan(0), cmplx.Sqrt(complex(math.Inf(1), math.NaN())))
	fmt.Println(math.Sinh(0), math.Cosh(0), math.Tanh(math.Inf(-1)), math.Asinh(0), math.Acosh(1), math.Atanh(0), math.Log1p(0), math.Expm1(0))
	s, c := math.Sincos(0)
	fmt.Println(s, c, math.Sinh(710), math.IsNaN(math.Acosh(0.5)))
	z, err := strconv.ParseComplex("(3+4i)", 128)
	fmt.Println(z, err, strconv.FormatComplex(cmplx.Sqrt(z), 'f', 3, 128))
}
