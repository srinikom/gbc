//go:build gbc

package main

// Initialization cycles are rejected (Go's rules, docs/design/0013-packages.md).

import "fmt"

var a = b + 1 // ERROR type "initialization cycle: a refers to b, b refers to a"
var b = a

var c = f() // ERROR type "initialization cycle: c refers to f, f refers to g, g refers to c"

func f() int { return g() }
func g() int { return c }

type T struct{ n int }

func (t ref[T]) get() int { return d }

var d = T{}.get() // ERROR type "initialization cycle: d refers to T.get, T.get refers to d"

var e = func() int { return e }() // ERROR type "initialization cycle: e refers to itself"

func main() { fmt.Println(a, b, c, d, e) }
