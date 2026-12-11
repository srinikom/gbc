// A comma-ok map read in an if header whose entry is borrowed, not
// copied (it holds a map; commaok_ifinit_shared.go): the map cannot
// change while the borrow is live.
package main

import "fmt"

type entry struct {
	tags map[string]int
	name string
}

func main() {
	m := map[string]entry{"a": {map[string]int{"x": 1}, "A"}}
	if e, ok := m["a"]; ok {
		delete(m, "a") // ERROR borrow "cannot delete from map m because it is borrowed"
		fmt.Println(e.name, len(e.tags))
	}
}
