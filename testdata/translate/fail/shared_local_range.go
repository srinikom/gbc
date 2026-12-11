package main

// The address of a range variable of a shared type (docs/design/0073-
// borrowing-struct-shapes.md decision 6, M97 T5): only locals declared
// by := or var become handles; a range variable's address (one variable
// per iteration since Go 1.22) keeps the -rc error.

import "fmt"

//gbc:shared
type item struct{ n int }

func main() {
	var ps []*item
	for _, it := range []item{{1}, {2}} {
		ps = append(ps, &it) // CANNOT "-rc: cannot share the address of it; allocate the object with &item{...}"
	}
	fmt.Println(ps[0].n, ps[1].n)
}
