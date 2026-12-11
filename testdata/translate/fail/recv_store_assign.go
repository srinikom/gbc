package main

// A receiver assigned into a pointer field (blackfriday's
// Node.AppendChild, child.Parent = n; M97 T8): only a struct literal
// storing the receiver makes the field a borrow (0073 decision 7); an
// assignment keeps the owning store and its diagnostic, so a tree with
// parent pointers keeps 0040's //gbc:shared route, and a struct that
// also borrows through slices keeps its //gbc:clone suggestions.

import "fmt"

type Node struct {
	Parent *Node
	Name   string
}

func (n *Node) AppendChild(child *Node) {
	child.Parent = n // CANNOT "cannot use n (type ref[Node]) as type *Node in assignment"
}

func main() {
	root := &Node{Name: "root"}
	c := &Node{Name: "c"}
	root.AppendChild(c)
	fmt.Println(c.Parent.Name)
}
