package main

// clone of types that contain themselves through slices and boxes
// (regression: the Cloneable predicate recursed forever; found by the
// fuzzer).

import "fmt"

type Tree struct {
	name string
	kids []Tree
	next *Tree
}

func main() {
	t := Tree{name: "root", kids: []Tree{{name: "a"}, {name: "b", kids: []Tree{{name: "c"}}}}, next: &Tree{name: "n"}}
	//gbc:clone
	u := t
	u.kids[1].kids[0].name = "changed"
	fmt.Println(t.kids[1].kids[0].name, u.kids[1].kids[0].name, u.next.name, len(u.kids))
}
