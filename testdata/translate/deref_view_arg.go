// *p passed where a view is inferred (M53 T6 regression): the
// translator wrote *p[:], which slices p and then dereferences, instead
// of (*p)[:].
package main

import "fmt"

func elem(xs []int) *int { return &xs[0] }

func sum(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

func bump(xs []int) {
	for i := range xs {
		xs[i]++
	}
}

func main() {
	v := []int{1, 2}
	m := &v
	r := elem(*m)
	fmt.Println(*r, sum(*m))
	bump(*m)
	*m = append(*m, 3)
	fmt.Println(v)
}
