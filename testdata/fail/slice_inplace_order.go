package main

// The delete form append(s[:i], s[j:]...) is an in-place slices.Delete
// only when j >= i is evident (docs/design/0072-translator-corpus-
// gaps-4.md decision 12 (B)); with j < i Go duplicates elements, and the
// statement keeps GBC's rejection.

import "fmt"

type Diff struct {
	Type int
	Text string
}

func dup(diffs []Diff, i int) []Diff {
	diffs = append(diffs[:i+1], diffs[i:]...) // ERROR type "cannot append to a view: diffs[:i + 1] borrows a fixed window of a slice"
	return diffs
}

func main() { fmt.Println(dup([]Diff{{0, "a"}}, 0)) }
