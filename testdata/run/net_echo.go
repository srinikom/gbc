// gocompat
package main

// A TCP echo server and its clients on loopback (docs/design/0050-
// networking.md): connections move to their goroutines, the listener is
// borrowed by a scoped goroutine and closed through a shared borrow,
// which wakes its Accept; every socket is released by its destructor
// (the leak check counts descriptors).

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
)

func echo(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		c.Write([]byte(strings.ToUpper(line)))
	}
}

func serve(l net.Listener) {
	done := make(chan bool)
	n := 0
	for {
		c, err := l.Accept()
		if err != nil {
			fmt.Println("accept stopped:", errors.Is(err, net.ErrClosed))
			break
		}
		n++
		go func() {
			echo(c)
			done <- true
		}()
	}
	for i := 0; i < n; i++ {
		<-done
	}
	fmt.Println("served", n)
}

func ask(addr, msg string) string {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err.Error()
	}
	defer c.Close()
	fmt.Fprintln(c, msg)
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err.Error()
	}
	return strings.TrimSpace(line)
}

func main() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	var wg sync.WaitGroup
	wg.Go(func() { serve(l) })
	answers := make([]chan string, 4)
	for i := range answers {
		answers[i] = make(chan string, 1)
		ch := answers[i]
		go func() { ch <- ask(addr, fmt.Sprint("client ", i)) }()
	}
	for i := range answers {
		fmt.Println(<-answers[i])
	}
	l.Close()
	wg.Wait()
}
