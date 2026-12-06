// gocompat
package main

// append(dst, src...) of elements whose copy is exact (strings, and
// structs and arrays of strings and numbers) clones each element
// (docs/design/0066-translator-corpus-gaps-3.md decision 2): the source
// stays usable and later changes to either side are independent, as in
// Go, where strings are immutable.

import (
	"fmt"
	"sort"
)

type Operation int8

// Diff is sergi/go-diff's element type.
type Diff struct {
	Type Operation
	Text string
}

// Write is x/mod/sumdb/storage's.
type Write struct {
	Key   string
	Value string
}

type pair [2]string

func sorted(files []string) []string {
	files = append([]string(nil), files...)
	sort.Strings(files)
	return files
}

func main() {
	s := sorted([]string{"b", "c", "a"})
	files := []string{"x", "y"}
	cp := append([]string(nil), files...)
	cp[0] = "z"
	fmt.Println(s, files, cp)

	diffs := []Diff{{0, "x"}, {1, "y"}}
	out := append([]Diff{{-1, "w"}}, diffs...)
	out[1].Text = "changed"
	fmt.Println(diffs, out)

	more := append([]Diff{}, diffs[1:]...)
	fmt.Println(len(more), more[0], diffs)

	var log []Write
	batch := []Write{{"k1", "v1"}, {"k2", "v2"}}
	log = append(log, batch...)
	log = append(log, batch...)
	fmt.Println(len(log), log[3], batch)

	ps := []pair{{"a", "b"}}
	ps = append(ps, ps...)
	fmt.Println(ps)
}
