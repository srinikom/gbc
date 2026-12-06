// m[k]() borrows the map entry mutably for the call
// (docs/design/0066-translator-corpus-gaps-3.md decision 7), so it
// cannot happen while the map is borrowed otherwise.
package main

import "fmt"

func main() {
	n := 0
	m := map[string]func() int{}
	m["a"] = func() int { n++; return n }
	m["b"] = func() int { n += 10; return n }
	for k := range m {
		fmt.Println(m[k]()) // ERROR borrow "cannot borrow m as mutable because it is also borrowed as shared"
	}
}
