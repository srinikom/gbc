package main

// Rejected uses of net connections (docs/design/0050-networking.md
// decision 4): a connection owns its socket, so one given to a goroutine
// is gone, and a reader borrowing it cannot outlive it.

import (
	"bufio"
	"fmt"
	"net"
)

func handle(c net.Conn) { fmt.Fprintln(c, "hi") }

func moved(l net.Listener) {
	c, err := l.Accept()
	if err != nil {
		return
	}
	//gbc:move
	go handle(c)
	c.Write([]byte("late")) // ERROR move "use of moved value: c"
}

// A buffered reader borrows the connection it wraps.
func leakReader() *bufio.Reader {
	c, _ := net.Dial("tcp", "127.0.0.1:80")
	r := bufio.NewReader(c)
	return r // ERROR lifetime "cannot return a reference to local variable c"
}

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	moved(l)
	leakReader()
}
