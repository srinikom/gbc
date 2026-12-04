package main

// The sorted slice is exclusively borrowed for the whole call; results of
// slices.Max/Min on non-Copy elements borrow the slice.

import (
	"slices"
	"sort"
)

func main() {
	xs := []int{3, 1, 2}
	sort.Slice(xs, func(a, b int) bool { return xs[0] < xs[b] }) // ERROR borrow "cannot borrow xs as shared because it is also borrowed as mutable"
	ss := []string{"b", "a"}
	m := slices.Max(ss)
	ss = nil // ERROR borrow "cannot assign to ss because it is borrowed"
	_ = m
	ys := []int{1}
	slices.SortFunc(ys, func(a, b int) int { // ERROR borrow "cannot borrow ys as mutable more than once at a time"
		ys = append(ys, 1)
		return 0
	})
}
