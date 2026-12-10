// gocompat
package main

// Changing an owned slice through a window of itself (docs/design/0072-
// translator-corpus-gaps-4.md decision 12 (B), M94 T18), in
// sergi/go-diff's shapes: diffs = append(diffs[:p+1], diffs[p+2:]...)
// (diff.go:852) and append(diffs[:p], diffs[p+1:]...) (diff.go:1050)
// delete in place, patches = append(patches[:x], append([]Patch{patch},
// patches[x:]...)...) (patch.go:548) inserts, splice's return
// slice[:end] (diff.go:65), return diffs[:len(diffs)-1] (diff.go:250)
// and patches = patches[:n] truncate; the elements own memory (Diff a
// string, Patch a []Diff). Out-of-range bounds panic with Go's
// messages. The leak check shows every removed element is destroyed
// exactly once (normal return, early exit, panic).

import (
	"fmt"
	"strings"
)

type Operation int8

type Diff struct {
	Type Operation
	Text string
}

type Patch struct {
	diffs  []Diff
	Start1 int
}

func (p Patch) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "@%d", p.Start1)
	for _, d := range p.diffs {
		fmt.Fprintf(&b, " %d%s", d.Type, d.Text)
	}
	return b.String()
}

// splice removes amount elements at index, replacing them with elements
// (go-diff's, with its copies of overlapping windows written as loops)
func splice(slice []Diff, index int, amount int, elements ...Diff) []Diff {
	if len(elements) == amount {
		copy(slice[index:], elements)
		return slice
	}
	if len(elements) < amount {
		copy(slice[index:], elements)
		d := amount - len(elements)
		for k := index + len(elements); k+d < len(slice); k++ {
			slice[k] = slice[k+d]
		}
		end := len(slice) - amount + len(elements)
		tail := slice[end:]
		for i := range tail {
			tail[i] = Diff{}
		}
		return slice[:end]
	}
	need := len(slice) - amount + len(elements)
	for len(slice) < need {
		slice = append(slice, Diff{})
	}
	d := len(elements) - amount
	for k := len(slice) - 1; k >= index+len(elements); k-- {
		slice[k] = slice[k-d]
	}
	copy(slice[index:], elements)
	return slice
}

// cleanupMerge drops empty diffs and merges equalities (go-diff's
// DiffCleanupMerge shapes)
func cleanupMerge(diffs []Diff) []Diff {
	diffs = append(diffs, Diff{0, ""}) // a dummy entry at the end
	pointer := 0
	for pointer < len(diffs) {
		if diffs[pointer].Text == "" && pointer+1 < len(diffs) {
			diffs = append(diffs[:pointer], diffs[pointer+1:]...)
		} else if pointer != 0 && diffs[pointer-1].Type == 0 && diffs[pointer].Type == 0 {
			diffs[pointer-1].Text += diffs[pointer].Text
			diffs = append(diffs[:pointer], diffs[pointer+1:]...)
		} else {
			pointer++
		}
	}
	return diffs[:len(diffs)-1] // remove the dummy entry
}

// lossless removes the diff after pointer (diff.go:852)
func lossless(diffs []Diff, pointer int) []Diff {
	diffs[pointer].Text = strings.ToUpper(diffs[pointer].Text)
	diffs = append(diffs[:pointer+1], diffs[pointer+2:]...)
	return diffs
}

// splitMax removes a big patch and inserts smaller ones (patch.go:460,
// 548)
func splitMax(patches []Patch, size int) []Patch {
	for x := 0; x < len(patches); x++ {
		if len(patches[x].diffs) <= size {
			continue
		}
		bigpatch := patches[x]
		patches = append(patches[:x], patches[x+1:]...)
		x--
		start := bigpatch.Start1
		for len(bigpatch.diffs) != 0 {
			patch := Patch{Start1: start}
			n := min(size, len(bigpatch.diffs))
			patch.diffs = append(patch.diffs, bigpatch.diffs[:n]...)
			bigpatch.diffs = bigpatch.diffs[n:]
			start += n
			x++
			patches = append(patches[:x], append([]Patch{patch}, patches[x:]...)...)
		}
	}
	return patches
}

// keep truncates patches to the first n, returning early when nothing
// is dropped
func keep(patches []Patch, n int) []Patch {
	if n >= len(patches) {
		return patches
	}
	patches = patches[:n]
	return patches
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println(name, "panic:", r)
		}
	}()
	f()
}

func main() {
	diffs := []Diff{{0, "a"}, {1, "b"}, {0, "c"}, {-1, "d"}}
	diffs = splice(diffs, 1, 2)
	fmt.Println(diffs, len(diffs))
	diffs = splice(diffs, 1, 0, Diff{1, "x"}, Diff{1, "y"})
	fmt.Println(diffs)
	diffs = splice(diffs, 0, 1, Diff{0, "z"})
	fmt.Println(diffs)
	diffs = lossless(diffs, 0)
	fmt.Println(diffs)
	fmt.Println(cleanupMerge([]Diff{{0, "a"}, {0, "b"}, {1, ""}, {1, "c"}, {0, "d"}, {0, "e"}}))

	patches := []Patch{
		{Start1: 1, diffs: []Diff{{0, "p"}}},
		{Start1: 2, diffs: []Diff{{0, "q"}, {1, "r"}, {-1, "s"}, {0, "t"}, {1, "u"}}},
		{Start1: 9, diffs: []Diff{{0, "v"}}},
	}
	patches = splitMax(patches, 2)
	fmt.Println(len(patches), patches)
	patches = keep(patches, 9)
	fmt.Println(len(patches))
	patches = keep(patches, 2)
	fmt.Println(len(patches), patches)

	try("delete", func() {
		ds := []Diff{{0, "a"}, {1, "b"}}
		p := 1
		ds = append(ds[:p+1], ds[p+2:]...)
		fmt.Println("not reached", ds)
	})
	try("insert", func() {
		ps := make([]Patch, 1, 2)
		x := 3
		ps = append(ps[:x], append([]Patch{{Start1: 7}}, ps[x:]...)...)
		fmt.Println("not reached", ps)
	})
	try("truncate", func() {
		ps := make([]Patch, 1, 2)
		n := 3
		ps = ps[:n]
		fmt.Println("not reached", ps)
	})
}
