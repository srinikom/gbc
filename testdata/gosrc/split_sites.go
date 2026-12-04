// Split inference (M53 T2, proposal P2; docs/design/0040-go-source-mode.md
// "Split inference"): sub-slices written through become mutable views,
// and two adjacent halves of one slice defined by one statement become
// a split, so both can be live while one is written. No directive is
// needed; the program prints what go run prints (TestSplitInference).
package main

import (
	"fmt"
	"sync"
)

// reverse swaps the ends inward, narrowing v (v mutview[int]).
func reverse(v []int) {
	for len(v) > 1 {
		n := len(v)
		lo, hi := v[:1], v[1:]
		rest, last := hi[:n-2], hi[n-2:]
		lo[0], last[0] = last[0], lo[0]
		v = rest
	}
}

// fill writes squares, one goroutine per element.
func fill(out []int) {
	var wg sync.WaitGroup
	rest := out
	i := 0
	for len(rest) > 0 {
		part, tail := rest[:1], rest[1:]
		rest = tail
		sq := i * i
		wg.Go(func() { part[0] = sq })
		i++
	}
	wg.Wait()
}

// swapHalves swaps the first and second half element by element.
func swapHalves(xs []int) {
	lo, hi := xs[:len(xs)/2], xs[len(xs)/2:]
	for i := range lo {
		lo[i], hi[i] = hi[i], lo[i]
	}
}

func main() {
	xs := []int{1, 2, 3, 4, 5, 6}
	head := xs[:2]
	head[0] = 10
	fmt.Println(xs)

	i := 3
	lo, hi := xs[:i], xs[i:]
	lo[1], hi[1] = hi[1], lo[1]
	fmt.Println(xs, len(lo), len(hi))

	a, b := xs[1:3], xs[3:5]
	a[0] += b[0]
	fmt.Println(xs)

	reverse(xs)
	fmt.Println(xs)
	swapHalves(xs)
	fmt.Println(xs)
	ys := make([]int, 5)
	fill(ys)
	fmt.Println(ys)
	// sub-slices written by copy and clear (M53 T6): mut(ys[a:b])
	copy(ys[3:], []int{7, 8})
	dst := ys[:2]
	copy(dst, []int{5, 6})
	clear(ys[1:3])
	fmt.Println(ys)
}
