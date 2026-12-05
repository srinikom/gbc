package driver_test

import "testing"

// TestStdDifferentialHTTPClient: the net/http client (M34 T4,
// docs/design/0050-networking.md decision 11) against Go's, driving
// the T3 server on loopback: status, selected headers and bodies of
// GET, HEAD and POST (Post, NewRequest + Do with a header), a chunked
// response, errors for a refused connection, an unsupported scheme, a
// malformed URL and an invalid method.
func TestStdDifferentialHTTPClient(t *testing.T) {
	goDiffRun(t, httpClientProg)
}

const httpClientProg = `//go:debug httpmuxgo121=0

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

func hello(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "hello %s %s ua=%q\n", r.Method, r.URL.RequestURI(), r.UserAgent())
}

func echo(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	w.Header().Set("X-Type", r.Header.Get("Content-Type"))
	w.Header().Set("X-Token", r.Header.Get("X-Token"))
	fmt.Fprintf(w, "%s %d %q\n", r.Method, r.ContentLength, b)
}

func chunked(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Transfer-Encoding", "chunked")
	w.Header().Set("Content-Type", "text/plain")
	w.Write([]byte("part one, "))
	w.Write([]byte("part two"))
}

func teapot(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "short and stout", http.StatusTeapot)
}

func show(resp *http.Response, err error) {
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("%s | %s %d %d.%d | cl=%d | ct=%q x-type=%q x-token=%q | %q %v\n", resp.Status, resp.Proto, resp.StatusCode, resp.ProtoMajor, resp.ProtoMinor,
		resp.ContentLength, resp.Header.Get("Content-Type"), resp.Header.Get("X-Type"), resp.Header.Get("X-Token"), body, err)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", hello)
	mux.HandleFunc("/echo", echo)
	mux.HandleFunc("/teapot", teapot)
	mux.HandleFunc("/chunked", chunked)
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
	base := "http://" + addr
	show(http.Get(base + "/hello?q=1"))
	show(http.Get(base + "/missing"))
	show(http.Get(base + "/teapot"))
	show(http.Head(base + "/hello"))
	show(http.Get(base + "/chunked"))
	show(http.Post(base+"/echo", "text/plain", strings.NewReader("posted body")))
	req, err := http.NewRequest("PUT", base+"/echo", strings.NewReader("put body"))
	if err != nil {
		fmt.Println(err)
		return
	}
	req.Header.Set("X-Token", "abc")
	show(http.DefaultClient.Do(req))
	c := &http.Client{}
	show(c.Get(base + "/hello"))
	show(http.Get("http://127.0.0.1:1/"))
	show(http.Get("ftp://example.com/"))
	show(http.Get("http://[::1/"))
	_, err = http.NewRequest("BAD METHOD", base, nil)
	fmt.Println(err)
	srv.Close()
	wg.Wait()
}
`
