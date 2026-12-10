//go:build gbc

package main

// The predeclared constraint zeroable (docs/design/0072-translator-
// corpus-gaps-4.md decision 9 (B)): a type parameter constrained by it
// stands for a type with a zero value, so make([]T, n), var z T, take
// and new are defined in the generic body; strings, slices, maps and
// structs of them satisfy it, not being copyable.

import "fmt"

func Zero[T zeroable]() T {
	var z T
	return z
}

// A comparable or copyable type parameter has a zero value.
func ZeroOf[K comparable, C copyable]() (K, C) {
	return Zero[K](), Zero[C]()
}

func Fill[T zeroable](n int, at int, v T) []T {
	out := make([]T, n)
	out[at] = v
	return out
}

func Pick[T zeroable](xs []T, i int) ([]T, T) {
	v := take(xs[i])
	return xs, v
}

type pair struct {
	name string
	tags []string
}

type Both interface {
	copyable
	zeroable
}

func Twice[T Both](x T) []T {
	out := make([]T, 2)
	out[0] = x
	out[1] = x
	return out
}

func main() {
	fmt.Printf("%q %d %v\n", Zero[string](), Zero[int](), Zero[[]int]() == nil)
	fmt.Println(Fill(3, 1, "b"), len(Fill(2, 0, []int{1})))
	ps := Fill(2, 0, pair{name: "a", tags: []string{"x"}})
	fmt.Println(ps[0].name, ps[0].tags, ps[1].name == "", len(ps[1].tags))
	m := Zero[map[string]int]()
	fmt.Println(len(m))
	xs := []string{"p", "q"}
	xs, got := Pick(xs, 0)
	fmt.Printf("%q %q\n", got, xs)
	fmt.Println(Twice(7))
	k, c := ZeroOf[string, float64]()
	fmt.Printf("%q %v\n", k, c)
}
