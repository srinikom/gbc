package main

import "fmt"

type Node struct {
	val  int
	next *Node
}

func main() {
	// Two owners of one slice: Go shares the backing array.
	a := []int{1, 2, 3}
	b := a
	b[0] = 9
	fmt.Println(a, b) // CANNOT "a is used after it was moved"

	// Two pointers to one heap object.
	n := &Node{val: 1}
	m := n
	m.val = 2
	fmt.Println(n.val, m.val) // CANNOT "add //gbc:shared above type Node (line 5) to share them"

	// Two owners of one map.
	x := map[string]int{"k": 1}
	y := x
	y["k"] = 2
	fmt.Println(x["k"], y["k"]) // CANNOT "Go maps are shared"
}
