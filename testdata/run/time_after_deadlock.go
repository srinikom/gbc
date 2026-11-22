// exit: 2
// stderr: fatal error: all goroutines are asleep - deadlock!
package main

// A one-shot timer that has fired no longer keeps the program alive:
// main waiting on a channel nobody sends on is a deadlock once the
// After timer's value is delivered (docs/design/0035-time-timers-
// context.md decision 4).

import (
	"fmt"
	"time"
)

func main() {
	never := make(chan int)
	c := time.After(10 * time.Millisecond)
	fmt.Println(len(c))
	<-never
}
