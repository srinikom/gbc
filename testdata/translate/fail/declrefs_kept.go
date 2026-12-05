// Variables declared without a value that escape, meet nil, are
// captured by a function literal or assigned in a tuple keep Go's owning
// type (docs/design/0047-deferred-references-and-held-guards.md decision
// 2), so a borrow assigned to them is the type error it was before M60.
package main

import "fmt"

func nilChecked() {
	x := 1
	var q *int
	if q == nil {
		q = &x // CANNOT "cannot use &x (type ref[int]) as type *int in assignment"
	}
	fmt.Println(*q)
}

func escapes() *int {
	x := 1
	var q *int
	q = &x // CANNOT "cannot use &x (type ref[int]) as type *int in assignment"
	return q
}

func captured() {
	x := 1
	var q *int
	q = &x // CANNOT "cannot use &x (type ref[int]) as type *int in assignment"
	f := func() { fmt.Println(*q) }
	f()
}

func pair(x *int) (*int, bool) { return x, true }

func tuple() {
	x := 1
	var q *int
	var ok bool
	q, ok = pair(&x) // CANNOT "cannot use &x (type ref[int]) as type *int in argument to pair"
	fmt.Println(*q, ok)
}

func main() {
	nilChecked()
	fmt.Println(*escapes())
	captured()
	tuple()
}
