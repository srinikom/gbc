//go:build ignore

package main

import "fmt"

type Node struct {
	val  int
	kids []*Node
}

func build(n int) []*Node {
	nodes := []*Node{}
	for i := 0; i < n; i++ {
		nd := &Node{val: i}
		if i >= 2 {
			nd.kids = append(nd.kids, nodes[i/2])
			nd.kids = append(nd.kids, nodes[i/3])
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
			g := nodes[i]
			for k := range g.kids {
				sum += g.kids[k].val
			}
			g.val = (g.val + round) % 1000
		}
	}
	fmt.Println(sum)
}
