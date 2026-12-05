// An escaping method value of a pointer receiver reached through a
// pointer parameter (M57, docs/design/0044-consuming-receivers.md
// decision 4; was go_advice_types.go's "owning method value, which Go
// input cannot write"): &c.Inc owns c, so mk takes its box and the
// caller's later use of c is a use after move, as for any Go pointer
// stored past the call.
package main

import "fmt"

type Counter struct{ n int }

func (c *Counter) Inc() { c.n++ }

type Hook struct{ f func() }

func mk(c *Counter) Hook {
	return Hook{f: c.Inc}
}

func main() {
	c := &Counter{}
	mk(c).f()
	fmt.Println(c.n) // CANNOT "c is used after it was moved (at line 23); Go pointers alias, GBC boxes have one owner"
}
