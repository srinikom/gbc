package main

// The swap idiom exchanges writable places only, and only when the
// operands are exactly swapped (docs/design/0030-generic-stdlib.md
// decision 1); the borrow checker treats it as a write to both places.

import "fmt"

//gbc:param v=view
func viewSwap(v []string) {
	v[0], v[1] = v[1], v[0] // ERROR mutability "cannot assign to v[_]: v is a shared view"
}

//gbc:param p=ref q=ref
func refSwap(p, q *string) {
	*p, *q = *q, *p // ERROR mutability "cannot assign to *p, which is behind a shared reference" // ERROR mutability "cannot assign to *q, which is behind a shared reference"
}

func main() {
	xs := []string{"a", "b", "c"}
	//gbc:move
	xs[0], xs[1] = xs[1], xs[2] // ERROR move "cannot move out of element xs[_] of a slice or array"
	k := 0
	//gbc:move
	xs[k], xs[k+1] = xs[k+2], xs[k] // ERROR move "cannot move out of element xs[_] of a slice or array"
	//gbc:move
	xs[k], xs[k+1] = xs[k+1], xs[-k] // ERROR move "cannot move out of element xs[_] of a slice or array"
	ys := []string{"a", "b"}
	r := &ys[0]
	ys[0], ys[1] = ys[1], ys[0] // ERROR borrow "cannot assign to ys[_] because it is borrowed"
	fmt.Println(*r)
	a, b := "x", "y"
	pa := &a
	a, b = b, a // ERROR borrow "cannot assign to a because it is borrowed"
	fmt.Println(*pa, b)
	m := map[int]string{1: "one", 2: "two"}
	//gbc:move
	m[1], m[2] = m[2], m[1] // ERROR move "cannot move"
}
