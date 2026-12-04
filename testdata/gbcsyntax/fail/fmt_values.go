//go:build gbc

package main

// fmt function values (docs/design/0032-shared-closures.md decisions
// 4-5): only fmt's print functions are values; other built-ins keep their
// diagnostics, and the borrowed arguments follow the borrow rules.

import (
	"errors"
	"fmt"
)

func builtins() {
	f := errors.New // ERROR unsupported "errors.New can only be called directly"
	g := fmt.Sscan  // ERROR unsupported "fmt.Sscan can only be called directly"
	h := len        // ERROR unsupported "built-in len must be called directly"
	_, _, _ = f, g, h
}

// the value's type has borrowed arguments: not Go's func(...any)
func run(log func(a ...any)) { log(1) }

func wrongType() {
	run(fmt.Println) // ERROR type "cannot use fmt.Println"
}

// a view cannot be stored in an interface
func view() {
	p := fmt.Println
	s := []int{1, 2}
	p(s[:1]) // ERROR type "cannot use s[:1] (type view[int]) as type ref[any] in argument to p"
}

// a package-level variable cannot hold a func value (as for any closure)
var gp = fmt.Println // ERROR unsupported "package-level variable gp has a function type"

func main() {
	builtins()
	wrongType()
	view()
}
