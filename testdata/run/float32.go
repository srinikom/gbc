// gocompat

package main

// float32 from Go input (docs/design/0056-float32.md): constants rounded
// to float32, arithmetic rounded after each operation, special values,
// conversions, map keys and their print order, interfaces, methods on a
// named float32, generics, struct fields, arrays, slices and pointers.

import (
	"fmt"
	"math"
)

type Celsius float32

func (c Celsius) Fahrenheit() Celsius { return c*9/5 + 32 }

func (c Celsius) String() string { return fmt.Sprintf("%.1f°C", float32(c)) }

type Vec struct {
	X, Y float32
	Tag  string
}

func scale(v *Vec, k float32) {
	v.X *= k
	v.Y *= k
}

func (v Vec) Len() float32 { return float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y))) }

type Number interface {
	~int | ~float32 | ~float64
}

func Sum[T Number](xs []T) T {
	var s T
	for _, x := range xs {
		s += x
	}
	return s
}

func Max[T int | float32 | float64](a, b T) T {
	if a > b {
		return a
	}
	return b
}

const third float32 = 1.0 / 3

func main() {
	var f float32 = 0.1
	fmt.Println(f, f*3, f+0.2, float64(f), third, third*3, float64(third))
	fmt.Println(float32(16777216)+1, float32(0.1)+float32(0.2) == 0.3, 0.1+0.2 == 0.3)
	var z float32
	inf, nan := 1/z, z/z
	fmt.Println(inf, -inf, nan, -z, inf*0, inf-inf, nan != nan, math.IsInf(float64(inf), 1), math.IsNaN(float64(nan)))
	big, tiny := float32(3.4028235e38), float32(1e-45)
	fmt.Println(big, tiny, big*2, tiny/2, -tiny/2, big+1e31, big+2e31)
	c := Celsius(36.6)
	fmt.Println(c, c.Fahrenheit(), float32(c.Fahrenheit()))
	fmt.Printf("%v %s %.2f\n", c, c, float32(c))
	v := Vec{3, 4, "v"}
	scale(&v, 0.5)
	fmt.Println(v, v.Len(), v.X)
	fmt.Printf("%v %+v %#v\n", v, v, v)
	xs := []float32{0.5, -1.25, 1e-7, 3e7, 1.0 / 3}
	fmt.Println(xs, Sum(xs), Sum([]float64{0.1, 0.2}), Max(f, 0.05), Max(1.5, 2))
	pe := &xs[1]
	*pe *= 2
	xs = append(xs, *pe/3)
	fmt.Println(xs, len(xs))
	arr := [3]float32{1, 2.5, -0}
	arr[2] = -arr[2] + 1e-10
	fmt.Println(arr, arr[2] == 1e-10)
	m := map[float32]string{2: "two", 0.5: "half", -1: "minus one"}
	m[float32(math.Copysign(0, -1))] = "minus zero"
	m[0] = "zero"
	m[nan] = "nan"
	fmt.Println(len(m), m[0], m[2], m)
	var a any = f
	var b any = float64(f)
	var cc any = Celsius(1)
	fmt.Println(a, b, cc)
	vals := []any{f, float64(f), Celsius(2), 3, z}
	for i := range vals {
		switch x := vals[i].(type) {
		case float32:
			fmt.Println("float32", x)
		case float64:
			fmt.Println("float64", x)
		case Celsius:
			fmt.Println("Celsius", x)
		default:
			fmt.Println("other", x)
		}
	}
	if g, ok := a.(float32); ok {
		fmt.Println("assert", g)
	}
	n := 7
	fmt.Println(float32(n)/2, int(f*100), int32(-f*1e9), uint16(float32(65535)), float32(int64(1)<<40+1))
	fmt.Printf("%T %T %v %g %e %.3f %8.3g|%-8.2f|%+v\n", f, c, f, f*1e10, f, f, f, f, f)
	fmt.Println(min(f, 0.2, -nan), max(f, 0.2), min(float32(0), float32(math.Copysign(0, -1))))
}
