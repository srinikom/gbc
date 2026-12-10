// gocompat

// Appending a sub-slice of a borrowed slice into a field reached
// through a pointer: the operands are evaluated into temporaries before
// the nil check of the box, and the temporary for the spread sub-slice
// holds a view, not a slice (the C did not compile; found by the M97
// draft).
package main

import "fmt"

type Node struct {
	Literal []byte
	Kids    []int
}

func text(data []byte, ks []int) *Node {
	n := &Node{}
	n.Literal = append([]byte(nil), data[1:3]...)
	n.Kids = append(n.Kids, ks[1:]...)
	return n
}

func main() {
	data := []byte("hello")
	ks := []int{1, 2, 3}
	n := text(data, ks)
	data[1] = 'X'
	ks[2] = 9
	fmt.Println(string(n.Literal), n.Kids)
	var m Node
	m.Literal = append([]byte(nil), data[0:2]...)
	fmt.Println(string(m.Literal))
}
