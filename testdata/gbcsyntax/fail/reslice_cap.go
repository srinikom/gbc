//go:build gbc

package main

// An in-place resize up to the capacity
// (docs/design/0066-translator-corpus-gaps-3.md decision 1) needs
// elements that own nothing: a re-slice of strings, boxes or slices
// stored back into the slice, or returned from a local, is still a view.

import "fmt"

type node struct{ n int }

func names(n int) []string {
	s := make([]string, 0, 4)
	return s[:n] // ERROR type "cannot use s[:n] (type view[string]) as type []string in return statement"
}

func main() {
	s := make([]string, 1, 4)
	s = s[:cap(s)] // ERROR type "cannot use s[:cap(...)] (type view[string]) as type []string in assignment"
	ps := make([]*node, 0, 2)
	ps = ps[:2] // ERROR type "cannot use ps[:2] (type view[*node]) as type []*node in assignment"
	xs := make([][]int, 0, 2)
	xs = xs[0:1] // ERROR type "cannot use xs[0:1] (type view[[]int]) as type [][]int in assignment"
	b := make([]byte, 0, 4)
	v := b[:cap(b)] // a view: bounded by the length at run time
	fmt.Println(len(s), len(ps), len(xs), len(v), names(0))
}
