//go:build gbc

package main

// float32 in GBC syntax (docs/design/0056-float32.md): constants
// rounded to float32 (and typed float64 constants to float64),
// arithmetic rounded after each operation, division by zero, comparisons,
// ++ and compound assignment, conversions, map keys, boxing into any and
// type switches, generics, min/max, borrows of float32 values and
// print/println.

import "fmt"

type F float32

type Pt struct {
	x, y float32
	name string
}

const tenth float32 = 0.1
const big float32 = 1 << 24
const exact float64 = 0.1

func scale(p mut[Pt], k float32) {
	p.x *= k
	p.y *= k
}

func norm2(p ref[Pt]) float32 { return p.x*p.x + p.y*p.y }

func sum[T int | float32 | float64](xs ref[[]T]) T {
	var s T
	for _, x := range *xs {
		s += x
	}
	return s
}

func kind(x any) string {
	switch v := x.(type) {
	case float64:
		return fmt.Sprint("float64 ", v)
	case float32:
		return fmt.Sprint("float32 ", v)
	case F:
		return fmt.Sprint("F ", v)
	}
	return "other"
}

func main() {
	f := tenth
	g := f * 3
	fmt.Println(f, g, float64(f), g == 0.3, float64(tenth), big+1 == big, exact*3 == 0.3)
	var zero float32
	inf := 1 / zero
	nan := zero / zero
	fmt.Println(inf, -inf, nan, -zero, f/3, inf-inf, nan == nan, inf > 3.4e38)
	fmt.Println(f < g, f <= f, g > f, f >= g, f != g)
	h := f
	h++
	h -= 0.25
	h *= 3
	h /= 7
	fmt.Println(h)
	var x F = 2.5
	x = x*x + 1.1
	fmt.Println(x, float32(x), kind(x), kind(f), kind(exact), kind(1))
	// conversions: float64 -> float32 rounds to nearest, ties to even
	d := 1 + 0x1p-24 // a tie: rounds down to 1
	e := 1 + 0x1p-23 + 0x1p-24
	fmt.Println(float32(d), float32(e) == 1+0x1p-22, float32(1e39*d), float32(1e-46*d), float32(-1e-46*d))
	var i64 int64 = 1<<62 + 1
	var u64 uint64 = 1<<64 - 1
	var i32 int32 = 16777217
	fmt.Println(float32(i64), float32(u64), float32(i32), int32(g*100), uint8(f*2550), int64(-f*1e9))
	m := map[float32]string{0.5: "half", 1: "one"}
	m[-zero] = "minus zero"
	m[0] = "zero"
	m[nan] = "nan"
	fmt.Println(len(m), m[0], m[0.5])
	xs := []float32{1, 0.1, 0.2, 1e-8}
	fmt.Println(sum(&xs), min(f, g), max(f, g, 0.2), min(nan, f), max(-zero, zero))
	p := Pt{x: 3, y: 4, name: "p"}
	scale(mut(p), 0.5)
	fmt.Println(p.x, p.y, norm2(&p), p.name)
	fmt.Printf("%v %.3f %e %g %T %T %8.2f|%-8v|%+.1e\n", f, f, g, g, f, x, f, f, -inf)
	print(f, "\n")
	println(g, x)
}

// Equivalent Go program (go run prints the golden; print/println use
// GBC's float format, Go 1.25+ prints shortest digits:
// docs/limitations.md):
//
// package main
//
// import "fmt"
//
// type F float32
//
// type Pt struct {
// 	x, y float32
// 	name string
// }
//
// const tenth float32 = 0.1
// const big float32 = 1 << 24
// const exact float64 = 0.1
//
// func scale(p *Pt, k float32) {
// 	p.x *= k
// 	p.y *= k
// }
//
// func norm2(p *Pt) float32 { return p.x*p.x + p.y*p.y }
//
// func sum[T int | float32 | float64](xs []T) T {
// 	var s T
// 	for _, x := range xs {
// 		s += x
// 	}
// 	return s
// }
//
// func kind(x any) string {
// 	switch v := x.(type) {
// 	case float64:
// 		return fmt.Sprint("float64 ", v)
// 	case float32:
// 		return fmt.Sprint("float32 ", v)
// 	case F:
// 		return fmt.Sprint("F ", v)
// 	}
// 	return "other"
// }
//
// func main() {
// 	(the same statements, with scale(&p, 0.5), norm2(&p), sum(xs))
// }
