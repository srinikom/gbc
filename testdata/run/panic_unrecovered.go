// exit: 2
// stderr: panic: first
// stderr: 	panic: second
package main

// An unrecovered panic unwinds every frame (deferred calls run, owned
// values are destroyed) before main reports it; a panic raised by a
// deferred call while unwinding replaces the first one, and both are
// reported, as in Go. The leak checker verifies nothing is left (status
// 2, not 3).

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

//gbc:param xs=own
func inner(xs []string) {
	r := Res{"inner"}
	_ = r
	defer fmt.Println("inner deferred")
	panic("first")
}

func outer() {
	defer func() {
		panic("second")
	}()
	words := []string{"owned", "strings"}
	r := Res{"outer"}
	_ = r
	inner(words)
	fmt.Println("not reached")
}

func main() {
	defer fmt.Println("main deferred")
	r := Res{"main"}
	_ = r
	outer()
}
