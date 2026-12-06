//go:build gbc

// Constants in dependency order (docs/design/0063-translator-corpus-gaps-2.md
// decision 1): a constant may name one declared later, but not itself
// through others, and a name nobody declares stays undefined. (Go's own
// type check rejects these in Go input.)
package main

import "fmt"

const A = B + 1

const B = A * 2 // ERROR type "initialization cycle: constant A refers to itself"

const C = D + 1 // ERROR type "undefined: D"

const E = E // ERROR type "initialization cycle: constant E refers to itself"

const F = G * 2 // a later constant: accepted

const G = 3

func main() {
	fmt.Println(F)
}
