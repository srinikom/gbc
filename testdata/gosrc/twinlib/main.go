// A Go module whose library package has GBC twins (M48 T17,
// docs/design/0040-go-source-mode.md decision 5): ring's Window and Same
// are hand-written in GBC (ring/*_gbc.go) next to their Go versions
// (ring/*_go.go). TestTwinLibrary checks that gbc run and go run print
// the same.
package main

import (
	"fmt"

	"example.com/twinlib/ring"
)

func main() {
	r := ring.New(4)
	for i := 1; i <= 6; i++ {
		r.Push(i * 10)
	}
	a, b := r.Window()
	sum := 0
	for _, v := range a {
		sum += v
	}
	for _, v := range b {
		sum += v
	}
	fmt.Println(r.Len(), len(a), len(b), sum, r.Snapshot())
	s := ring.New(2)
	s.Push(50)
	s.Push(60)
	t := ring.New(3)
	t.Push(40)
	t.Push(50)
	t.Push(60)
	fmt.Println(ring.Same(r, s), ring.Same(s, s))
	t.Push(70)
	fmt.Println(t.Snapshot(), ring.Same(t, t))
}
