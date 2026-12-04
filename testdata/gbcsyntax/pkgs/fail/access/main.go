//go:build gbc

package main

import (
	"fmt"

	"example.com/access/lib"
)

func (p ref[lib.Point]) Norm() int { return p.X } // ERROR type "cannot define new methods on non-local type lib.Point"

func main() {
	p := lib.Point{X: 1}
	fmt.Println(p.tag)         // ERROR type "p.tag undefined (field tag of lib.Point is not exported)"
	fmt.Println(p.secret())    // ERROR type "cannot refer to unexported method secret of lib.Point"
	f := p.secret              // ERROR type "cannot refer to unexported method secret of lib.Point"
	fmt.Println(lib.helper())  // ERROR type "name helper not exported by package lib"
	var h lib.hidden           // ERROR type "name hidden not exported by package lib"
	fmt.Println(lib.count)     // ERROR type "name count not exported by package lib"
	fmt.Println(lib.limit)     // ERROR type "name limit not exported by package lib"
	q := lib.Point{1, 2, "x"}  // ERROR type "implicit assignment to unexported field tag"
	r := lib.Point{tag: "x"}   // ERROR type "cannot refer to unexported field tag in struct literal of type lib.Point"
	fmt.Println(lib.Missing()) // ERROR type "undefined: lib.Missing"
	var s lib.Shapes           // ERROR type "undefined: lib.Shapes"
	w := lib.Wrapped{W: 1}
	fmt.Println(w.Open, w.Shown()) // exported members of an unexported embedded field: allowed
	fmt.Println(w.inner)           // ERROR type "w.inner undefined (embedded field base of lib.Wrapped is not exported)"
	fmt.Println(w.hidden())        // ERROR type "w.hidden undefined (embedded field base of lib.Wrapped is not exported)"
	fmt.Println(w.base)            // ERROR type "w.base undefined (field base of lib.Wrapped is not exported)"
	fmt.Println(p.Tag(), f, h, q, r, s)
}
