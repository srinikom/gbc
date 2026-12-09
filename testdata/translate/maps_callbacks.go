// Callbacks of package maps (docs/design/0071-maps-rest.md decision 4):
// maps.DeleteFunc and maps.EqualFunc lend non-copyable values to their
// callback in GBC, so a literal over []int, string or struct values gets
// ref parameters, inline or through a local; copyable values (ints, a
// struct of ints) stay by value.
package main

import (
	"fmt"
	"maps"
	"slices"
)

type pair struct{ a, b int }

type tagged struct {
	name string
	tags []string
}

func main() {
	lists := map[string][]int{"a": {1, 2}, "b": {3}, "c": nil}
	maps.DeleteFunc(lists, func(k string, xs []int) bool { return len(xs) == 0 })
	other := map[string][]int{"a": {1, 2}, "b": {3}}
	same := func(x, y []int) bool { return slices.Equal(x, y) }
	fmt.Println(maps.EqualFunc(lists, other, same), len(lists))

	names := map[int]string{1: "one", 2: "two", 3: "three"}
	maps.DeleteFunc(names, func(k int, s string) bool { return len(s) > 3 })
	fmt.Println(names)

	recs := map[string]tagged{"x": {"x", []string{"t"}}, "y": {"y", nil}}
	maps.DeleteFunc(recs, func(k string, r tagged) bool { return len(r.tags) == 0 })
	fmt.Println(len(recs), recs["x"].name)

	pts := map[string]pair{"p": {1, 2}, "q": {3, 3}}
	maps.DeleteFunc(pts, func(k string, p pair) bool { return p.a == p.b })
	fmt.Println(pts, maps.EqualFunc(pts, map[string]pair{"p": {1, 2}}, func(x, y pair) bool { return x == y }))
}
