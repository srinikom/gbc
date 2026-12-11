// B2: a borrowing struct as a callback parameter (go-md2man, blackfriday), M96 repro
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

func (n *Node) set(data []byte) { n.Literal = data[1:3] }

//gbc:param visit=func(ref)
func (n *Node) Walk(visit func(n *Node)) { visit(n) }

func main() {
	n := Node{}
	n.set([]byte("hello"))
	count := 0
	n.Walk(func(m *Node) { // CANNOT "add //gbc:clone above field Node.Literal (line 12) to own copies of the slices stored into it"
		count += len(m.Literal)
	})
	fmt.Println(count) // 2
}
