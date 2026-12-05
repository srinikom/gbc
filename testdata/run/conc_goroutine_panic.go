// exit: 2
// stderr: panic: worker failed
package main

// An unrecovered panic in a goroutine unwinds that goroutine (its deferred
// calls and destructors run), then ends the whole program with status 2,
// as in Go (docs/design/0010-concurrency.md).

import "fmt"

type Res struct{ name string }

//gbc:drop
func (r *Res) Drop() { fmt.Println("drop", r.name) }

func work(r Res) {
	defer fmt.Println("worker deferred")
	panic("worker failed")
}

func main() {
	block := make(chan bool)
	go work(Res{"arg"})
	<-block // never sent: the program ends from the goroutine's panic
	fmt.Println("unreachable")
}
