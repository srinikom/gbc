package main

// Goroutines blocked in network calls (docs/design/0050-networking.md
// decision 3): one in Accept, and both ends of a connection in Read
// (neither writes). With GBC_MAXPROCS=1 their workers give the processor
// up, so main keeps running; when main returns they are still blocked,
// and the exit path does not wait for them (the leak check is skipped).

import (
	"fmt"
	"net"
	"runtime"
)

func acceptor(l net.Listener, ready chan<- bool) {
	ready <- true
	c, err := l.Accept()
	if err != nil {
		fmt.Println("accept:", err)
		return
	}
	buf := make([]byte, 1)
	c.Read(buf) // the client never writes
}

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	ready := make(chan bool)
	go acceptor(l, ready)
	<-ready
	c, err := net.Dial("tcp", addr)
	if err != nil {
		panic(err)
	}
	network := c.LocalAddr().Network()
	go func() {
		buf := make([]byte, 1)
		c.Read(buf) // the server never writes
	}()
	l2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	go acceptor(l2, ready)
	<-ready
	runtime.Gosched()
	in := make(chan int)
	out := make(chan int)
	go func() {
		for v := range in {
			out <- v + 1
		}
	}()
	v := 0
	for i := 0; i < 1000; i++ {
		in <- v
		v = <-out
	}
	close(in)
	fmt.Println("main done", v, network)
}
