//go:build ignore

package main

// Channel contention (M25): 16 producers send 100k values each into one
// buffered channel, one consumer sums them. Go twin without clone.

import "fmt"

func produce(id int, n int, out chan<- int) {
	for i := 0; i < n; i++ {
		out <- id*n + i
	}
}

func main() {
	const producers = 16
	const n = 100000
	ch := make(chan int, 128)
	for p := 0; p < producers; p++ {
		go produce(p, n, clone(ch))
	}
	sum := 0
	for i := 0; i < producers*n; i++ {
		sum += <-ch
	}
	fmt.Println(sum)
}
