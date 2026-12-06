// Package-level variables an init function writes that cannot become
// one initializer (0043 decision 3): a variable also written elsewhere,
// read by another variable's initializer, or read by a function the init
// uses as a value; the writes keep their message.
package main

import "fmt"

// also written after initialization
var a map[string]int
var b []string

func init() {
	a = map[string]int{"x": 1} // CANNOT "package-level variable a is modified after initialization"
	b = append(b, "y")         // CANNOT "package-level variable b is modified after initialization"
}

func reset() { a = nil }

// read by another variable's initializer
var c map[string]int
var d []int
var e = len(c)

func init() {
	c = map[string]int{"k": 2} // CANNOT "package-level variable c is modified after initialization"
	d = []int{1}               // CANNOT "package-level variable d is modified after initialization"
}

// read by a function the init uses as a value (a function it calls
// directly gets a twin since M86, 0055 decision 4)
var f map[string]int
var g []int

func sizeF() int { return len(f) }

func call(fn func() int) int { return fn() }

func init() {
	f = map[string]int{"z": 3} // CANNOT "package-level variable f is modified after initialization"
	g = []int{call(sizeF)}     // CANNOT "package-level variable g is modified after initialization"
}

func main() {
	reset()
	fmt.Println(a, b, c, d, e, f, g)
}
