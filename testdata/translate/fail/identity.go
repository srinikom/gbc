// flags: -rc
package main

import "fmt"

type Node struct {
	v    int
	next *Node
}

func main() {
	a := &Node{v: 1}
	b := a
	a.next = &Node{v: 2}
	fmt.Println(a == b, b.next.v) // CANNOT "GBC has no pointer identity comparison"
}
