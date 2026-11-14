//go:build ignore

// Shared ownership: a DAG of 1M nodes where nodes are shared by several
// parents through rc[cell[Node]] handles; repeated traversals mutate the
// nodes through checked cell borrows. Go twin: plain *Node pointers.

package main

import "fmt"

type Node struct {
	val  int
	kids []rc[cell[Node]]
}

func build(n int) []rc[cell[Node]] {
	nodes := []rc[cell[Node]]{}
	for i := 0; i < n; i++ {
		nd := rc(cell(Node{val: i}))
		if i >= 2 {
			g := nd.BorrowMut()
			g.kids = append(g.kids, clone(nodes[i/2]))
			g.kids = append(g.kids, clone(nodes[i/3]))
		}
		nodes = append(nodes, nd)
	}
	return nodes
}

func main() {
	nodes := build(1000000)
	sum := 0
	for round := 0; round < 10; round++ {
		for i := range nodes {
			g := nodes[i].BorrowMut()
			for k := range g.kids {
				sum += g.kids[k].Borrow().val
			}
			g.val = (g.val + round) % 1000
		}
	}
	fmt.Println(sum)
}
