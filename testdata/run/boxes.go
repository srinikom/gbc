// gocompat
package main

import "fmt"

type Node struct {
	Val  int
	Next *Node
}

type List struct {
	Head *Node
	Len  int
}

func (l *List) Push(v int) {
	//gbc:take
	l.Head = &Node{Val: v, Next: l.Head}
	l.Len++
}

func (l *List) Pop() (int, bool) {
	if l.Head == nil {
		return 0, false
	}
	//gbc:take
	n := l.Head
	l.Head = n.Next
	l.Len--
	return n.Val, true
}

func (l *List) Sum() int {
	s := 0
	for i := 0; i < 1; i++ {
		s = sumNode(&l.Head)
	}
	return s
}

//gbc:param n=ref
func sumNode(n **Node) int {
	if *n == nil {
		return 0
	}
	return (*n).Val + sumNode(&(*n).Next)
}

type Tree struct {
	Key         int
	Left, Right *Tree
}

func insert(t *Tree, k int) *Tree {
	if t == nil {
		return &Tree{Key: k}
	}
	if k < t.Key {
		t.Left = insert(t.Left, k)
	} else {
		t.Right = insert(t.Right, k)
	}
	return t
}

//gbc:param t=ref
func inorder(t **Tree, out *[]int) {
	if *t == nil {
		return
	}
	inorder(&(*t).Left, out)
	*out = append(*out, (*t).Key)
	inorder(&(*t).Right, out)
}

//gbc:param t=ref
func height(t **Tree) int {
	if *t == nil {
		return 0
	}
	return 1 + max(height(&(*t).Left), height(&(*t).Right))
}

func main() {
	var l List
	for i := 1; i <= 5; i++ {
		l.Push(i)
	}
	fmt.Println(l.Len, l.Sum())
	v, ok := l.Pop()
	fmt.Println(v, ok, l.Len, l.Sum())
	var root *Tree
	for _, k := range []int{50, 30, 70, 20, 40, 60, 80, 35} {
		root = insert(root, k)
	}
	var keys []int
	inorder(&root, &keys)
	fmt.Println(keys, height(&root))
	b := new(int)
	*b = 42
	c := b // move the box
	fmt.Println(*c)
	p := &Node{Val: 1}
	fmt.Println(p.Val, p.Next == nil)
}
