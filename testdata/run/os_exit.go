// gocompat
// exit: 7
// stderr: about to exit
package main

// os.Exit exits immediately: deferred calls and destructors do not run
// and the leak check is skipped (Go); buffered output is flushed
// (docs/design/0015-stdlib-io.md).

import (
	"fmt"
	"os"
)

type R struct{ name string }

//gbc:drop
func (r *R) Drop() { fmt.Println("drop", r.name) } // never printed

func run() {
	r := R{name: "r"}
	_ = r
	box := &R{name: "boxed"}
	_ = box
	defer fmt.Println("deferred") // never printed
	fmt.Println("buffered output is flushed")
	fmt.Fprintln(os.Stderr, "about to exit")
	os.Exit(7)
}

func main() {
	run()
	fmt.Println("not reached")
}
