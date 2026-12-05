// The checker's move advice names GBC syntax (take(...), clone(...),
// &x); Go input gets the Go-side fix instead: a //gbc:take or
// //gbc:clone directive, or removing a //gbc:move (M53 T8 finding).
package main

import "fmt"

type Node struct {
	V    int
	Next *Node
}

type List struct{ head *Node }

func (l *List) Pop() *Node {
	n := l.head // CANNOT "cannot move out of l.head, which is behind a reference (//gbc:take on the statement leaves a zero value, //gbc:clone copies it)"
	return n
}

func (l *List) Head() *Node {
	//gbc:move
	return l.head // CANNOT "cannot move out of l.head, which is behind a reference (write //gbc:take instead of //gbc:move to leave a zero value, or remove //gbc:move to copy it) (//gbc:move)"
}

func first(xs []string) string {
	//gbc:move
	return xs[0] // CANNOT "cannot move out of xs[_], which is behind a view (write //gbc:take instead of //gbc:move to leave a zero value, or remove //gbc:move to copy it)"
}

var Name = "gbc"

func steal() string {
	//gbc:move
	return Name // CANNOT "cannot move out of package-level variable Name (remove //gbc:move to copy it) (//gbc:move)"
}

func main() {
	l := &List{head: &Node{V: 1}}
	fmt.Println(l.Pop().V, l.Head().V, first([]string{"a"}), steal())
	w := "captured"
	f := func() int {
		//gbc:move
		x := w // CANNOT "cannot move captured variable w out of a borrowing closure (it may be called again); remove //gbc:move to copy w (//gbc:move)"
		return len(x)
	}
	fmt.Println(f())
}
