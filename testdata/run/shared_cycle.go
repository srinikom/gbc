// exit: 3
// stderr: leak detected
package main

// Strong rc cycles are never destroyed: there is no cycle collector
// (docs/design/0012-shared-ownership.md). The leak checker reports them;
// back edges must be weak (see shared.go).

import "fmt"

type Peer struct {
	name  string
	other rc[cell[Peer]]
}

func main() {
	a := rc(cell(Peer{name: "a"}))
	b := rc(cell(Peer{name: "b", other: clone(a)}))
	a.BorrowMut().other = clone(b)
	fmt.Println("cycle:", a.Borrow().other.Borrow().other.Borrow().name)
}
