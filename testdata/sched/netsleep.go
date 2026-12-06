package main

// A sleeping goroutine must wake up after the worker that ran it enters a
// blocking network call (maintenance 2026-12-06, TestSchedNetExit). With
// GBC_MAXPROCS=1, main sleeps on the timer heap while the only worker runs
// the acceptor, which gives the processor up and blocks in Accept: no
// worker was left to run the timers, so main never woke. Now a worker
// giving its processor up around a blocking call starts another one when
// timers are pending and no idle worker watches them.

import (
	"fmt"
	"net"
	"time"
)

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	go func() {
		c, err := l.Accept() // nobody dials
		if err == nil {
			c.Close()
		}
	}()
	time.Sleep(10 * time.Millisecond)
	fmt.Println("main woke")
}
