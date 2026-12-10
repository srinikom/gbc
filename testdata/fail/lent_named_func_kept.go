package main

// A parameter of a defined function type that is stored keeps the owning
// type (docs/design/0072-translator-corpus-gaps-4.md decision 7o), so a
// literal passed to it cannot borrow.

import "fmt"

type Visit func(s string)

var hooks []Visit

func register(v Visit) { hooks = append(hooks, v) }

func each(v Visit) {
	for _, s := range []string{"a", "b"} {
		v(s)
	}
}

type T struct{ name string }

func (t *T) add() {
	register(func(s string) { fmt.Println(t.name, s) }) // ERROR lifetime "owning closure cannot capture t"
	each(func(s string) { fmt.Println(t.name, s) })
}

func main() {
	t := &T{name: "x"}
	t.add()
}
