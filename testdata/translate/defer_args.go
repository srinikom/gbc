// Deferred calls with pointer arguments and named functions as library
// callbacks (M40 T7). defer report(c) would keep c borrowed until main
// returns, so the call moves into a deferred literal (c is never
// reassigned, so it sees the value Go evaluated at the defer); a named
// function passed to slices.SortFunc, whose callback borrows its
// arguments, is passed through an adapter literal that copies them.
package main

import (
	"cmp"
	"fmt"
	"slices"
)

type counter struct {
	name string
	n    int
}

func report(c *counter, label string) {
	fmt.Println(label, c.name, c.n)
}

func bump(c *counter) {
	c.n++
}

func byLen(a, b string) int {
	return cmp.Compare(len(a), len(b))
}

func work(name string) int {
	c := &counter{name: name}
	defer report(c, "done")
	defer bump(c)
	for i := 0; i < 3; i++ {
		bump(c)
	}
	report(c, "middle")
	return c.n
}

func main() {
	fmt.Println(work("w"))
	words := []string{"peach", "fig", "banana", "kiwi"}
	slices.SortFunc(words, byLen)
	fmt.Println(words, byLen("ab", "c"))
}
