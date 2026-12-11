// B2 with //gbc:clone above a use of Node, not above the store (M97 T2,
// docs/design/0073-borrowing-struct-shapes.md decision 3): the directive
// is stale, and the rejection suggests the field directive.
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
	//gbc:clone // CANNOT "stale directive //gbc:clone: it is above a use of Node, not a store into its slice fields (add //gbc:clone above field Node.Literal (line 9) instead)"
	n.Walk(func(m *Node) { // CANNOT "Node borrows and cannot be passed to or returned from a function (add //gbc:clone above field Node.Literal (line 9)"
		count += len(m.Literal)
	})
	fmt.Println(count) // 2
}
