// gocompat

// Writes through a field read from a shared handle: through a
// //gbc:weak field's upgrade (blackfriday's AppendChild,
// n.LastChild.Next = child) and through a strong field, and one
// statement writing through two handles. The guard of a root read
// through a handle was hoisted with the access not rewritten, and two
// guards of one statement got the same name (found by the M97 draft).
package main

import "fmt"

type Node struct {
	Name string
	//gbc:weak
	Parent     *Node
	FirstChild *Node
	//gbc:weak
	LastChild *Node
	Next      *Node
}

func (n *Node) AppendChild(child *Node) {
	child.Parent = n
	if n.FirstChild == nil {
		n.FirstChild = child
		n.LastChild = child
		return
	}
	n.LastChild.Next = child
	n.LastChild = child
}

func main() {
	root := &Node{Name: "root"}
	for _, s := range []string{"a", "b", "c"} {
		root.AppendChild(&Node{Name: s})
	}
	for c := root.FirstChild; c != nil; c = c.Next {
		fmt.Println(c.Name, c.Parent.Name)
	}
	root.FirstChild.Next.Name = "B"
	first, last := root.FirstChild, root.FirstChild.Next.Next
	first.Name, last.Name = "A", "C"
	for c := root.FirstChild; c != nil; c = c.Next {
		fmt.Println(c.Name)
	}
}
