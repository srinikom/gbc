// Function aliases (M37, docs/design/0032-shared-closures.md decision 7):
// a variable bound to a named function and never assigned again is
// another name for it. The translator removes it and calls the function
// directly, so fmt's arguments are formatted as in a direct call.
package main

import (
	"fmt"
	"strings"
)

// p is used a lot below
var p = fmt.Println

type point struct{ x, y int }

func double(n int) int { return n * 2 }

var twice = double

func main() {
	p("package alias", 1, strings.Repeat("ab", 2))
	pr := fmt.Printf
	pt := point{1, 2}
	pr("%v %d\n", pt, pt.x)
	sf := fmt.Sprint
	p(sf("a", 1, pt), twice(21))
	var up = strings.ToUpper
	p(up("loud"))
	// reassigned: stays a value
	f := double
	f = func(n int) int { return n + 1 }
	p(f(1))
}
