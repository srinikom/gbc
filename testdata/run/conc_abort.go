// exit: 2
// panic: abort
// stderr: panic: abort in goroutine
package main

// With -panic=abort a panic in any goroutine prints its message and exits
// immediately; no deferred call or destructor runs.

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

func main() {
	r := Res{"main"}
	_ = r.name
	done := make(chan bool)
	go func() {
		defer fmt.Println("not printed")
		panic("abort in goroutine")
	}()
	<-done
}
