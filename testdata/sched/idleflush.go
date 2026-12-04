package main

// Idle flush (docs/design/0015-stdlib-io.md): output written before the
// program waits reaches a pipe while it waits. Mode "park": main parks on
// a channel that a sleeping goroutine fills much later; "sleep": main
// sleeps. TestSchedIdleFlush reads "ready" from the pipe, then kills it.

import (
	"fmt"
	"os"
	"time"
)

func later(ch chan<- int) {
	time.Sleep(60 * time.Second)
	ch <- 1
}

func main() {
	fmt.Println("ready")
	if len(os.Args) > 1 && os.Args[1] == "sleep" {
		time.Sleep(60 * time.Second)
		return
	}
	ch := make(chan int)
	go later(clone(ch))
	<-ch
}
