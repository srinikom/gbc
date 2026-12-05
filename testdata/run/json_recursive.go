// gocompat
// Regression (fix after M68 T6): a recursive type (a struct holding a box
// of itself) used with reflection data (encoding/json) made the compiler
// recurse forever in types.HasUserDrop, which follows boxes since 0052
// decision 5.
package main

import (
	"encoding/json"
	"fmt"
)

type Node struct {
	Val  int
	Next *Node
}

type Tree struct {
	Name     string
	Children []*Tree
}

func main() {
	n := &Node{Val: 1, Next: &Node{Val: 2, Next: &Node{Val: 3}}}
	b, err := json.Marshal(n)
	fmt.Println(string(b), err)
	t := &Tree{Name: "root", Children: []*Tree{{Name: "a"}, {Name: "b", Children: []*Tree{{Name: "c"}}}}}
	b, err = json.Marshal(t)
	fmt.Println(string(b), err)
}
