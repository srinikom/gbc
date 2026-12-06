// gocompat
// Two borrowing method values of the same method live at once: each
// x.M site has its own environment (a shared one made f call b's
// receiver, or a dead one after its scope ended).
package main

import "fmt"

type C struct{ n int }

func (c *C) Get() int { return c.n }

func (c *C) Add(k int) { c.n += k }

func main() {
	a := &C{1}
	b := &C{2}
	f := a.Get
	g := b.Get
	fmt.Println(f(), g())

	x := C{10}
	h := x.Get
	{
		y := C{20}
		k := y.Get
		fmt.Println(k())
	}
	fmt.Println(h())

	addA := a.Add
	addB := b.Add
	addA(5)
	addB(7)
	fmt.Println(a.n, b.n)
}
