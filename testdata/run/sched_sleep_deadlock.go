// exit: 2
// stderr: fatal error: all goroutines are asleep - deadlock!
package main

// A sleeping goroutine is not blocked; once it has woken and exited, main
// waiting on a channel nobody can send on is a deadlock
// (docs/design/0017-scheduler.md).

import (
	"fmt"
	"time"
)

func main() {
	never := make(chan int)
	go func() {
		time.Sleep(20 * time.Millisecond)
		fmt.Println("sleeper done")
	}()
	fmt.Println("waiting")
	<-never
}
