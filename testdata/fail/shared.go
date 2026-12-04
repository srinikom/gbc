package main

// Ownership errors for shared handles (docs/design/0012-shared-ownership.md):
// a handle passed to an owning parameter moves. The read-only rc/arc
// rules, borrows of the shared data and explicit cell guards, which Go
// plus //gbc:shared cannot write (a //gbc:shared type is always
// rc[cell[T]], borrowed per statement): gbcsyntax/fail/shared_gbc.go.

import "fmt"

//gbc:shared
type Doc struct {
	title string
	words int
}

//gbc:param r=own
func keep(r *Doc) {}

func useAfterMove() {
	r := &Doc{"a", 1}
	//gbc:move
	keep(r)
	fmt.Println(r.words) // ERROR move "use of moved value: r"
	s := &Doc{"b", 2}
	keep(s) // a copy of the handle, as clone(s)
	fmt.Println(s.words)
}

func main() {}
