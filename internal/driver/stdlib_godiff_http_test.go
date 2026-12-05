package driver_test

import "testing"

// TestStdDifferentialHTTPServer: the net/http server (M34 T3,
// docs/design/0050-networking.md decisions 5-10, 12, 13) against Go's:
// one program serves a ServeMux on loopback and talks to itself over raw
// TCP, printing each response without its Date line: routes and
// subtrees, 404, 405 with a method pattern, the /dir redirect,
// http.Error, Redirect, sorted request headers, query and form values,
// POST bodies with Content-Length and chunked encoding, HEAD, a
// sniffed Content-Type, two requests on one keep-alive connection,
// malformed requests, a Handler type with a mutex hit by concurrent
// clients, and Server.Close ending Serve with ErrServerClosed.
func TestStdDifferentialHTTPServer(t *testing.T) {
	goDiffRun(t, httpServerProg)
}

const httpServerProg = `//go:debug httpmuxgo121=0

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
)

func hello(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "hello %s %s\n", r.Method, r.URL.Path)
}

func root(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "root %s %q\n", r.URL.Path, r.URL.RawQuery)
}

func headers(w http.ResponseWriter, r *http.Request) {
	var keys []string
	for k := range r.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "%s: %v\n", k, r.Header[k])
	}
	fmt.Fprintf(w, "host=%s proto=%s %d.%d uri=%s cl=%d close=%v\n", r.Host, r.Proto, r.ProtoMajor, r.ProtoMinor, r.RequestURI, r.ContentLength, r.Close)
}

func form(w http.ResponseWriter, r *http.Request) {
	a := r.FormValue("a")
	b := r.FormValue("b")
	p := r.PostFormValue("a")
	var keys []string
	for k := range r.Form {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(w, "a=%q b=%q post a=%q keys=%v a's=%v\n", a, b, p, keys, r.Form["a"])
}

func echo(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	w.Header().Set("X-Len", fmt.Sprint(len(body)))
	w.Header().Add("X-Multi", "one")
	w.Header().Add("X-Multi", "two")
	fmt.Fprintf(w, "%s %d %q %v\n", r.Method, r.ContentLength, body, err)
}

func status(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("code") {
	case "201":
		w.Header().Set("Location", "/new")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte("created\n"))
	case "204":
		w.WriteHeader(http.StatusNoContent)
		_, err := w.Write([]byte("x"))
		fmt.Println("204 write:", err)
	case "418":
		http.Error(w, "short and stout", http.StatusTeapot)
	case "html":
		w.Write([]byte("<!DOCTYPE html><title>t</title>"))
	case "png":
		w.Write([]byte("\x89PNG\x0D\x0A\x1A\x0A..."))
	case "empty":
	default:
		w.WriteHeader(299)
	}
}

func redirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "../target?x=1", http.StatusFound)
}

// counter is a Handler: ServeHTTP has a shared receiver, so its state
// is behind a mutex (it runs on every connection's goroutine).
type counter struct {
	mu sync.Mutex //gbc:guards n
	n  int
}

func (c *counter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	c.n++
	n := c.n
	c.mu.Unlock()
	fmt.Fprintf(w, "count %d\n", n)
}

// do sends raw request bytes and returns the response without Date.
func do(addr, req string) string {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return err.Error()
	}
	defer c.Close()
	c.Write([]byte(req))
	b, err := io.ReadAll(c)
	if err != nil {
		return err.Error()
	}
	var out []string
	lines := strings.Split(string(b), "\r\n")
	for _, l := range lines {
		if !strings.HasPrefix(l, "Date: ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "|")
}

func get(addr, path string) string {
	return do(addr, "GET "+path+" HTTP/1.1\r\nHost: example.com\r\nConnection: close\r\n\r\n")
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", root)
	mux.HandleFunc("/hello", hello)
	mux.HandleFunc("/headers", headers)
	mux.HandleFunc("/form", form)
	mux.HandleFunc("/echo", echo)
	mux.HandleFunc("/status", status)
	mux.HandleFunc("/dir/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "dir %s\n", r.URL.Path)
	})
	mux.HandleFunc("/dir/sub/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "sub %s\n", r.URL.Path)
	})
	mux.HandleFunc("/a/b/redirect", redirect)
	mux.HandleFunc("GET /only", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "only %s\n", r.Method)
	})
	mux.Handle("/count", &counter{})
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
		fmt.Println("serve:", srv.Serve(ln))
	})
	addr := <-ready
	for _, p := range []string{"/hello", "/hello?x=1", "/", "/missing/path?q=a+b", "/dir/", "/dir/x/y", "/dir/sub/z", "/dir", "/dir?k=v", "/dir/sub",
		"/status?code=201", "/status?code=204", "/status?code=418", "/status?code=html", "/status?code=png", "/status?code=empty", "/status",
		"/a/b/redirect", "/only", "/form?a=1&b=two+words&a=3", "/form?a=%zz"} {
		fmt.Printf("GET %s\n  %s\n", p, get(addr, p))
	}
	fmt.Println(do(addr, "GET /headers?h=1 HTTP/1.1\r\nHost: example.com:80\r\nUser-Agent: test/1.0\r\nX-B: 2\r\nx-a: 1\r\nx-a: 1b\r\nAccept:   spaced  \r\nConnection: close\r\n\r\n"))
	fmt.Println(do(addr, "GET /headers HTTP/1.0\r\n\r\n"))
	fmt.Println(do(addr, "POST /only HTTP/1.1\r\nHost: h\r\nConnection: close\r\nContent-Length: 0\r\n\r\n"))
	fmt.Println(do(addr, "HEAD /only HTTP/1.1\r\nHost: h\r\nConnection: close\r\n\r\n"))
	fmt.Println(do(addr, "HEAD /hello HTTP/1.1\r\nHost: h\r\nConnection: close\r\n\r\n"))
	fmt.Println(do(addr, "POST /echo HTTP/1.1\r\nHost: h\r\nConnection: close\r\nContent-Length: 11\r\n\r\nhello world"))
	fmt.Println(do(addr, "POST /echo HTTP/1.1\r\nHost: h\r\nConnection: close\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n7;ext=1\r\n, world\r\n0\r\n\r\n"))
	fmt.Println(do(addr, "PUT /echo HTTP/1.1\r\nHost: h\r\nConnection: close\r\n\r\n"))
	fmt.Println(do(addr, "POST /form?a=q HTTP/1.1\r\nHost: h\r\nConnection: close\r\nContent-Type: application/x-www-form-urlencoded\r\nContent-Length: 13\r\n\r\na=body&c=more"))
	fmt.Println(do(addr, "GET /hello HTTP/1.1\r\nHost: h\r\n\r\nGET /dir/k HTTP/1.1\r\nHost: h\r\nConnection: close\r\n\r\n"))
	fmt.Println(do(addr, "GET /hello HTTP/1.0\r\nConnection: keep-alive\r\n\r\nGET /hello HTTP/1.0\r\n\r\n"))
	fmt.Println(do(addr, "GARBAGE\r\n\r\n"))
	fmt.Println(do(addr, "GET /hello HTTP/1.1\r\n\r\n"))
	fmt.Println(do(addr, "GET /hello HTTP/2.0\r\nHost: h\r\n\r\n"))
	fmt.Println(do(addr, "GET /hello HTTP/x\r\nHost: h\r\n\r\n"))
	fmt.Println(do(addr, "GET /hello HTTP/1.1\r\nHost: h\r\nBad Header: x\r\n\r\n"))
	fmt.Println(do(addr, "POST /echo HTTP/1.1\r\nHost: h\r\nContent-Length: x\r\n\r\n"))
	fmt.Println(do(addr, "GET * HTTP/1.1\r\nHost: h\r\n\r\n"))

	var cw sync.WaitGroup
	results := make(chan bool, 16)
	for i := 0; i < 16; i++ {
		cw.Go(func() {
			r := get(addr, "/count")
			results <- strings.HasPrefix(r, "HTTP/1.1 200 OK")
		})
	}
	cw.Wait()
	close(results)
	n := 0
	for r := range results {
		if r {
			n++
		}
	}
	fmt.Println("concurrent ok:", n)
	fmt.Println(get(addr, "/count"))
	srv.Close()
	wg.Wait()
	fmt.Println(srv.ListenAndServe() == http.ErrServerClosed)
}
`
