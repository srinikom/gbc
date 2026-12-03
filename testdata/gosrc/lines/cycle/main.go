// flags: -rc
// Two nodes pointing at each other: Go's collector frees them, GBC's
// reference counts (-rc) cannot, so AddressSanitizer reports the leak
// with the allocations' Go lines, 15 and 16 (M47 T8).
package main

import "fmt"

type Node struct {
	val  int
	next *Node
}

func main() {
	a := &Node{val: 1}
	b := &Node{val: 2, next: a}
	a.next = b
	fmt.Println(a.next.val, b.next.val)
}
