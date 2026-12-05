// gocompat
// exit: 2
// stderr: fatal error: all goroutines are asleep - deadlock!
package main

// When every goroutine is blocked, the program reports a deadlock and
// exits with status 2, as in Go (docs/design/0010-concurrency.md).

import "fmt"

func main() {
	a := make(chan int)
	b := make(chan int)
	go func() {
		<-b // waits for main, which waits for this goroutine
		a <- 1
	}()
	fmt.Println("waiting")
	fmt.Println(<-a)
}
