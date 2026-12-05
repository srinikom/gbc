// gocompat

// Conversions of nil to slice, map, pointer and interface types
// (`[]int(nil)`, a named slice type, `map[K]V(nil)`, `(*P)(nil)`,
// `error(nil)`) give the nil value of the type, as in Go.
package main

import "fmt"

type ints []int

type P struct{ X int }

func count(s []int) int { return len(s) }

func keys(m map[string]int) int { return len(m) }

func main() {
	var s = []int(nil)
	fmt.Println(s == nil, len(s), s)
	fmt.Println(count([]int(nil)))
	t := append([]int(nil), 1, 2)
	fmt.Println(t, len(t))
	m := map[string]int(nil)
	fmt.Println(m == nil, len(m), m["a"], keys(map[string]int(nil)))
	n := ints(nil)
	fmt.Println(n == nil, len(n))
	n = append(n, 3)
	fmt.Println(n)
	p := (*P)(nil)
	fmt.Println(p == nil)
	err := error(nil)
	fmt.Println(err == nil)
	fmt.Println([]string(nil), map[int]bool(nil))
}
