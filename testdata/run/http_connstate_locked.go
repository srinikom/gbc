// gocompat
package main

// A Server.ConnState hook that is not thread-safe (M99 T8,
// docs/design/0078-os-net-http-slog-coverage.md decisions 3 (C) and
// 14): the hook numbers the transitions with a counter it captures and
// changes, so GBC calls it under its own lock (gbc translate writes
// http.LockedConnState, listed by -explain); two RegisterOnShutdown
// functions; Shutdown of a server with one idle keep-alive connection,
// which it closes at once. Go: the hook's calls for one connection are
// sequential, so the counter does not race here.

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

var done = make(chan bool, 10)
var events = make(chan string, 100)
var served = make(chan error, 1)

func main() {
	n := 0
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "path "+r.URL.Path)
		}),
		ConnState: func(c net.Conn, s http.ConnState) {
			n++
			events <- fmt.Sprint(n, " ", s)
			if s == http.StateClosed {
				done <- true
			}
		},
	}
	srv.RegisterOnShutdown(func() { done <- true })
	srv.RegisterOnShutdown(func() { done <- true })
	ready := make(chan string)
	var wg sync.WaitGroup
	wg.Go(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fmt.Println(err)
			close(ready)
			return
		}
		ready <- ln.Addr().String()
		served <- srv.Serve(ln)
	})
	addr := <-ready
	c, err := net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, p := range []string{"/a", "/b"} {
		c.Write([]byte("GET " + p + " HTTP/1.1\r\nHost: x\r\n\r\n"))
		buf := make([]byte, 4096)
		k, _ := c.Read(buf)
		s := string(buf[:k])
		fmt.Println(s[:strings.Index(s, "\r\n")], s[strings.Index(s, "\r\n\r\n")+4:])
	}
	fmt.Println("shutdown:", srv.Shutdown(context.Background()))
	b, err := io.ReadAll(c)
	fmt.Println("after shutdown:", len(b), err)
	c.Close()
	for range 3 {
		<-done
	}
	wg.Wait()
	fmt.Println("serve:", <-served)
	close(events)
	for e := range events {
		fmt.Println(e)
	}
}
