// gocompat
// exit: 2
// stderr: range function continued iteration after function for loop body returned false
package main

// The iteration protocol (docs/design/0034-iterators.md decision 4): an
// iterator that calls yield again after it returned false panics with
// Go's run-time error, recoverable like other run-time panics; the
// iterator's deferred calls run while the panic unwinds through it.

import (
	"fmt"
	"iter"
)

// ignoresFalse keeps yielding after the loop body asked it to stop.
func ignoresFalse(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		defer fmt.Println("iterator cleanup")
		for i := range n {
			yield(i)
		}
	}
}

func try() {
	defer func() {
		fmt.Println("recovered:", recover())
	}()
	for x := range ignoresFalse(5) {
		fmt.Println("got", x)
		if x == 1 {
			break
		}
	}
	fmt.Println("not reached")
}

func main() {
	try()
	for x := range ignoresFalse(3) {
		if x == 0 {
			break
		}
	}
	fmt.Println("not reached either")
}
