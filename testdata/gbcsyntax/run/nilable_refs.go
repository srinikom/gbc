//go:build gbc

package main

// Nil-able references (docs/design/0058-nilable-receivers.md): a
// receiver or parameter ref[T, nil] / mut[T, nil] may be nil; every use
// through it is dominated by a nil test (checked), and callers pass nil
// boxes, boxes, values, references and nil. The Go equivalent is at the
// end; its output is this program's.

import (
	"fmt"
	"sync"
	"sync/atomic"
)

var drops atomic.Int64

type Tag struct{ name string }

func (t mut[Tag]) Drop() { drops.Add(1) }

type Node struct {
	val         int
	left, right *Node
	tag         Tag
}

// Len walks nil *Node fields through the nil-able receiver.
func (n ref[Node, nil]) Len() int {
	if n == nil {
		return 0
	}
	return 1 + n.left.Len() + n.right.Len()
}

// Sum narrows with r != nil && ... and r == nil || ...
func (n ref[Node, nil]) Sum() int {
	s := 0
	if n != nil && n.val > 0 {
		s += n.val
	}
	if n == nil || n.left == nil {
		return s
	}
	return s + n.left.Sum()
}

func (n mut[Node, nil]) Bump(k int) {
	if n != nil {
		n.val += k
		n.left.Bump(k)
	}
}

// Equal compares identities, then contents.
func (n ref[Node, nil]) Equal(o ref[Node, nil]) bool {
	if n == o {
		return true
	}
	if n == nil || o == nil {
		return false
	}
	return value(n) == value(o) // narrowed: converts to ref[Node]
}

func mk(v int, l, r *Node) *Node { return &Node{val: v, left: l, right: r, tag: Tag{"n"}} }

func value(n ref[Node]) int { return n.val }

// Plain is an ordinary method: called on a nil box it panics, as in Go.
func (n ref[Node]) Plain() int { return n.val }

func label(n ref[Node, nil]) string {
	if n == nil {
		return "<none>"
	}
	return fmt.Sprint(n.val)
}

// Loop narrows inside a loop and keeps the fact across iterations.
func (n ref[Node, nil]) Loop(k int) int {
	t := 0
	for i := 0; i < k; i++ {
		if n == nil {
			break
		}
		t += n.val
	}
	return t
}

// Copy: a copy of a known non-nil reference is known non-nil.
func (n ref[Node, nil]) Copy() int {
	if n == nil {
		return -1
	}
	m := n
	return m.val
}

// Closure: a closure capturing a tested reference may use it.
func (n ref[Node, nil]) Closure() int {
	if n == nil {
		return 0
	}
	get := func() int { return n.val * 2 }
	return get()
}

// Spawned: goroutines capturing a tested reference.
func (n ref[Node, nil]) Spawned() int {
	if n == nil {
		return 0
	}
	var total atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Go(func() {
			total.Add(int64(n.val))
		})
	}
	wg.Wait()
	return int(total.Load())
}

// Cond: a test held in a variable.
func (n ref[Node, nil]) Cond() int {
	ok := n != nil
	if !ok {
		return 0
	}
	return n.val
}

func main() {
	var none *Node
	tree := mk(1, mk(2, mk(3, nil, nil), nil), mk(4, nil, nil))
	leaf := Node{val: 9, tag: Tag{"leaf"}}
	fmt.Println(none.Len(), tree.Len(), leaf.Len(), tree.left.left.left.Len())
	fmt.Println(none.Sum(), tree.Sum(), leaf.Sum())
	none.Bump(1)
	tree.Bump(10)
	leaf.Bump(100)
	fmt.Println(tree.val, tree.left.val, tree.left.left.val, tree.right.val, leaf.val)
	fmt.Println(none.Equal(nil), tree.Equal(&tree), tree.Equal(&leaf), leaf.Equal(&none), none.Equal(&tree))
	fmt.Println(label(nil), label(&leaf), label(&none), label(&tree), label(&tree.right))
	fmt.Println(none.Loop(3), tree.Loop(3), none.Copy(), leaf.Copy(), none.Closure(), tree.Closure())
	fmt.Println(none.Spawned(), tree.Spawned(), none.Cond(), leaf.Cond())
	f := none.Len
	g := tree.Len
	fmt.Println(f(), g())
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		fmt.Println(none.Plain())
	}()
	tree = nil
	fmt.Println("drops", drops.Load())
}

// Go equivalent (same output):
//
//	package main
//
//	import (
//		"fmt"
//		"sync"
//		"sync/atomic"
//	)
//
//	var drops atomic.Int64
//
//	type Tag struct{ name string }
//
//	type Node struct {
//		val         int
//		left, right *Node
//		tag         Tag
//	}
//
//	func (n *Node) Len() int {
//		if n == nil {
//			return 0
//		}
//		return 1 + n.left.Len() + n.right.Len()
//	}
//
//	func (n *Node) Sum() int {
//		s := 0
//		if n != nil && n.val > 0 {
//			s += n.val
//		}
//		if n == nil || n.left == nil {
//			return s
//		}
//		return s + n.left.Sum()
//	}
//
//	func (n *Node) Bump(k int) {
//		if n != nil {
//			n.val += k
//			n.left.Bump(k)
//		}
//	}
//
//	func (n *Node) Equal(o *Node) bool {
//		if n == o {
//			return true
//		}
//		if n == nil || o == nil {
//			return false
//		}
//		return value(n) == value(o)
//	}
//
//	func mk(v int, l, r *Node) *Node { return &Node{val: v, left: l, right: r, tag: Tag{"n"}} }
//
//	func value(n *Node) int { return n.val }
//
//	func (n *Node) Plain() int { return n.val }
//
//	func label(n *Node) string {
//		if n == nil {
//			return "<none>"
//		}
//		return fmt.Sprint(n.val)
//	}
//
//	func (n *Node) Loop(k int) int {
//		t := 0
//		for i := 0; i < k; i++ {
//			if n == nil {
//				break
//			}
//			t += n.val
//		}
//		return t
//	}
//
//	func (n *Node) Copy() int {
//		if n == nil {
//			return -1
//		}
//		m := n
//		return m.val
//	}
//
//	func (n *Node) Closure() int {
//		if n == nil {
//			return 0
//		}
//		get := func() int { return n.val * 2 }
//		return get()
//	}
//
//	func (n *Node) Spawned() int {
//		if n == nil {
//			return 0
//		}
//		var total atomic.Int64
//		var wg sync.WaitGroup
//		for i := 0; i < 3; i++ {
//			wg.Go(func() {
//				total.Add(int64(n.val))
//			})
//		}
//		wg.Wait()
//		return int(total.Load())
//	}
//
//	func (n *Node) Cond() int {
//		ok := n != nil
//		if !ok {
//			return 0
//		}
//		return n.val
//	}
//
//	func main() {
//		var none *Node
//		tree := mk(1, mk(2, mk(3, nil, nil), nil), mk(4, nil, nil))
//		leaf := Node{val: 9, tag: Tag{"leaf"}}
//		fmt.Println(none.Len(), tree.Len(), leaf.Len(), tree.left.left.left.Len())
//		fmt.Println(none.Sum(), tree.Sum(), leaf.Sum())
//		none.Bump(1)
//		tree.Bump(10)
//		leaf.Bump(100)
//		fmt.Println(tree.val, tree.left.val, tree.left.left.val, tree.right.val, leaf.val)
//		fmt.Println(none.Equal(nil), tree.Equal(tree), tree.Equal(&leaf), leaf.Equal(none), none.Equal(tree))
//		fmt.Println(label(nil), label(&leaf), label(none), label(tree), label(tree.right))
//		fmt.Println(none.Loop(3), tree.Loop(3), none.Copy(), leaf.Copy(), none.Closure(), tree.Closure())
//		fmt.Println(none.Spawned(), tree.Spawned(), none.Cond(), leaf.Cond())
//		f := none.Len
//		g := tree.Len
//		fmt.Println(f(), g())
//		func() {
//			defer func() { fmt.Println("recovered:", recover()) }()
//			fmt.Println(none.Plain())
//		}()
//		tree = nil
//		drops.Add(4) // Go has no destructors: GBC destroys the tree's four tags
//		fmt.Println("drops", drops.Load())
//	}
