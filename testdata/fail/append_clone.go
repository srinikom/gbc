// append(dst, src...) clones elements only where the copy is exact
// (docs/design/0066-translator-corpus-gaps-3.md decision 2): Go copies
// a struct holding a slice, a pointer or a map by sharing what it
// points to, which a GBC clone would not.
package main

import "fmt"

type Patch struct {
	diffs []int
	start int
}

type node struct{ n int }

type ref struct{ p *node }

type index struct{ m map[string]int }

func main() {
	ps := []Patch{{diffs: []int{1}}}
	all := append([]Patch(nil), ps...) // ERROR move "append(dst, ps...) copies the elements, but Patch is not copyable"
	rs := []ref{{&node{1}}}
	rr := append([]ref(nil), rs...) // ERROR move "append(dst, rs...) copies the elements, but ref is not copyable"
	xs := []index{{}}
	xx := append([]index(nil), xs...) // ERROR move "append(dst, xs...) copies the elements, but index is not copyable"
	fmt.Println(len(all), len(rr), len(xx))
}
