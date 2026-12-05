// gocompat
package main

// A pointer to a //gbc:shared sync struct captured by owning closures
// that the function keeps using (M56 T3,
// docs/design/0046-shared-captures.md decision 7): each owning closure
// gets a handle of its own (it used to fail with "cannot clone value of
// type guard[Counter]"), in a loop too.

import "fmt"

//gbc:shared sync
type Counter struct{ n int }

func (c *Counter) add(k int) { c.n += k }

func pair() (func(), func() int) {
	c := &Counter{}
	inc := func() { c.n++ }
	get := func() int { return c.n }
	fs := []func(){inc}
	fs[0]()
	fs[0]()
	return func() { c.add(10) }, get
}

func main() {
	add, get := pair()
	add()
	fmt.Println("pair", get())
	c := &Counter{}
	var fs []func()
	for i := 1; i <= 3; i++ {
		fs = append(fs, func() { c.add(i) })
	}
	for i := range fs {
		fs[i]()
	}
	fmt.Println("loop", c.n)
}
