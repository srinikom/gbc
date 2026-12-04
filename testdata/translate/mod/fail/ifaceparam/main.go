package main

import (
	"fmt"

	"example.com/ifaceparam/sink"
)

type Zero struct{}

func (z *Zero) Put(xs []int) { xs[0] = 0 } // CANNOT "(*Zero).Put needs its parameter xs as mutview, but Sink.Put (sink/sink.go:6) takes it as view; add //gbc:param xs=mutview above sink.go:6"

func main() {
	xs := []int{1, 2}
	sink.Feed(&Zero{}, xs)
	fmt.Println(xs)
}
