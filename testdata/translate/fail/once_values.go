// sync.OnceValue, OnceValues and OnceFunc whose one-time initialization
// cannot be proved (docs/design/0055-set-once-globals.md decision 3).
package main

import (
	"fmt"
	"os"
	"strconv"
	"sync"
)

// used as a value
var size = sync.OnceValue(func() int { return 3 })

func apply(f func() int) int { return f() }

func useSize() int {
	return apply(size) // CANNOT "the one-time initialization by sync.OnceValue cannot be proved: size is used other than in calls size()"
}

// a function with effects
var home = sync.OnceValue(func() string { return os.Getenv("HOME") }) // CANNOT "the one-time initialization by sync.OnceValue cannot be proved: the function given to sync.OnceValue calls os.Getenv, which may have effects"

// an interface result
var number = sync.OnceValues(func() (int, error) { return strconv.Atoi("7") }) // CANNOT "the one-time initialization by sync.OnceValues cannot be proved: its result of interface type error cannot be held by a package-level variable"

// a function writing a package-level variable
var count int
var counted = sync.OnceValue(func() int { count = 1; return 2 }) // CANNOT "the one-time initialization by sync.OnceValue cannot be proved: the function given to sync.OnceValue writes package-level variable count"

// OnceFunc: a read before the call
var table []int

var fill = sync.OnceFunc(func() { table = []int{1, 2} }) // CANNOT "package-level variable table is modified after initialization; GBC globals are read-only, and its one-time initialization cannot be proved: the read at 36:30 is not after fill()"

func peek() int { return len(table) }

func get() int { fill(); return len(table) }

func main() {
	n, err := number()
	fmt.Println(useSize(), home() != "", n, err, counted(), peek(), get())
}
