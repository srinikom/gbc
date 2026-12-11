// flags: -strict
//
// A field or type //gbc:clone that never receives borrowed data is
// stale (M97 T1, docs/design/0073-borrowing-struct-shapes.md decision 2;
// -strict makes stale directives errors).
package main

import "fmt"

type U struct {
	b []byte //gbc:clone // CANNOT "stale directive //gbc:clone: U.b never stores borrowed data"
}

//gbc:clone // CANNOT "stale directive //gbc:clone: V never stores borrowed data in its slice fields"
type V struct {
	n  int
	bs []int
}

func main() {
	u := U{b: []byte("x")}
	v := V{n: 1, bs: make([]int, 2)}
	fmt.Println(len(u.b), v.n, len(v.bs))
}
