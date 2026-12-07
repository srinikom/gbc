// gocompat
package main

// A //gbc:weak tree built from locals that are never used again: each
// local keeps its strong handle to the end of its scope (the human's
// decision 2026-12-06, docs/design/0040-go-source-mode.md T10
// amendment), so root.Add at root's last use gets a clone of the handle
// and the parent links still read the root, as in Go. Before the
// decision, the call took root's only strong handle and path printed
// "post.md".

import "fmt"

type Node struct {
	Name string
	//gbc:weak
	Parent   *Node
	Children []*Node
}

func (n *Node) Add(name string) *Node {
	c := &Node{Name: name, Parent: n}
	n.Children = append(n.Children, c)
	return c
}

func path(n *Node) string {
	if n.Parent == nil {
		return n.Name
	}
	return path(n.Parent) + "/" + n.Name
}

// attach takes the handle as an owned parameter.
func attach(parent *Node, name string) *Node {
	return parent.Add(name)
}

func main() {
	root := &Node{Name: "home"}
	docs := root.Add("docs")
	post := docs.Add("post.md")
	fmt.Println(path(post))

	top := &Node{Name: "srv"}
	leaf := attach(top, "www")
	fmt.Println(path(leaf))
}
