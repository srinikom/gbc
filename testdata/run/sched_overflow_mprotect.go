// exit: 2
// stderr: fatal error: goroutine stack overflow (stack size 256 KiB
// sched: user
// env: GBC_STACKGUARD=mprotect
package main

// sched_overflow with the stack guards forced onto the mprotect path
// (docs/design/0017-scheduler.md, amendment "Guard regions (M33)"):
// sched_overflow itself runs on the probed path (guard regions on Linux
// 6.13 and later), so the overflow error is checked on both.

import "fmt"

func deep(n int) int {
	var pad [64]int
	pad[n%64] = n
	return deep(n+1) + pad[n%64]
}

func main() {
	done := make(chan int)
	go func(out chan<- int) { out <- deep(0) }(done)
	fmt.Println(<-done)
}
