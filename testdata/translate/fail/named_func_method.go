// Methods on a defined function type (http.HandlerFunc-style adapters)
// are rejected: the type becomes an owning closure type
// (docs/design/0063-translator-corpus-gaps-2.md decision 7), which has
// no receiver form in GBC yet.
package main

import "fmt"

type HandlerFunc func(n int) int

func (f HandlerFunc) Serve(n int) int { return f(n) } // CANNOT "methods on a named function type are not supported: HandlerFunc.Serve"

func main() {
	fmt.Println(HandlerFunc(func(n int) int { return n * 2 }).Serve(3))
}
