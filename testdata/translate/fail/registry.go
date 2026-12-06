// //gbc:registry in Go source pins a registry
// (docs/design/0059-package-init-order.md decision 6): a pinned variable
// without the shape is an error naming the write; an unpinned one keeps
// the rejection of a write after initialization.
package main

import "fmt"

type Codec struct{ names []string }

// written by a method
//
//gbc:registry // CANNOT "byMethod cannot be a registry: it is written at 18:2 by a method or generic function"
var byMethod []string

func (c *Codec) Add(n string) {
	c.names = append(c.names, n)
	byMethod = append(byMethod, n)
}

// a pinned non-map, non-slice
//
//gbc:registry // CANNOT "counter cannot be a registry: it is not a map or slice"
var counter int

var plain int

// used other than by a registration statement in its registration function
var byName = map[string]int{}

func register(n string) {
	byName[n] = len(byName) // CANNOT "package-level variable byName is modified after initialization"
	for k := range byName {
		plain += len(k)
	}
}

func init() {
	register("a")
}

func main() {
	var c Codec
	c.Add("x")
	register("b")
	fmt.Println(byMethod, counter, byName, plain)
}
