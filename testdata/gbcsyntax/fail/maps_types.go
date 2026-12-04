//go:build gbc

package main

import "fmt"

// Type errors for maps (docs/design/0007-maps.md).

type Node struct{ Next *Node }

type Res struct{ ID int }

func (r mut[Res]) Drop() {}

type Shape interface{ Area() int }

func main() {
	var a map[*Node]int                 // ERROR type "invalid map key type *Node"
	var b map[[]int]int                 // ERROR type "invalid map key type []int"
	var c map[Shape]int                 // ERROR type "invalid map key type Shape"
	var d map[Res]int                   // ERROR type "invalid map key type Res"
	var e map[int]ref[int]              // ERROR unsupported "cannot be stored in a map"
	m := map[string]int{"a": 1, "a": 2} // ERROR type "duplicate key \"a\" in map literal"
	n := map[string]int{"x"}            // ERROR type "missing key in map literal"
	m[1] = 2                            // ERROR type "cannot use 1 (untyped int) as string value"
	rs := map[int]Res{}
	r, ok := rs[1]   // ERROR move "cannot copy value of non-copyable type Res out of map entry rs[1]"
	p, ok2 := &rs[1] // ERROR type "needs a zero value of Res"
	_, ok3 := rs[1]
	_, ok4 := &rs[1]
	k := "k"
	kr := &k
	_ = m[kr]
	m[kr] = 1 // ERROR move "cannot insert borrowed key kr into m"
	m[kr]++   // ERROR move "cannot insert borrowed key kr"
	delete(m, kr)
	delete(m)                       // ERROR type "wrong number of arguments to delete"
	delete(k, "a")                  // ERROR type "is not a map"
	x := make(map[string]int, 1, 2) // ERROR type "expects 1 or 2 arguments"
	y := make([]int)                // ERROR type "expects 2 or 3 arguments"
	_ = m == nil
	_ = m == m             // ERROR type "operator == not defined on m"
	z := cap(m)            // ERROR type "invalid argument: m (type map[string]int) for cap"
	for k, v := range &m { // ERROR type "cannot range over reference &m"
		_, _ = k, v
	}
	for k, v := range m {
		var s string = k // ERROR type "cannot use k (type ref[string]) as type string"
		_, _ = s, v
	}
	_, _, _, _, _, _, _, _, _, _, _ = a, b, c, d, e, n, r, ok, p, ok2, x
	_, _, _, _ = ok3, ok4, y, z
	fmt.Println()
}
