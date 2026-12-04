package main

// A range body that redeclares its value variable (Go's v := v, from
// before Go 1.22's per-iteration loop variables): the element variable
// the translator declares at the top of the body must stay in an outer
// scope, so the body becomes a block of its own.

import "fmt"

type item struct {
	name string
	n    int
}

func main() {
	words := []string{"a", "bb"}
	var keep []string
	for _, w := range words {
		w := w
		keep = append(keep, w)
	}
	fmt.Println(keep, words)

	items := []item{{"x", 1}, {"y", 2}}
	for i, it := range items {
		var it2 = it
		it := it2
		fmt.Println(i, it.name, it.n)
	}

	counts := map[string]string{"k": "v1"}
	for k, v := range counts {
		v := v
		keep = append(keep, k)
		fmt.Println(k, v, len(v))
	}
	fmt.Println(counts)
}
