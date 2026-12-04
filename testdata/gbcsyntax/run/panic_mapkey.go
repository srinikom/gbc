//go:build gbc

// exit: 2
// stderr: mutable borrow of missing map key
package main

import "fmt"

type Acc struct{ Total int }

func main() {
	m := map[string]Acc{"a": {1}}
	m["a"].Total += 2
	fmt.Println(m)
	m["b"].Total += 2 // writes through mut(m["b"]): the key must exist
	fmt.Println("unreachable")
}
