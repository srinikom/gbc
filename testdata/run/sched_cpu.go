// env: GBC_MAXPROCS=2
package main

// Scheduling is cooperative (docs/design/0017-scheduler.md): a goroutine
// that spins without blocking occupies one worker thread, and with two
// workers the other goroutines keep running on the second one.

import (
	"fmt"
	"sync/atomic"
)

var stop atomic.Bool
var spins atomic.Int64

func spinner(done chan<- bool) {
	for !stop.Load() {
		spins.Add(1)
	}
	done <- true
}

func partner(in <-chan int, out chan<- int) {
	for v := range in {
		out <- v + 1
	}
	close(out)
}

func main() {
	done := make(chan bool)
	go spinner(clone(done))
	in := make(chan int)
	out := make(chan int)
	go partner(clone(in), clone(out))
	v := 0
	for i := 0; i < 1000; i++ {
		in <- v
		v = <-out
	}
	close(in)
	stop.Store(true)
	fmt.Println("rounds:", v, "spinner stopped:", <-done)
}
