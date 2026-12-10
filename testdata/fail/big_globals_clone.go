package main

// docs/design/0072-translator-corpus-gaps-4.md decision 2: a global
// named in another global's initializer is cloned only when the clone
// is exact; a struct holding a channel handle is not cloned, and the
// move out of the global stays rejected.

import "fmt"

type C struct {
	ch chan int
	n  int
}

var C0 = &C{ch: make(chan int), n: 2}

var cs = map[string]*C{"a": C0} // ERROR move "cannot move out of package-level variable C0"

func main() {
	fmt.Println(cs["a"].n)
}
