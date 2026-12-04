package main

// Directive suggestions (M48 T4): a pointer used after Go aliased it
// suggests //gbc:shared on its type (or //gbc:clone at the copy).
// TestSuggestionsResolve applies the first suggestion.

import "fmt"

type Node struct {
	val int
}

func main() {
	n := &Node{val: 1}
	m := n
	m.val = 2
	fmt.Println(n.val, m.val) // CANNOT "add //gbc:shared above type Node (line 9) to share them through rc[cell[Node]], or //gbc:clone above line 15 to copy"
}
