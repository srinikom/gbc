//go:build ignore

package main

// Channel round-trip latency: two goroutines bounce a counter over two
// unbuffered channels (context switch + handoff per message).

import "fmt"

func ponger(in <-chan int, out chan<- int) {
	for v := range in {
		out <- v + 1
	}
	close(out)
}

func main() {
	ping := make(chan int)
	pong := make(chan int)
	go ponger(clone(ping), clone(pong))
	v := 0
	for i := 0; i < 200000; i++ {
		ping <- v
		v = <-pong
	}
	close(ping)
	fmt.Println(v)
}
