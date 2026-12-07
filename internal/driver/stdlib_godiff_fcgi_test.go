package driver_test

import "testing"

// TestStdDifferentialFCGI: net/http/fcgi (M75 T12) against Go: a
// FastCGI client in the program sends requests to fcgi.Serve over
// loopback (params split across records, stdin in small records) and
// prints the stdout stream (the Date line removed), stderr and the
// end-request record: ProcessEnv, a POST body, a status and header
// set by the handler, an empty response, a sniffed type, the mux's
// 404, a request without REQUEST_METHOD (500 and stderr), a body over
// one record, two requests on a kept connection, FCGI_GET_VALUES, an
// unknown role, an abort, and concurrent connections.
func TestStdDifferentialFCGI(t *testing.T) {
	goDiffRun(t, fcgiProg)
}

const fcgiProg = `package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/fcgi"
	"sort"
	"strings"
	"sync"
)

// rec builds a FastCGI record.
func rec(t byte, id int, content []byte) []byte {
	n := len(content)
	pad := (8 - n%8) % 8
	b := []byte{1, t, byte(id >> 8), byte(id), byte(n >> 8), byte(n), byte(pad), 0}
	b = append(b, content...)
	for i := 0; i < pad; i++ {
		b = append(b, 0)
	}
	return b
}

func appendLen(b []byte, n int) []byte {
	if n > 127 {
		return append(b, byte(n>>24)|0x80, byte(n>>16), byte(n>>8), byte(n))
	}
	return append(b, byte(n))
}

// pairs encodes name-value pairs given as k1, v1, k2, v2, ...
func pairs(kv []string) []byte {
	var b []byte
	for i := 0; i+1 < len(kv); i += 2 {
		b = appendLen(b, len(kv[i]))
		b = appendLen(b, len(kv[i+1]))
		b = append(b, kv[i]...)
		b = append(b, kv[i+1]...)
	}
	return b
}

// requestRecords builds a whole request: begin, params (split in two
// records), stdin in 7-byte records, the end of stdin.
func requestRecords(id int, role int, keep bool, params []string, body string) []byte {
	flags := byte(0)
	if keep {
		flags = 1
	}
	out := rec(1, id, []byte{byte(role >> 8), byte(role), flags, 0, 0, 0, 0, 0})
	p := pairs(params)
	half := len(p) / 2
	out = append(out, rec(4, id, p[:half])...)
	out = append(out, rec(4, id, p[half:])...)
	out = append(out, rec(4, id, nil)...)
	for len(body) > 0 {
		n := len(body)
		if n > 7 {
			n = 7
		}
		out = append(out, rec(5, id, []byte(body[:n]))...)
		body = body[n:]
	}
	out = append(out, rec(5, id, nil)...)
	return out
}

// readRecords reads records until an end-request record (or EOF) and
// describes them: the stdout stream (Date line removed), stderr, other
// records.
func readRecords(c net.Conn) string {
	var stdout, stderr []byte
	var other []string
	for {
		h := make([]byte, 8)
		if _, err := io.ReadFull(c, h); err != nil {
			other = append(other, "read: "+err.Error())
			break
		}
		n := int(h[4])<<8 | int(h[5])
		body := make([]byte, n+int(h[6]))
		if _, err := io.ReadFull(c, body); err != nil {
			other = append(other, "read body: "+err.Error())
			break
		}
		content := body[:n]
		id := int(h[2])<<8 | int(h[3])
		switch h[1] {
		case 6:
			stdout = append(stdout, content...)
		case 7:
			stderr = append(stderr, content...)
		case 3:
			other = append(other, fmt.Sprintf("end id=%d app=%d proto=%d", id, int(content[3]), content[4]))
		default:
			other = append(other, fmt.Sprintf("type=%d id=%d content=%q", h[1], id, content))
		}
		if h[1] == 3 {
			break
		}
	}
	var lines []string
	for _, l := range strings.Split(string(stdout), "\r\n") {
		if !strings.HasPrefix(l, "Date: ") {
			lines = append(lines, l)
		}
	}
	return fmt.Sprintf("stdout=%q stderr=%q %s", strings.Join(lines, "|"), string(stderr), strings.Join(other, "; "))
}

func dial(addr string) net.Conn {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		panic(err)
	}
	return c
}

func base(method, uri string) []string {
	return []string{"REQUEST_METHOD", method, "SERVER_PROTOCOL", "HTTP/1.1", "REQUEST_URI", uri, "HTTP_HOST", "example.com", "REMOTE_ADDR", "10.0.0.1", "REMOTE_PORT", "4242"}
}

// one sends one request on a new connection and prints the answer.
func one(addr, name string, params []string, body string) {
	c := dial(addr)
	c.Write(requestRecords(1, 1, false, params, body))
	fmt.Println(name+":", readRecords(c))
	c.Close()
}

func serve(ready chan string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		env := fcgi.ProcessEnv(r)
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k+"="+env[k])
		}
		sort.Strings(keys)
		fmt.Fprintf(w, "%s %s host=%s remote=%s foo=%q q=%s env=%v\n", r.Method, r.URL.Path, r.Host, r.RemoteAddr, r.Header.Get("X-Foo"), r.URL.Query().Get("q"), keys)
	})
	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		fmt.Fprintf(w, "len=%d body=%q err=%v ct=%s cl=%d\n", len(b), b, err, r.Header.Get("Content-Type"), r.ContentLength)
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Custom", "yes")
		w.Header().Set("Content-Type", "text/x-test")
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("not here\n"))
	})
	mux.HandleFunc("/empty", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/html", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><body>hi</body></html>"))
		w.Write([]byte(" and more"))
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 70000)))
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	ready <- l.Addr().String()
	fmt.Println("serve:", fcgi.Serve(l, mux))
}

func main() {
	ready := make(chan string)
	go serve(ready)
	addr := <-ready

	one(addr, "info", append(base("GET", "/info?q=v"), "QUERY_STRING", "q=v", "HTTP_X_FOO", "bar", "REMOTE_USER", "alice", "DOCUMENT_ROOT", "/srv"), "")
	one(addr, "post", append(base("POST", "/post"), "CONTENT_TYPE", "text/plain", "CONTENT_LENGTH", "23"), "hello, fastcgi world!!!")
	one(addr, "status", base("GET", "/status"), "")
	one(addr, "empty", base("GET", "/empty"), "")
	one(addr, "html", base("GET", "/html"), "")
	one(addr, "missing", base("GET", "/nope"), "")
	one(addr, "no method", []string{"SERVER_PROTOCOL", "HTTP/1.1", "REQUEST_URI", "/info"}, "")

	c := dial(addr)
	c.Write(requestRecords(1, 1, false, base("GET", "/big"), ""))
	out := readRecords(c)
	fmt.Println("big:", len(out), strings.Count(out, "x"))
	c.Close()

	// Two requests on one kept connection.
	c = dial(addr)
	c.Write(requestRecords(5, 1, true, base("GET", "/info?q=1"), ""))
	fmt.Println("keep 1:", readRecords(c))
	c.Write(requestRecords(6, 1, false, base("GET", "/info?q=2"), ""))
	fmt.Println("keep 2:", readRecords(c))
	c.Close()

	// Management record, unknown role, abort.
	c = dial(addr)
	c.Write(rec(9, 0, pairs([]string{"FCGI_MPXS_CONNS", ""})))
	h := make([]byte, 8)
	io.ReadFull(c, h)
	body := make([]byte, int(h[4])<<8|int(h[5])+int(h[6]))
	io.ReadFull(c, body)
	fmt.Printf("get values: type=%d %q\n", h[1], body[:int(h[4])<<8|int(h[5])])
	c.Write(rec(1, 2, []byte{0, 2, 1, 0, 0, 0, 0, 0}))
	fmt.Println("authorizer:", readRecords(c))
	c.Write(rec(1, 3, []byte{0, 1, 0, 0, 0, 0, 0, 0}))
	c.Write(rec(2, 3, nil))
	fmt.Println("abort:", readRecords(c))
	fmt.Println("after abort:", readRecords(c))
	c.Close()

	var wg sync.WaitGroup
	res := make(chan string, 4)
	for i := 0; i < 4; i++ {
		wg.Go(func() {
			c := dial(addr)
			c.Write(requestRecords(1, 1, false, base("GET", fmt.Sprintf("/info?q=c%d", i)), ""))
			res <- readRecords(c)
			c.Close()
		})
	}
	wg.Wait()
	close(res)
	var all []string
	for r := range res {
		all = append(all, r)
	}
	sort.Strings(all)
	for _, r := range all {
		fmt.Println("concurrent:", r)
	}
}
`
