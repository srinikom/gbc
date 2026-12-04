// //gbc:result borrows(x, y) (M53 T2, proposal P4;
// docs/design/0040-go-source-mode.md "Several sources"): a result that
// borrows one of several parameters. Without the directive a and b are
// moved into fuller (Go's pointers alias); with it, each return must be
// data of a listed source, and the function names one lifetime on all
// of them, so a and b are usable again once f is no longer (TestResultBorrowsMulti checks the signature
// and runs it against go run).
package main

import "fmt"

type Shelf struct {
	items []string
	size  int
}

// fuller returns the shelf with more room used: the result borrows a
// or b.
//
//gbc:result borrows(a, b)
func fuller(a, b *Shelf) *Shelf {
	if a.size >= b.size {
		return a
	}
	return b
}

// longest returns the longer slice's tail after skip elements.
//
//gbc:result borrows(xs, ys)
func longest(xs, ys []int, skip int) []int {
	if len(xs) >= len(ys) {
		return xs[skip:]
	}
	return ys[skip:]
}

func main() {
	a := &Shelf{items: []string{"x"}, size: 1}
	b := &Shelf{items: []string{"y", "z"}, size: 2}
	f := fuller(a, b)
	f.size += 10
	fmt.Println(f.items, f.size)
	fmt.Println(a.size, b.size)

	xs := []int{1, 2, 3}
	ys := []int{4, 5}
	t := longest(xs, ys, 1)
	t[0] = 20
	fmt.Println(t)
	fmt.Println(xs, ys)
}
