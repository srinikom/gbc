package main

// A value of a type with a destructor declared without a value is not
// initialized (Go's zero value is not GBC's). Uninitialized references:
// gbcsyntax/fail/uninit_gbc.go.

import "fmt"

type H struct{ N int }

//gbc:drop
func (h *H) Drop() {}

func main() {
	var h H
	fmt.Println(h.N) // ERROR init "use of possibly uninitialized h"
}
