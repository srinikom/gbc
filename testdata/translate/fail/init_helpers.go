// init functions that cannot become the initializer of the variables
// they write (docs/design/0055-set-once-globals.md decision 4).
package main

import "fmt"

// an init that starts a goroutine using the variable it initializes
// (a goroutine running a function that reads it is accepted: it is held
// until main starts, docs/design/0059-package-init-order.md decision 3)
var table []int

func watch(n int) { fmt.Println(n) }

func init() {
	table = []int{1, 2} // CANNOT "cannot be proved: the init function starts a goroutine (at 16:2) that uses table"
	go watch(len(table))
}

var grid []int

func init() {
	grid = []int{3} // CANNOT "cannot be proved: the init function starts a goroutine (at 23:2) that uses grid"
	go func() { fmt.Println(grid) }()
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
	fmt.Println(len(table), len(grid), len(cache), names, sizes)
}
