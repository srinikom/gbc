// //gbc:move above "v := m[k]" or "v := xs[i]" (maintenance, 2026-12-04):
// the translator borrows such a value used in place, which silently
// ignored the asserted move. A //gbc:move site is not borrowed: GBC
// reports the move out of the container, with the Go-side fixes.
package main

import "fmt"

type Bag struct{ items []int }

func entry(m map[string]Bag) int {
	//gbc:move
	b := m["a"] // CANNOT "cannot move out of map entry m[\"a\"]; remove //gbc:move to copy it"
	return len(b.items)
}

func element(xs []Bag) int {
	//gbc:move
	b := xs[0] // CANNOT "cannot move out of xs[_], which is behind a view (write //gbc:take instead of //gbc:move"
	return len(b.items)
}

func main() {
	fmt.Println(entry(map[string]Bag{"a": {}}), element([]Bag{{}}))
}
