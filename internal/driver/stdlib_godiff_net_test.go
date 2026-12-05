package driver_test

import "testing"

// TestStdDifferentialNet: package net (M34 T1, docs/design/0050-
// networking.md) against Go's: one program, run by Go and by GBC with
// the leak check, serves a TCP echo protocol on loopback and talks to
// itself (sequential and concurrent clients, a scoped goroutine blocked
// in Accept woken by Close, a dual-stack listener), and prints address
// parsing and formatting and error texts. Ports vary between runs, so
// the program prints addresses with the port replaced.
func TestStdDifferentialNet(t *testing.T) {
	goDiffRun(t, `package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
)

// echo answers each line with the line in upper case until the client
// closes the connection.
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

// serve accepts n connections, echoes on each in its own goroutine and
// returns when all of them are done.
func serve(l net.Listener, n int) {
	done := make(chan bool)
	for i := 0; i < n; i++ {
		c, err := l.Accept()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		go func() {
			echo(c)
			done <- true
		}()
	}
	for i := 0; i < n; i++ {
		<-done
	}
}

// ask sends each message on one connection and returns the answers.
func ask(addr string, msgs []string) string {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return "dial: " + err.Error()
	}
	defer c.Close()
	r := bufio.NewReader(c)
	out := ""
	for i := range msgs {
		fmt.Fprintf(c, "%s\n", msgs[i])
		line, err := r.ReadString('\n')
		if err != nil {
			return out + "read: " + err.Error()
		}
		out += strings.TrimSpace(line) + ";"
	}
	return out
}

func port(a string) string {
	_, p, _ := net.SplitHostPort(a)
	return p
}

// hide replaces the listener address and ports in s.
func hide(s, addr string) string {
	s = strings.ReplaceAll(s, addr, "ADDR")
	if p := port(addr); p != "" {
		s = strings.ReplaceAll(s, ":"+p, ":PORT")
	}
	return s
}

func sequential() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	fmt.Println(l.Addr().Network(), strings.HasPrefix(addr, "127.0.0.1:"), port(addr) != "0")
	var wg sync.WaitGroup
	wg.Go(func() { serve(l, 3) })
	for i := 0; i < 3; i++ {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			panic(err)
		}
		fmt.Println(c.RemoteAddr().String() == addr, c.LocalAddr().Network(), strings.HasPrefix(c.LocalAddr().String(), "127.0.0.1:"))
		fmt.Fprintf(c, "hello %d\n", i)
		r := bufio.NewReader(c)
		line, _ := r.ReadString('\n')
		fmt.Print(line)
		fmt.Println(c.Close())
		buf := make([]byte, 10)
		n, err := c.Read(buf)
		fmt.Println(n, errors.Is(err, net.ErrClosed), err == io.EOF, hide(err.Error(), addr) != "")
		_, err = c.Write(buf)
		fmt.Println(errors.Is(err, net.ErrClosed))
		err = c.Close()
		fmt.Println(errors.Is(err, net.ErrClosed))
	}
	wg.Wait()
	fmt.Println(l.Close())
	_, err = l.Accept()
	fmt.Println(errors.Is(err, net.ErrClosed), hide(err.Error(), addr))
	fmt.Println(errors.Is(l.Close(), net.ErrClosed))
}

// concurrent: eight clients at once, each sending three lines.
func concurrent() {
	l, err := net.Listen("tcp4", "localhost:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	var wg sync.WaitGroup
	wg.Go(func() { serve(l, 8) })
	results := make([]chan string, 8)
	for i := range results {
		results[i] = make(chan string, 1)
	}
	for i := 0; i < 8; i++ {
		ch := results[i]
		go func() {
			ch <- ask(addr, []string{fmt.Sprint("a", i), fmt.Sprint("b", i), fmt.Sprint("c", i)})
		}()
	}
	for i := range results {
		fmt.Println(i, <-results[i])
	}
	wg.Wait()
	l.Close()
}

// wake: Close wakes a goroutine blocked in Accept.
func wake() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	var wg sync.WaitGroup
	wg.Go(func() {
		_, err := l.Accept()
		fmt.Println("woken:", errors.Is(err, net.ErrClosed), hide(err.Error(), addr))
	})
	l.Close()
	wg.Wait()
}

// dual: an empty host listens on IPv6 and IPv4.
func dual() {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	fmt.Println(hide(addr, "x:"+port(addr)))
	var wg sync.WaitGroup
	wg.Go(func() {
		c, err := l.Accept()
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println("peer", strings.HasPrefix(c.RemoteAddr().String(), "127.0.0.1:"))
		echo(c)
	})
	fmt.Println(ask("127.0.0.1:"+port(addr), []string{"via v4"}))
	wg.Wait()
	l.Close()
	l6, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		panic(err)
	}
	a6 := l6.Addr().String()
	fmt.Println(hide(a6, "x:"+port(a6)))
	wg.Go(func() { serve(l6, 1) })
	fmt.Println(ask(a6, []string{"via v6"}))
	wg.Wait()
	l6.Close()
}

func errs() {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := l.Addr().String()
	_, err = net.Listen("tcp", addr)
	fmt.Println(hide(err.Error(), addr))
	l.Close()
	for _, a := range [][2]string{{"tcp", "127.0.0.1:1"}, {"tcp", "127.0.0.1"}, {"tcp", "127.0.0.1:99999"}, {"foo", "127.0.0.1:80"}, {"tcp", "[::1:80"}, {"tcp4", "[::1]:80"}} {
		_, err := net.Dial(a[0], a[1])
		var op *net.OpError
		ok := errors.As(err, &op)
		fmt.Println(err, ok)
	}
}

func addrs() {
	for _, a := range []string{"127.0.0.1:80", "[::1]:http", "host:8080", ":0", "[fe80::1%eth0]:22", "missing", "a:b:c", "[::1", "[::1]x:2", "[a]:1]", "x[:1", "[::1]"} {
		h, p, err := net.SplitHostPort(a)
		fmt.Printf("%q %q %v\n", h, p, err)
	}
	fmt.Println(net.JoinHostPort("::1", "80"), net.JoinHostPort("example.com", "443"), net.JoinHostPort("", "0"))
	for _, s := range []string{"192.168.1.1", "::1", "2001:db8::68", "::ffff:10.1.2.3", "fe80::1:0:0:1", "1:0:0:0:0:0:0:8", "0:0:0:0:0:0:0:0", "1:0:0:2:0:0:0:3", "256.1.1.1", "01.1.1.1", "1:2:3:4:5:6:7:8", "1::2::3", "abc", "", "1.2.3", "::ffff:1.2.3.4.5", "12345::1"} {
		ip := net.ParseIP(s)
		fmt.Println(s, ip.String(), ip == nil, ip.To4() != nil, ip.IsLoopback(), ip.IsUnspecified())
	}
	ip := net.IPv4(10, 0, 0, 1)
	fmt.Println(ip.String(), ip.Equal(net.ParseIP("10.0.0.1")), ip.Equal(net.ParseIP("::1")), len(ip.To4()), len(ip.To16()))
	a := &net.TCPAddr{IP: net.ParseIP("::1"), Port: 8080}
	fmt.Println(a.String(), a.Network())
	b := &net.TCPAddr{Port: 80}
	fmt.Println(b.String())
	ra, err := net.ResolveTCPAddr("tcp", "127.0.0.1:443")
	fmt.Println(ra.String(), err)
}

func main() {
	sequential()
	concurrent()
	wake()
	dual()
	errs()
	addrs()
}
`)
}
