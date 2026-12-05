// //gbc:borrows lifetime names that are not valid (M55,
// docs/design/0049-per-field-lifetimes.md decision 7).
package main

import "fmt"

//gbc:borrows k // CANNOT "//gbc:borrows: name two or more lifetimes, or none (the struct then has one)"
type One struct {
	s []byte
}

//gbc:borrows k k // CANNOT "//gbc:borrows: lifetime k named twice"
type Twice struct {
	s []byte
}

//gbc:borrows k 1v // CANNOT "//gbc:borrows: 1v is not a lifetime name"
type NotIdent struct {
	s []byte
}

type Plain struct {
	s []byte //gbc:lifetime k v // CANNOT "//gbc:lifetime: one lifetime name expected"
}

func main() {
	fmt.Println(One{}, Twice{}, NotIdent{}, Plain{})
}
