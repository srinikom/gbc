// env: GBC_MAXPROCS=1
package main

// time.Sleep parks only the sleeping goroutine (docs/design/0017-scheduler.md):
// with one worker thread, sleepers wake in deadline order while the others
// keep running, and a program whose other goroutines are all blocked is
// not deadlocked while one of them sleeps. The deadlines are 50 ms apart:
// on the threads runtime the order is the OS's, and 20 ms was too close
// under the sanitizers.

import (
	"fmt"
	"time"
)

func sleeper(ms int, out chan<- int) {
	time.Sleep(time.Duration(ms) * time.Millisecond)
	out <- ms
}

func counter(n int, out chan<- int) {
	s := 0
	for i := 0; i < n; i++ {
		s += i
	}
	out <- s
}

func main() {
	out := make(chan int)
	for _, ms := range []int{250, 50, 150, 100, 200} {
		go sleeper(ms, clone(out))
	}
	busy := make(chan int)
	go counter(1000, clone(busy))
	fmt.Println("counter:", <-busy) // runs while the sleepers sleep
	for i := 0; i < 5; i++ {
		fmt.Println("woke:", <-out)
	}

	blocked := make(chan int)
	go func(out chan<- int) {
		time.Sleep(30 * time.Millisecond)
		out <- 7
	}(clone(blocked))
	fmt.Println("late:", <-blocked) // main blocked, the other goroutine sleeping
	start := time.Now()
	time.Sleep(15 * time.Millisecond)
	fmt.Println("slept at least 15ms:", time.Since(start) >= 15*time.Millisecond)
}
