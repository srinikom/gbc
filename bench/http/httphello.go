// httphello: requests per second of a hello handler (M34 T5,
// docs/performance.md). One program serves on loopback and runs 4
// clients, each sending 20000 GET requests on one keep-alive
// connection; Go source, built by both toolchains:
//
//	gbc build -o /tmp/h.gbc bench/http/httphello.go
//	go build -o /tmp/h.go bench/http/httphello.go
//	time /tmp/h.gbc; time /tmp/h.go
package main

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
)

const clients = 4
const requests = 20000

func hello(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "hello\n")
}

// client sends n requests on one connection and counts the answers.
func client(addr string, n int) int {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		fmt.Println(err)
		return 0
	}
	defer c.Close()
	req := []byte("GET /hello HTTP/1.1\r\nHost: bench\r\n\r\n")
	buf := make([]byte, 4096)
	got := 0
	for i := 0; i < n; i++ {
		if _, err := c.Write(req); err != nil {
			return got
		}
		resp := ""
		for !strings.HasSuffix(resp, "\r\n\r\nhello\n") {
			k, err := c.Read(buf)
			if err != nil {
				return got
			}
			resp += string(buf[:k])
		}
		got++
	}
	return got
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", hello)
	srv := &http.Server{Handler: mux}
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
		srv.Serve(ln)
	})
	addr := <-ready
	results := make(chan int, clients)
	var cw sync.WaitGroup
	for i := 0; i < clients; i++ {
		cw.Go(func() {
			results <- client(addr, requests)
		})
	}
	cw.Wait()
	close(results)
	total := 0
	for n := range results {
		total += n
	}
	fmt.Println("requests:", total)
	srv.Close()
	wg.Wait()
}
