// Package-level variables bound by flag.XxxVar become flag handles only
// when the flag set is their only writer (docs/design/
// 0055-set-once-globals.md decision 5).
package main

import (
	"flag"
	"fmt"
)

// assigned by the program after binding
var verbose bool

func quiet() { verbose = false } // CANNOT "verbose is bound by flag.BoolVar, so only its flag set may write it"

// its address taken outside the XxxVar call
var name string

func setName(p *string) { *p = "x" }

// incremented by the program
var count int

func main() {
	flag.BoolVar(&verbose, "v", false, "verbose")
	flag.StringVar(&name, "name", "", "a name")
	flag.IntVar(&count, "n", 0, "a count")
	flag.Parse()
	quiet()
	setName(&name) // CANNOT "name is bound by flag.StringVar, so only its flag set may write it"
	count++        // CANNOT "count is bound by flag.IntVar, so only its flag set may write it"
	fmt.Println(verbose, name, count)
}
