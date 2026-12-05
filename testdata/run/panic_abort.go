// panic: abort
// exit: 2
// stderr: panic: boom 42
package main

import "fmt"

type Noisy struct{ N int }

//gbc:drop
func (n *Noisy) Drop() { fmt.Println("drop must not run on abort") }

func fail(n int) {
	if n > 0 {
		panic(fmt.Sprintf("boom %d", n))
	}
}

func main() {
	x := Noisy{1}
	defer fmt.Println("deferred must not run on abort")
	fmt.Println("start", x.N)
	fail(42)
}
