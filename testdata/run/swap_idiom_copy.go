// gocompat
package main

// The swap idiom on Copy types (docs/design/0030-generic-stdlib.md
// decision 1): the result is Go's.

import "fmt"

type Point struct{ X, Y int }

// reverse returns its slice: a []T parameter is owned in GBC.
func reverse[T int | float64 | Point](xs []T) []T {
	for i, j := 0, len(xs)-1; i < j; i, j = i+1, j-1 {
		xs[i], xs[j] = xs[j], xs[i]
	}
	return xs
}

func main() {
	a, b := 1, 2
	a, b = b, a
	f, g := 0.5, 1.5
	f, g = g, f
	p, q := Point{1, 2}, Point{3, 4}
	p, q = q, p
	p.X, p.Y = p.Y, p.X
	fmt.Println(a, b, f, g, p, q)

	xs := []int{1, 2, 3, 4}
	xs[0], xs[3] = xs[3], xs[0]
	i := 2
	xs[i], xs[i] = xs[i], xs[i]
	xs = reverse(xs)
	fmt.Println(xs)

	arr := [3]Point{{1, 1}, {2, 2}, {3, 3}}
	arr[0], arr[2] = arr[2], arr[0]
	arr[1].X, arr[1].Y = arr[1].Y+1, arr[1].X
	fmt.Println(arr)
	ps := []Point{{1, 1}, {2, 2}, {3, 3}}
	ps = reverse(ps)
	fmt.Println(ps)

	fs := []float64{0.25, 0.5}
	fs = reverse(fs)
	fmt.Println(fs)
}
