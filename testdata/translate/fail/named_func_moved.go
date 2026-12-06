// A value of a defined function type owns its closure
// (docs/design/0063-translator-corpus-gaps-2.md decision 7): storing it
// moves it, so storing it twice is rejected (Go copies the function
// value and both copies share the captured k).
package main

import "fmt"

type Handle func(n int) int

type Router struct{ hs []Handle }

func (r *Router) Add(h Handle) { r.hs = append(r.hs, h) }

func main() {
	r := &Router{}
	k := 2
	h := Handle(func(n int) int { k++; return n * k })
	r.Add(h)
	r.Add(h) // CANNOT "h is used after it was moved (at line 19)"
	fmt.Println(len(r.hs))
}
