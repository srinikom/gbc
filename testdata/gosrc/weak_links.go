// //gbc:weak back pointers (M48 T10, docs/design/0040-go-source-mode.md
// decision 4): a tree whose children point to their parent and a doubly
// linked list whose nodes point to their predecessor. GBC makes Node and
// Elem shared (rc[cell[...]]) and the back pointers weak, so nothing
// leaks (TestWeakLinks runs it with -leakcheck); the output is go run's.
package main

import (
	"fmt"
	"strings"
)

type Node struct {
	name     string
	children []*Node
	//gbc:weak
	parent *Node
}

func (n *Node) Add(name string) *Node {
	kid := &Node{name: name}
	kid.parent = n
	n.children = append(n.children, kid)
	return kid
}

// Path walks the parent pointers up to the root.
func Path(n *Node) string {
	var parts []string
	for p := n; p != nil; p = p.parent {
		parts = append(parts, p.name)
	}
	return strings.Join(parts, "<")
}

type Elem struct {
	val  int
	next *Elem
	//gbc:weak
	prev *Elem
}

type List struct {
	head *Elem
	tail *Elem
}

func (l *List) Push(v int) {
	e := &Elem{val: v}
	if l.tail == nil {
		l.head = e
	} else {
		e.prev = l.tail
		l.tail.next = e
	}
	l.tail = e
}

// Backward walks from the tail along the prev pointers.
func (l *List) Backward() []int {
	var out []int
	for e := l.tail; e != nil; e = e.prev {
		out = append(out, e.val)
	}
	return out
}

func main() {
	root := &Node{name: "root"}
	a := root.Add("a")
	b := a.Add("b")
	root.Add("c")
	fmt.Println(Path(b), len(root.children), b.parent.name, root.parent == nil)
	b.parent = nil
	fmt.Println(Path(b))

	l := &List{}
	for i := 1; i <= 4; i++ {
		l.Push(i * 10)
	}
	fmt.Println(l.Backward(), l.tail.prev.val, l.head.prev == nil)
}
