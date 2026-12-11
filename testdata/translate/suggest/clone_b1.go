// B1: a boxed borrowing struct returned from a function (blackfriday), M96 repro
// (progress/M96-corpus-triage.md): the struct borrows only through one
// slice field of copyable elements, so every rejection suggests
// //gbc:clone above that field (M97 T2, docs/design/0073-borrowing-
// struct-shapes.md decision 3); TestCloneFieldSuggestions applies it
// with gbc translate -w and runs the program against go run.
package main

import "fmt"

type Node struct {
	Literal []byte
}

func NewNode() *Node { return &Node{} }

func code(data []byte) *Node { // CANNOT "add //gbc:clone above field Node.Literal (line 12) to own copies of the slices stored into it"
	n := NewNode()
	n.Literal = data[1:3]
	return n
}

func main() {
	n := code([]byte("hello"))
	fmt.Println(string(n.Literal)) // el
}
