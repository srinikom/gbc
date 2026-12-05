// gocompat
// exit: 3
// stderr: 1 file(s) not closed
package main

// A file owned by a strong rc cycle (//gbc:shared, no //gbc:weak back
// edge) is never destroyed, so its descriptor is never closed:
// -leakcheck reports it like leaked memory (docs/design/0015-stdlib-io.md).

import (
	"fmt"
	"os"
)

//gbc:shared
type Node struct {
	f    *os.File
	next *Node
}

func main() {
	name := "leak.txt"
	f, err := os.Create(name)
	if err != nil {
		return
	}
	a := &Node{f: f}
	b := &Node{next: a}
	a.next = b
	fmt.Println("cycle holds", a.f.Name())
	os.Remove(name)
}
