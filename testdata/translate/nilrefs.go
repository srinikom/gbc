// Comparisons with nil of references that cannot be nil (0043 decision
// 4): a pointer field of a borrowing struct (only &x is ever stored in
// it), and a pointer parameter of an unexported function every call
// passes &x, new(T) or such a field, compared with nil are constants.
package main

import "fmt"

type node struct {
	name string
	hits int
}

type cursor struct {
	cur  *node
	prev *node
	seen int
}

func (c *cursor) visit() string {
	if c.cur == nil {
		return "none"
	}
	c.seen++
	c.cur.hits++
	if c.prev != nil && (c.cur == nil || c.prev.name != c.cur.name) {
		return c.prev.name + ">" + c.cur.name
	}
	return c.cur.name
}

// a borrowed parameter compared with nil, never passed nil
func label(n *node) string {
	if n == nil {
		return "?"
	}
	return n.name
}

func main() {
	a := node{name: "a"}
	b := node{name: "b"}
	c := cursor{cur: &b, prev: &a}
	fmt.Println(c.visit(), c.cur != nil, nil == c.prev, c.seen)
	if c.prev == nil {
		fmt.Println("unreachable")
	} else if n := len(c.prev.name); c.cur != nil {
		fmt.Println("prev", c.prev.name, n)
	}
	fmt.Println(b.hits, label(&a), label(c.cur), label(new(node)))
}
