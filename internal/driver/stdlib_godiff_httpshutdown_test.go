package driver_test

import "testing"

// TestStdDifferentialHTTPShutdown: the server lifecycle (M99 T8, 0078
// decision 14) on loopback servers: Shutdown with no connections, with
// an idle keep-alive connection (closed at once), with an active
// request (Shutdown waits for it, the client gets its answer with
// Connection: close), with a context that expires first
// (context.DeadlineExceeded); Serve and ListenAndServe return
// ErrServerClosed during and after it; RegisterOnShutdown functions run;
// SetKeepAlivesEnabled(false) closes the idle connections and each
// connection after its response (HTTP/1.1, HTTP/1.0 keep-alive,
// Connection: close), and true restores keep-alives; the ConnState
// hook's transitions for one connection (two requests, a bad request,
// nothing sent, Connection: close, idle at Shutdown); a ResponseWriter
// is not a Pusher; Protocols' setters and String; ConnState.String.
func TestStdDifferentialHTTPShutdown(t *testing.T) {
	goDiffRun(t, httpShutdownProg)
}

const httpShutdownProg = `
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

var (
	entered = make(chan bool, 4)
	release = make(chan bool, 4)
	started = make(chan string, 8)
	events  = make(chan string, 64)
	served  = make(chan error, 1)
	replies = make(chan string, 4)
)

func handle(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/slow":
		entered <- true
		<-release
		io.WriteString(w, "slow done")
	case "/push":
		ok := false
		switch w.(type) {
		case http.Pusher:
			ok = true
		}
		fmt.Fprint(w, "pusher ", ok)
	default:
		io.WriteString(w, "path "+r.URL.Path)
	}
}

// norm drops the Date header and joins the lines.
func norm(b []byte) string {
	var out []string
	for _, l := range strings.Split(string(b), "\r\n") {
		if !strings.HasPrefix(l, "Date: ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "|")
}

// roundTrip writes req on c and reads one response of the given length.
func roundTrip(c net.Conn, req string) string {
	c.Write([]byte(req))
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		return err.Error()
	}
	return norm(buf[:n])
}

// serve runs srv on a loopback listener and returns its address; Serve's
// result goes to served.
func serve(srv *http.Server) string {
	ready := make(chan string)
	go func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			fmt.Println(err)
			close(ready)
			return
		}
		ready <- ln.Addr().String()
		served <- srv.Serve(ln)
	}()
	return <-ready
}

// client sends one request and returns everything the server sends
// until it closes the connection.
func client(addr, req string) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		replies <- err.Error()
		return
	}
	defer c.Close()
	c.Write([]byte(req))
	b, _ := io.ReadAll(c)
	replies <- norm(b)
}

// states reads ConnState events up to and including "closed".
func states() string {
	var s []string
	for e := range events {
		s = append(s, e)
		if e == "closed" {
			break
		}
	}
	return strings.Join(s, " ")
}

func noConns() {
	srv := &http.Server{Handler: http.HandlerFunc(handle)}
	serve(srv)
	fmt.Println("no conns: shutdown", srv.Shutdown(context.Background()))
	fmt.Println("no conns: serve", <-served)
}

func idle() {
	srv := &http.Server{Handler: http.HandlerFunc(handle)}
	addr := serve(srv)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("idle:", roundTrip(c, "GET /a HTTP/1.1\r\nHost: x\r\n\r\n"))
	fmt.Println("idle: shutdown", srv.Shutdown(context.Background()))
	b, err := io.ReadAll(c)
	fmt.Println("idle: after", len(b), err)
	c.Close()
	fmt.Println("idle: serve", <-served)
}

func active() {
	srv := &http.Server{Handler: http.HandlerFunc(handle)}
	srv.RegisterOnShutdown(func() { started <- "first" })
	srv.RegisterOnShutdown(func() { started <- "second" })
	var wg sync.WaitGroup
	addr := serve(srv)
	wg.Go(func() {
		client(addr, "GET /slow HTTP/1.1\r\nHost: x\r\n\r\n")
	})
	<-entered
	done := make(chan error, 1)
	wg.Go(func() {
		done <- srv.Shutdown(context.Background())
	})
	a, b := <-started, <-started
	fmt.Println("active: on shutdown ran", a == "first" && b == "second" || a == "second" && b == "first")
	select {
	case err := <-done:
		fmt.Println("active: shutdown returned early", err)
	case <-time.After(50 * time.Millisecond):
		fmt.Println("active: shutdown waits")
	}
	release <- true
	fmt.Println("active: shutdown", <-done)
	fmt.Println("active: client", <-replies)
	wg.Wait()
	fmt.Println("active: serve", <-served)
	if ln, err := net.Listen("tcp", "127.0.0.1:0"); err == nil {
		fmt.Println("active: serve again", srv.Serve(ln))
	}
	fmt.Println("active: listen again", srv.ListenAndServe())
}

func expired() {
	srv := &http.Server{Handler: http.HandlerFunc(handle)}
	var wg sync.WaitGroup
	addr := serve(srv)
	wg.Go(func() {
		client(addr, "GET /slow HTTP/1.1\r\nHost: x\r\n\r\n")
	})
	<-entered
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	err := srv.Shutdown(ctx)
	fmt.Println("expired: shutdown", err, err == context.DeadlineExceeded)
	release <- true
	<-replies
	srv.Close()
	wg.Wait()
	fmt.Println("expired: serve", <-served)
}

func keepAlives() {
	srv := &http.Server{Handler: http.HandlerFunc(handle)}
	addr := serve(srv)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("keepalive: first", roundTrip(c, "GET /a HTTP/1.1\r\nHost: x\r\n\r\n"))
	srv.SetKeepAlivesEnabled(false)
	b, err := io.ReadAll(c)
	fmt.Println("keepalive: idle closed", len(b), err)
	c.Close()
	for _, req := range []string{"GET /b HTTP/1.1\r\nHost: x\r\n\r\n", "GET /c HTTP/1.0\r\nConnection: keep-alive\r\n\r\n",
		"GET /d HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n"} {
		client(addr, req)
		fmt.Println("keepalive: off", <-replies)
	}
	srv.SetKeepAlivesEnabled(true)
	c, err = net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("keepalive: on", roundTrip(c, "GET /e HTTP/1.1\r\nHost: x\r\n\r\n"))
	fmt.Println("keepalive: on", roundTrip(c, "GET /push HTTP/1.1\r\nHost: x\r\n\r\n"))
	c.Close()
	srv.Close()
	fmt.Println("keepalive: serve", <-served)
}

func connStates() {
	srv := &http.Server{
		Handler: http.HandlerFunc(handle),
		ConnState: func(c net.Conn, s http.ConnState) {
			events <- s.String()
		},
	}
	addr := serve(srv)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return
	}
	roundTrip(c, "GET /a HTTP/1.1\r\nHost: x\r\n\r\n")
	roundTrip(c, "GET /b HTTP/1.1\r\nHost: x\r\n\r\n")
	c.Close()
	fmt.Println("states: two requests:", states())
	client(addr, "GARBAGE\r\n\r\n")
	fmt.Println("states: bad request", <-replies)
	fmt.Println("states: bad request:", states())
	c, err = net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return
	}
	c.Close()
	fmt.Println("states: nothing sent:", states())
	client(addr, "GET /c HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	<-replies
	fmt.Println("states: close:", states())
	c, err = net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return
	}
	roundTrip(c, "GET /d HTTP/1.1\r\nHost: x\r\n\r\n")
	fmt.Println("states: shutdown", srv.Shutdown(context.Background()))
	fmt.Println("states: idle at shutdown:", states())
	c.Close()
	fmt.Println("states: serve", <-served)
}

func protocols() {
	var p http.Protocols
	fmt.Println(p, p.HTTP1(), p.HTTP2(), p.UnencryptedHTTP2())
	p.SetHTTP1(true)
	fmt.Println(p.String(), p.HTTP1())
	p.SetHTTP2(true)
	p.SetUnencryptedHTTP2(true)
	fmt.Println(p, p.HTTP2(), p.UnencryptedHTTP2())
	p.SetHTTP1(false)
	p.SetHTTP2(false)
	fmt.Println(p)
	for s := http.StateNew; s <= http.StateClosed+1; s++ {
		fmt.Printf("%d %v %q\n", int(s), s, s.String())
	}
}

func main() {
	noConns()
	idle()
	active()
	expired()
	keepAlives()
	connStates()
	protocols()
}
`
