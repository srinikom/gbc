// //gbc:shared on types it cannot apply to (M48 T8, T9).
package main

import "fmt"

//gbc:shared sync
type Stats struct {
	n int
	//gbc:weak // CANNOT "//gbc:weak: Stats is //gbc:shared sync: GBC has no weak handles for arc"
	prev *Stats
}

//gbc:shared // CANNOT "//gbc:shared: Shape is an interface; mark the types that implement it"
type Shape interface{ Area() int }

func main() {
	s := &Stats{}
	var sh Shape
	fmt.Println(s.n, sh == nil)
}
