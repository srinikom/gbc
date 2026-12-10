package main

// An in-place delete (docs/design/0072-translator-corpus-gaps-4.md
// decision 12 (B)) writes the slice: a view of it still used afterwards
// is a borrow error.

import "fmt"

type Diff struct {
	Type int
	Text string
}

func live(diffs []Diff) int {
	v := diffs[1:]
	diffs = append(diffs[:0], diffs[1:]...) // ERROR borrow "cannot assign to diffs because it is borrowed"
	return len(v) + len(diffs)
}

func main() { fmt.Println(live([]Diff{{0, "a"}, {1, "b"}})) }
