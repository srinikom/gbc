package main

// A parameter of a defined function type with methods keeps the owning
// type even when the function only calls it (docs/design/0072-translator-
// corpus-gaps-4.md decision 7o).

import "fmt"

type Visit func(s string)

func (v Visit) Twice(s string) { v(s); v(s) }

func each(v Visit) {
	v.Twice("a")
}

type T struct{ name string }

func (t *T) run() {
	each(func(s string) { fmt.Println(t.name, s) }) // ERROR lifetime "owning closure cannot capture t"
}

func main() {
	t := &T{name: "x"}
	t.run()
}
