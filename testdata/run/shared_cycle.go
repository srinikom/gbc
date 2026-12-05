// gocompat
// exit: 3
// stderr: leak detected
package main

// Strong rc cycles are never destroyed: there is no cycle collector
// (docs/design/0012-shared-ownership.md). The leak checker reports them;
// back edges must be weak (//gbc:weak, see shared.go).

import "fmt"

//gbc:shared
type Peer struct {
	name  string
	other *Peer
}

func main() {
	a := &Peer{name: "a"}
	b := &Peer{name: "b", other: a}
	a.other = b
	fmt.Println("cycle:", a.other.other.name)
}
