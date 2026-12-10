package main

// docs/design/0072-translator-corpus-gaps-4.md decision 2: only a
// temporary receiver is bound by the initializer function. A global
// initialized from a receiver-returning method on another (variable)
// receiver would borrow it: still rejected.

import "fmt"

type P struct{ n int }

func (p *P) Self() *P { return p }

var P0 = &P{n: 1}

var Q = P0.Self() // ERROR lifetime "package-level variable Q cannot hold a borrow"

func main() {
	fmt.Println(Q.n)
}
