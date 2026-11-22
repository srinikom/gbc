// exit: 2
// stderr: fatal error: all goroutines are asleep - deadlock!
package main

// A goroutine waiting on a timer's channel is not deadlocked while the
// timer is pending; once the timer is stopped nothing can send on it, and
// main waiting there is a deadlock, detected when the goroutine that
// stopped it exits (docs/design/0035-time-timers-context.md decision 5).

import (
	"fmt"
	"time"
)

func main() {
	t := time.NewTimer(time.Hour)
	c := clone(t.C) // the goroutine owns t; main waits on its channel
	stopper := make(chan bool)
	s := clone(stopper)
	go func() {
		<-s
		time.Sleep(10 * time.Millisecond)
		fmt.Println("stopping:", t.Stop())
	}()
	stopper <- true
	fmt.Println("waiting")
	<-c
}
