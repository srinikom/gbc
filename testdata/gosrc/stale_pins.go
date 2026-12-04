// Stale directives (M48 T3): the pins on inc and sum say what the
// translator infers anyway (inc mutates its receiver; sum only reads xs),
// so each is a stale-directive warning (TestStaleDirectives). Get's pin
// matches inference too, but Get is exported: a pin of exported API is a
// contract against later body changes, never stale.
package main

import "fmt"

type Counter struct{ n int }

//gbc:recv mut
func (c *Counter) inc() { c.n++ }

//gbc:recv ref
func (c *Counter) Get() int { return c.n }

//gbc:param xs=view
func sum(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

func main() {
	var c Counter
	c.inc()
	fmt.Println(c.Get(), sum([]int{1, 2}))
}
