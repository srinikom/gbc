// B2 (progress/M96-corpus-triage.md) with //gbc:clone above the store
// only (M97 T2, docs/design/0073-borrowing-struct-shapes.md decision 3):
// the statement copies the sub-slice, Node owns its data and the
// callback takes it (TestCloneStoreSite: prints go run's 2).
package main

import "fmt"

type Node struct {
	Literal []byte
}

func (n *Node) set(data []byte) {
	//gbc:clone
	n.Literal = data[1:3]
}

//gbc:param visit=func(ref)
func (n *Node) Walk(visit func(n *Node)) { visit(n) }

func main() {
	n := Node{}
	n.set([]byte("hello"))
	count := 0
	n.Walk(func(m *Node) { // Node borrows and cannot be passed to or returned from a function
		count += len(m.Literal)
	})
	fmt.Println(count) // 2
}
