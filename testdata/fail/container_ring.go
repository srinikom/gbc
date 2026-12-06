package main

// container/ring in Go source (docs/design/0067-linked-containers.md
// decision 9): a ring.Ring owns its ring, so a second pointer into one
// ring is a use of a moved value.

import (
	"container/ring"
	"fmt"
)

func main() {
	r := ring.New(3)
	p := r.Next()
	fmt.Println(r.Len(), p.Value) // ERROR move "r is used after it was moved"
}
