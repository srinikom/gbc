// gocompat
package main

// stderr: leak check skipped: 1 goroutine(s) still blocked

// Package-level variables are destroyed at exit only when no other
// goroutine is alive (docs/design/0013-packages.md): the goroutine below
// is blocked forever and may still hold a borrow of Config, so Config's
// destructor does not run (as in Go, exit does not wait for goroutines).

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

var Config = Res{"config"}

func main() {
	never := make(chan int)
	ready := make(chan bool)
	r, n := ready, never
	go func() {
		name := &Config.name
		r <- true
		<-n // blocked forever
		fmt.Println(*name)
	}()
	<-ready
	fmt.Println("main returns", len(never))
}
