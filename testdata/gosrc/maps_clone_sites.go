// maps.Clone, maps.Copy and maps.Insert(m, maps.All(x)) copy the values
// deeply in GBC (docs/design/0071-maps-rest.md decisions 1-3), where Go's
// copies are shallow: gbc build -explain lists the calls whose values
// hold a pointer, slice, map or interface (TestExplainDivergences), and
// not those of basic, string or plain struct values.
//
// go run prints:
//
//	changed [9 2] [9]
//
// gbc prints:
//
//	a [1 2] [1]
package main

import (
	"fmt"
	"maps"
)

type Node struct{ Name string }

type Row struct {
	ID    int
	Cells []int
}

type Pt struct{ X, Y int }

func main() {
	ptrs := map[string]*Node{"a": {Name: "a"}}
	pc := maps.Clone(ptrs) // listed
	pc["a"].Name = "changed"

	rows := map[int]Row{1: {1, []int{1, 2}}}
	rc := map[int]Row{}
	maps.Copy(rc, rows) // listed
	rc[1].Cells[0] = 9

	lists := map[string][]int{"x": {1}}
	lc := map[string][]int{}
	maps.Insert(lc, maps.All(lists)) // listed
	lc["x"][0] = 9

	ints := map[string]int{"a": 1}
	_ = maps.Clone(ints) // not listed
	pts := map[string]Pt{}
	maps.Copy(pts, map[string]Pt{"o": {}}) // not listed
	names := map[int]string{}
	maps.Insert(names, maps.All(map[int]string{1: "one"})) // not listed

	fmt.Println(ptrs["a"].Name, rows[1].Cells, lists["x"])
}
