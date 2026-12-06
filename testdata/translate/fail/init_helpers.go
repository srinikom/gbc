// init functions that cannot become the initializer of the variables
// they write (docs/design/0055-set-once-globals.md decision 4).
package main

import "fmt"

// an init that starts a goroutine reading the variable
var table []int

func watch() { fmt.Println(len(table)) }

func init() {
	table = []int{1, 2} // CANNOT "cannot be proved: the init function starts a goroutine (at 14:2)"
	go watch()
}

// an init that starts a goroutine writing the variable
var cache map[string]int

func init() {
	go func() {
		cache = map[string]int{"a": 1} // CANNOT "package-level variable cache is modified after initialization"
	}()
}

// a helper writing the variable, also called after initialization
var names []string

func add(n string) { names = append(names, n) } // CANNOT "package-level variable names is modified after initialization"

func init() {
	add("a")
}

// a helper reading the variable, used as a value by the init
var sizes map[string]int

func sizeOf(k string) int { return sizes[k] }

func apply(f func(string) int, k string) int { return f(k) }

func init() {
	sizes = map[string]int{"x": 1} // CANNOT "cannot be proved: the init function calls sizeOf, which reads it"
	sizes["y"] = apply(sizeOf, "x")
}

func main() {
	add("b")
	fmt.Println(len(table), len(cache), names, sizes)
}
