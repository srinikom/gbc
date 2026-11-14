// exit: 2
// stderr: fatal error: goroutine stack overflow (stack size 256 KiB
// sched: user
package main

// A goroutine that overflows its stack hits the guard area below it and
// the program stops with a fatal error (docs/design/0017-scheduler.md);
// stack overflow is not a recoverable panic.

import "fmt"

func deep(n int) int {
	var pad [64]int
	pad[n%64] = n
	return deep(n+1) + pad[n%64]
}

func main() {
	done := make(chan int)
	go func(out chan<- int) { out <- deep(0) }(clone(done))
	fmt.Println(<-done)
}
