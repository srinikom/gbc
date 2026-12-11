// A comma-ok map read in an if header whose entry holds a map is not
// cloned by the translator's if-init rewrite
// (testdata/translate/commaok_ifinit.go): Go's copy shares the map and a
// clone would not. Only read, the entry is borrowed instead (changing
// the map meanwhile: commaok_ifinit_delete.go); written, the copy out of
// the map is an error.
package main

import "fmt"

type entry struct {
	tags map[string]int
	name string
}

func main() {
	m := map[string]entry{"a": {map[string]int{"x": 1}, "A"}}
	if e, ok := m["a"]; ok { // ERROR move "cannot copy value of non-copyable type entry out of map entry m[\"a\"]"
		e.name = "B"
		fmt.Println(e.name, len(e.tags), m["a"].name)
	}
}
