// //gbc:shared on a variable (M53 T2, P5): the handles stay in their
// function and are used by index, slice, range or as a call argument;
// misplaced and malformed uses.
package main

import "fmt"

type Box struct{ m map[string]int }

type Node struct{ n int }

func keep(m map[string]int) map[string]int {
	//gbc:shared
	seen := m
	seen["k"] = 1
	return seen // CANNOT "seen is shared (//gbc:shared at line 14)"
}

func main() {
	//gbc:shared
	hits := map[string]int{}
	other := map[string]int{}
	hits = other   // CANNOT "hits is shared (//gbc:shared at line 21)"
	b := Box{hits} // CANNOT "hits is shared (//gbc:shared at line 21)"
	p := &hits     // CANNOT "hits is shared (//gbc:shared at line 21)"

	//gbc:shared
	xs := []int{1}
	xs = append(xs, 2) // CANNOT "xs is shared (//gbc:shared at line 28)"

	//gbc:shared // CANNOT "//gbc:shared: applies to the declaration of one variable with a value"
	u, v := 1, 2

	//gbc:shared // CANNOT "//gbc:shared: n is not a map, slice or Copy value"
	n := "three"

	//gbc:shared // CANNOT "//gbc:shared: nd is a pointer: put //gbc:shared above type Node instead"
	nd := &Node{}

	fmt.Println(keep(nil), b, p, xs, u, v, n, nd)
}
