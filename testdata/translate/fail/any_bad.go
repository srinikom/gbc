// //gbc:any misuse (M59, docs/design/0045-generic-and-map-borrows.md
// decision 9).
package main

import "fmt"

//gbc:any T // CANNOT "//gbc:any: the declaration has no type parameters"
func plain(x int) int { return x }

//gbc:any U // CANNOT "//gbc:any: U is not a type parameter of the declaration"
func unknown[T any](x T) T { return x }

//gbc:any T // CANNOT "//gbc:any: T is not constrained by any"
func ordered[T int | string](x T) T { return x }

//gbc:any // CANNOT "//gbc:any: the type parameters to keep any expected"
type Box[T any] struct{ v T }

//gbc:any T T // CANNOT "//gbc:any: T named twice"
type Pair[T any] struct{ a, b T }

func main() {
	fmt.Println(plain(1), unknown(2), ordered(3), Box[int]{}.v, Pair[int]{}.a)
}
