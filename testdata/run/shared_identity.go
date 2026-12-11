// gocompat
package main

// Handle identity (docs/design/0073-borrowing-struct-shapes.md decision
// 5, M97 T4): p == q and p != q on two //gbc:shared handles of one type
// compare whether they point at the same object, as Go compares
// pointers. Three corpus shapes: google/btree's copy-on-write test
// (n.cow == t.cow after Clone gave each tree a fresh context), a
// //gbc:weak parent compared with a strong handle (read through its
// upgrade) while the parent lives and after a tree whose parent is
// another object, and a linked-list walk stopping at a shared sentinel
// (k != end). A //gbc:shared sync type and a //gbc:shared arc type (0076) compare
// the same way. A Res with
// a destructor rides in each context; the counter is read while all of
// them live (0 in both; go run never calls Drop, GBC drops the first
// context once both roots are copied), and the leak check covers their
// destruction on normal return, early exit (earlyExit, firstOver) and
// panic (panics).

import (
	"fmt"
	"sync"
	"sync/atomic"
)

var drops atomic.Int64

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { drops.Add(1) }

// google/btree's copy-on-write context

//gbc:shared
type cowCtx struct {
	gen int
	res *Res
}

type bnode struct {
	items []int
	cow   *cowCtx
}

type tree struct {
	root *bnode
	cow  *cowCtx
}

func newTree() *tree {
	c := &cowCtx{gen: 1, res: &Res{name: "ctx"}}
	return &tree{root: &bnode{items: []int{1, 2, 3}, cow: c}, cow: c}
}

// clone gives both trees fresh contexts; the root keeps the old one, so
// the first write through either tree copies it.
func (t *tree) clone() *tree {
	items := make([]int, len(t.root.items))
	copy(items, t.root.items)
	old := t.root.cow
	t.cow = &cowCtx{gen: old.gen + 1, res: &Res{name: "left"}}
	return &tree{root: &bnode{items: items, cow: old}, cow: &cowCtx{gen: old.gen + 2, res: &Res{name: "right"}}}
}

// mutable is btree's mutableFor: the node is written in place only when
// it belongs to the tree's context.
func (t *tree) mutable() string {
	if t.root.cow == t.cow {
		return "in place"
	}
	items := make([]int, len(t.root.items))
	copy(items, t.root.items)
	t.root = &bnode{items: items, cow: t.cow}
	return "copied"
}

func (t *tree) set(i, v int) string {
	how := t.mutable()
	t.root.items[i] = v
	return how
}

// a //gbc:weak parent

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

func orphan() *Node {
	tmp := &Node{Name: "tmp"}
	return tmp.Add("kid")
}

// a list ending in a shared sentinel

//gbc:shared
type elem struct {
	val  int
	next *elem
}

func build(end *elem, vals ...int) *elem {
	head := end
	for i := len(vals) - 1; i >= 0; i-- {
		head = &elem{val: vals[i], next: head}
	}
	return head
}

func sum(head, end *elem) int {
	s := 0
	for k := head; k != end; k = k.next {
		s += k.val
	}
	return s
}

// firstOver stops early, inside the walk.
func firstOver(head, end *elem, limit int) int {
	for k := head; k != end; k = k.next {
		if k.val > limit {
			return k.val
		}
	}
	return -1
}

// a type shared across goroutines

//gbc:shared sync
type counter struct{ n int }

func pick(a, b, c *counter) string {
	if a == b {
		return "a==b"
	}
	if a != c {
		return "a!=c"
	}
	return "a==c"
}

// a //gbc:shared arc type (rejected before M97 T4: fail/shared_arc_eq.go)

//gbc:shared arc
type Pool struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func (p *Pool) Add() {
	p.mu.Lock()
	p.n++
	p.mu.Unlock()
}

func earlyExit(t *tree) int {
	for i := 0; i < 3; i++ {
		if t.root.cow != t.cow {
			return i
		}
		t.set(i, 10*i)
		t.cow = &cowCtx{gen: 9, res: &Res{name: "early"}}
	}
	return -1
}

func panics(t *tree) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint("recovered: ", r)
		}
	}()
	other := newTree()
	if t.cow != other.cow {
		panic("different contexts")
	}
	return "same"
}

func main() {
	t := newTree()
	fmt.Println(t.root.cow == t.cow, t.set(0, 7))
	u := t.clone()
	fmt.Println(t.root.cow == t.cow, u.root.cow == u.cow, t.cow != u.cow)
	fmt.Println("drops:", drops.Load())
	fmt.Println(t.set(1, 8), t.set(2, 9), u.set(0, 0), u.set(1, 1))
	fmt.Println(t.root.items, u.root.items, t.cow.gen, u.cow.gen)

	root := &Node{Name: "home"}
	docs := root.Add("docs")
	post := docs.Add("post.md")
	fmt.Println(docs.Parent == root, post.Parent == root, post.Parent != docs, root == docs)
	k := orphan()
	fmt.Println(k.Parent == root, k.Parent != root, k.Parent != docs)

	end := &elem{val: 100}
	a := build(end, 1, 2, 3)
	b := build(end, 4, 5)
	fmt.Println(sum(a, end), sum(b, end), firstOver(a, end, 1), firstOver(b, end, 9))
	fmt.Println(a.next.next.next == b.next.next, a == b)

	c1, c2 := &counter{}, &counter{}
	c3 := c1
	fmt.Println(pick(c1, c2, c3), pick(c1, c3, c2), pick(c1, c2, c1))

	p := &Pool{}
	q := p
	p.Add()
	fmt.Println(p == q, p != nil, p == &Pool{})

	fmt.Println(earlyExit(newTree()), panics(newTree()))
}
