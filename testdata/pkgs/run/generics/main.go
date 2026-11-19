// gocompat
package main

// Generic functions and types imported from another package
// (docs/design/0023-generics.md).

import (
	"fmt"

	"example.com/generics/coll"
)

type Meters float64

func main() {
	fmt.Println(coll.Sum([]int{1, 2, 3}), coll.Sum([]Meters{1.5, 2}))
	fmt.Println(coll.Max([]int64{4, 9, 2}), coll.Max[float64]([]float64{0.5}))
	p := coll.Pair[int, float64]{First: 1, Second: 2.5}
	fmt.Println(p.Swap(), p.First)
	var q coll.Pair[Meters, int]
	q.First = 3
	fmt.Printf("%+v\n", q.Swap())
	g := coll.NewGrid[int](2, 2).With(1, 1, 7)
	fmt.Println(g.At(1, 1), g.At(0, 0), g.W)
	ps := []coll.Pair[int, Meters]{{First: 1, Second: 2}, {First: 5, Second: 6}}
	fmt.Println(coll.Firsts(ps), coll.Total(g))
}
