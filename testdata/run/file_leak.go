// exit: 3
// stderr: 1 file(s) not closed
package main

// A file owned by a strong rc cycle is never destroyed, so its
// descriptor is never closed: -leakcheck reports it like leaked memory
// (docs/design/0015-stdlib-io.md).

import (
	"fmt"
	"os"
)

type Node struct {
	f    *os.File
	next rc[cell[Node]]
}

func main() {
	name := "leak.txt"
	f, err := os.Create(&name)
	if err != nil {
		return
	}
	a := rc(cell(Node{f: f}))
	b := rc(cell(Node{next: clone(a)}))
	a.BorrowMut().next = clone(b)
	fmt.Println("cycle holds", a.Borrow().f.Name())
	os.Remove(&name)
}
