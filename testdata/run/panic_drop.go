// exit: 2
// stderr: panic: cannot close
// stderr: fatal error: panic during cleanup (a Drop method panicked)
package main

// Destructors must not panic: a panic escaping a Drop method aborts the
// program (docs/design/0009-panics.md), also when it is not unwinding.

import "fmt"

type File struct{ name string }

//gbc:drop
func (f *File) Drop() {
	fmt.Println("closing", f.name)
	if f.name == "bad" {
		panic("cannot close " + f.name)
	}
}

func main() {
	defer fmt.Println("deferred calls do not run after the abort")
	a := File{"good"}
	b := File{"bad"}
	_, _ = a, b
	fmt.Println("end of main")
}
