package main

// Self-referential slice fields (M68 T9,
// docs/design/0052-owning-struct-fields.md decision 7): a three-index
// slice keeps the field a slice (Go's capacity is part of the header)
// and its rejection.

import "fmt"

type Three struct {
	out    []byte
	outbuf [8]byte
}

func (t *Three) fill(n int) { t.out = t.outbuf[0:n:n] } // CANNOT "3-index slices are not supported"

func main() {
	t := &Three{}
	t.fill(2)
	fmt.Println(len(t.out))
}
