// //gbc:shared on types it cannot apply to yet (M48 T8).
package main

import "fmt"

//gbc:shared sync // CANNOT "//gbc:shared sync: not implemented yet (M48 T9)"
type Stats struct{ n int }

//gbc:shared // CANNOT "//gbc:shared: Shape is an interface; mark the types that implement it"
type Shape interface{ Area() int }

func main() {
	s := &Stats{}
	var sh Shape
	fmt.Println(s.n, sh == nil)
}
