package main

// A local holding a //gbc:weak target keeps it until the end of its
// scope, not past it (the human's decision 2026-12-06,
// docs/design/0040-go-source-mode.md T10 amendment): the Drop of each
// node prints when the last strong handle goes, so the order shows that
// the root lives through the calls made at its last use and is freed at
// the end of build's scope, before main goes on; a leaf returned to main
// lives on, and its weak parent link then reads nil (the remaining
// //gbc:weak difference from Go). Go never calls Drop, and keeps the
// parent: under go run the program prints the same lines without the
// "drop" lines and with "parent: home" instead of "parent: <nil>".

import "fmt"

type Node struct {
	Name string
	//gbc:weak
	Parent   *Node
	Children []*Node
}

//gbc:drop
func (n *Node) Drop() { fmt.Println("drop", n.Name) }

func (n *Node) Add(name string) *Node {
	c := &Node{Name: name, Parent: n}
	n.Children = append(n.Children, c)
	return c
}

func parentName(n *Node) string {
	if p := n.Parent; p != nil {
		return p.Name
	}
	return "<nil>"
}

func build() *Node {
	root := &Node{Name: "home"}
	kid := root.Add("docs")
	fmt.Println("added; parent:", parentName(kid))
	fmt.Println("end of build")
	return kid
}

func main() {
	kid := build()
	fmt.Println("back in main; parent:", parentName(kid))
	{
		local := &Node{Name: "tmp"}
		local.Add("x")
		fmt.Println("end of block")
	}
	fmt.Println("after block")
}
