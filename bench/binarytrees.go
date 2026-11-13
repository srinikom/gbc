//go:build ignore

// Allocation-heavy benchmark (binary-trees). Valid Go and valid GBC: in GBC
// check() consumes its tree, which is freed deterministically on return.
package main

import "fmt"

type Node struct {
	Left, Right *Node
}

func build(depth int) *Node {
	if depth == 0 {
		return &Node{}
	}
	return &Node{Left: build(depth - 1), Right: build(depth - 1)}
}

func check(n *Node) int {
	if n.Left == nil {
		return 1
	}
	return 1 + check(n.Left) + check(n.Right)
}

func main() {
	maxDepth := 18
	long := build(maxDepth)
	for d := 4; d <= maxDepth; d += 2 {
		iters := 1 << (maxDepth - d + 4)
		total := 0
		for i := 0; i < iters; i++ {
			total += check(build(d))
		}
		fmt.Printf("%d trees of depth %d check: %d\n", iters, d, total)
	}
	fmt.Printf("long lived tree of depth %d check: %d\n", maxDepth, check(long))
}
