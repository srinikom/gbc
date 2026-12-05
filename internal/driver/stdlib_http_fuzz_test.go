package driver_test

import (
	"bufio"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// httpFuzzProg serves a ServeMux on loopback, prints its address and
// serves until its standard input closes (M34 T5).
const httpFuzzProg = `package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
)

func echo(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(r.Body)
	w.Header().Set("X-Len", fmt.Sprint(len(b)))
	fmt.Fprintf(w, "%s %s %d %v %v\n", r.Method, r.URL.Path, r.ContentLength, err, r.FormValue("a"))
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", echo)
	mux.HandleFunc("/dir/", echo)
	mux.HandleFunc("GET /get", echo)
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
	fmt.Println(<-ready)
	io.ReadAll(os.Stdin)
	srv.Close()
	wg.Wait()
}
`

// FuzzHTTPRequest: arbitrary bytes sent to a GBC HTTP server (M34 T5,
// docs/design/0050-networking.md decision 6) get either no answer or
// answers that start with a status line, and the server keeps serving
// (a valid request after each input is answered 200). The program runs
// with the leak check (and ASan with GBC_SANITIZE=1). The seeds run in
// go test; fuzz with go test ./internal/driver -run '^$' -fuzz
// FuzzHTTPRequest.
func FuzzHTTPRequest(f *testing.F) {
	for _, s := range []string{
		"GET / HTTP/1.1\r\nHost: h\r\n\r\n",
		"GET /dir/x?a=1 HTTP/1.1\r\nHost: h\r\nConnection: close\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: h\r\nContent-Length: 3\r\n\r\nabc",
		"POST /?a=2 HTTP/1.1\r\nHost: h\r\nContent-Type: application/x-www-form-urlencoded\r\nContent-Length: 3\r\n\r\na=1",
		"POST / HTTP/1.1\r\nHost: h\r\nTransfer-Encoding: chunked\r\n\r\n3\r\nabc\r\n0\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: h\r\nTransfer-Encoding: chunked\r\n\r\nzz\r\n",
		"GET /hello HTTP/1.1\r\nHost: h\r\n\r\nGET /dir HTTP/1.0\r\n\r\n",
		"PUT /get HTTP/1.1\r\nHost: h\r\n\r\n",
		"GET / HTTP/9.9\r\n\r\n",
		"GARBAGE\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: h\r\nContent-Length: 99999999999\r\n\r\n",
		"GET / HTTP/1.1\r\nBad Header\r\n\r\n",
		"\x00\xff\r\n\r\n",
		"",
	} {
		f.Add([]byte(s))
	}
	c := startCoproc(f, "httpfuzz", httpFuzzProg)
	line, err := c.out.ReadString('\n')
	if err != nil {
		f.Fatal(err)
	}
	addr := strings.TrimSpace(line)
	f.Fuzz(func(t *testing.T, data []byte) {
		c.mu.Lock()
		defer c.mu.Unlock()
		got := rawExchange(t, addr, data)
		if got != "" && !strings.HasPrefix(got, "HTTP/1.") {
			t.Fatalf("input %q: answer %q does not start with a status line", data, got)
		}
		alive := rawExchange(t, addr, []byte("GET /alive HTTP/1.1\r\nHost: h\r\nConnection: close\r\n\r\n"))
		if !strings.HasPrefix(alive, "HTTP/1.1 200 OK\r\n") {
			t.Fatalf("after input %q: the server answers %q", data, alive)
		}
	})
}

// rawExchange sends data on a new connection, closes the sending side
// and returns everything the server writes before closing.
func rawExchange(t *testing.T, addr string, data []byte) string {
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second))
	conn.Write(data)
	conn.(*net.TCPConn).CloseWrite()
	b, err := io.ReadAll(bufio.NewReader(conn))
	if err != nil && !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("input %q: %v", data, err)
	}
	return string(b)
}
