package main

// exit: 2
// stderr: panic: bad config

// A panic in a package-level variable's initializer is an unrecovered
// panic (docs/design/0013-packages.md): main does not run, and the
// variables initialized so far are destroyed (unwind strategy) in reverse
// order; the one being initialized holds its zero value.

import (
	"fmt"

	"example.com/initpanic/lib"
)

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

var B = Res{"main.B"}
var C = load()
var D = Res{"main.D"}

func load() Res {
	fmt.Println("loading C, A is", lib.A.Name)
	panic("bad config")
}

func main() { fmt.Println("unreachable") }
