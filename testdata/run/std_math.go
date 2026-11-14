// gocompat
package main

import (
	"fmt"
	"math"
)

func main() {
	fmt.Println(math.Sqrt(2), math.Pi, math.Floor(-2.5), math.Round(2.5), math.Round(-2.5), math.MaxInt64)
	fmt.Println(math.Inf(1), math.Inf(-1), math.IsNaN(math.NaN()), math.Max(3, 7), math.Min(-0.0, 0), math.Abs(-3.2))
	fmt.Println(math.Pow(2, 10), math.Hypot(3, 4), math.Mod(7, 3), math.Log(math.E), math.Atan2(1, 1)*4)
	fmt.Println(math.Float64bits(1.0), math.Signbit(-1), math.Copysign(3, -1), math.Trunc(-3.7), math.Ceil(1.2))
}
