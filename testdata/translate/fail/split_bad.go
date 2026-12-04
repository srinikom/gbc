// Split inference (M53 T2, P2) applies to adjacent halves defined by one
// statement; other pairs of mutable sub-slices are two mutable borrows
// of one slice, which GBC rejects.
package main

import "fmt"

func swap(a, b []int) { a[0], b[0] = b[0], a[0] }

func main() {
	xs := []int{1, 2, 3, 4, 5, 6}

	// not adjacent: a gap between the halves
	a, b := xs[:2], xs[3:] // CANNOT "define them as adjacent halves in one statement"
	a[0], b[0] = b[0], a[0]
	fmt.Println(xs)

	// two statements
	c := xs[:2]
	d := xs[2:] // CANNOT "cannot borrow xs as mutable more than once"
	c[0], d[0] = d[0], c[0]
	fmt.Println(xs)

	// call arguments
	swap(xs[:2], xs[4:]) // CANNOT "lo, hi := s[:i], s[i:]"
	fmt.Println(xs)
}
