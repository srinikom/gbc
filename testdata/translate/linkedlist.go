// flags: -rc
package main

import "fmt"

type Node struct {
	Val  int
	Next *Node
}

type List struct {
	head *Node
	size int
}

func (l *List) Push(v int) {
	l.head = &Node{Val: v, Next: l.head}
	l.size++
}

func (l *List) Sum() int {
	s := 0
	for p := l.head; p != nil; p = p.Next {
		s += p.Val
	}
	return s
}

func (l *List) Double() {
	for p := l.head; p != nil; p = p.Next {
		p.Val *= 2
	}
}

func (l *List) String() string {
	out := "["
	for p := l.head; p != nil; p = p.Next {
		if out != "[" {
			out += " "
		}
		out += fmt.Sprint(p.Val)
	}
	return out + "]"
}

func main() {
	l := &List{}
	for i := 1; i <= 5; i++ {
		l.Push(i)
	}
	fmt.Println(l.String(), l.Sum(), l.size)
	l.Double()
	fmt.Println(l.String(), l.Sum())
	second := l.head.Next
	second.Val = 100
	fmt.Println(l.String())
}
