package main

// Two owned boxes never alias in GBC; only //gbc:shared handles compare
// by identity (docs/design/0073-borrowing-struct-shapes.md decision 5;
// with -rc or //gbc:shared on Node this program translates).

import "fmt"

type Node struct {
	v    int
	next *Node
}

func main() {
	a := &Node{v: 1}
	b := &Node{v: 1}
	a.next = &Node{v: 2}
	fmt.Println(a == b, a.next.v) // CANNOT "GBC has no pointer identity comparison for boxes, which have one owner (compare a key field instead, or mark the type //gbc:shared: shared handles compare by identity)"
}
