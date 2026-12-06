package driver_test

import "testing"

// TestStdDifferentialHTTPTest: net/http/httptest (M75 T7) against Go:
// handlers run against ResponseRecorders (codes, headers, sniffed
// Content-Type, bodies, WriteString, Flush, Result with trailers),
// NewRequest forms, and a test Server answering clients (several
// requests, concurrent clients, CloseClientConnections, Close with an
// idle and an active client).
func TestStdDifferentialHTTPTest(t *testing.T) {
	goDiffRun(t, httptestProg)
}

const httptestProg = `//go:debug httpmuxgo121=0

package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
)

func plain(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "<html><body>%s %s</body></html>", r.Method, r.URL.Path)
}

func typed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Before", "1")
	w.WriteHeader(http.StatusCreated)
	w.Header().Set("X-After", "dropped from the snapshot")
	fmt.Fprint(w, "{\"ok\":true}")
}

func noContent(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	n, err := w.Write([]byte("not allowed"))
	fmt.Fprintln(w, n, err)
}

func trailers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Trailer", "X-Sum, Content-Length")
	w.Header().Set("Content-Length", "4")
	fmt.Fprint(w, "body")
	w.Header().Set("X-Sum", "42")
	w.Header().Set(http.TrailerPrefix+"X-Late", "late")
}

func flusher(w http.ResponseWriter, r *http.Request) {
	switch f := w.(type) {
	case http.Flusher:
		f.Flush()
	}
	fmt.Fprint(w, "after flush")
}

func form(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "%s host=%q remote=%q proto=%s cl=%d a=%q b=%q", r.Method, r.Host, r.RemoteAddr, r.Proto, r.ContentLength, r.FormValue("a"), r.FormValue("b"))
}

var entered = make(chan bool)
var release = make(chan bool)

func slow(w http.ResponseWriter, r *http.Request) {
	entered <- true
	<-release
	fmt.Fprint(w, "slow done")
}

func show(name string, rr *httptest.ResponseRecorder) {
	res := rr.Result()
	body, _ := io.ReadAll(res.Body)
	keys := make([]string, 0, len(res.Header))
	for k := range res.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Printf("%s: code=%d flushed=%v status=%q cl=%d body=%q\n", name, rr.Code, rr.Flushed, res.Status, res.ContentLength, body)
	for _, k := range keys {
		fmt.Printf("  %s: %q\n", k, res.Header[k])
	}
	if res.Trailer != nil {
		fmt.Printf("  trailer: %q\n", res.Trailer)
	}
	fmt.Printf("  live Content-Type %q, body %q\n", rr.Header().Get("Content-Type"), rr.Body.String())
}

// newMux registers every handler (so that each gets the handler's
// parameter modes).
func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/hello", plain)
	mux.HandleFunc("/typed", typed)
	mux.HandleFunc("/nocontent", noContent)
	mux.HandleFunc("/trailers", trailers)
	mux.HandleFunc("/flusher", flusher)
	mux.HandleFunc("/form", form)
	return mux
}

type result struct {
	i int
	s string
}

func main() {

	r1 := httptest.NewRecorder()
	plain(r1, httptest.NewRequest("GET", "/path/x", nil))
	show("plain", r1)
	r2 := httptest.NewRecorder()
	typed(r2, httptest.NewRequest("GET", "/path/x", nil))
	show("typed", r2)
	r3 := httptest.NewRecorder()
	noContent(r3, httptest.NewRequest("GET", "/path/x", nil))
	show("noContent", r3)
	r4 := httptest.NewRecorder()
	trailers(r4, httptest.NewRequest("GET", "/path/x", nil))
	show("trailers", r4)
	r5 := httptest.NewRecorder()
	flusher(r5, httptest.NewRequest("GET", "/path/x", nil))
	show("flusher", r5)
	rr := httptest.NewRecorder()
	show("untouched", rr)
	rr2 := httptest.NewRecorder()
	rr2.WriteString("<p>string</p>")
	show("writestring", rr2)

	for _, req := range []*http.Request{
		httptest.NewRequest("", "/q?a=1", nil),
		httptest.NewRequest("POST", "http://other.example/f?a=2", strings.NewReader("b=3")),
		httptest.NewRequest("PUT", "/p", io.NopCloser(strings.NewReader("b=4"))),
		httptest.NewRequest("POST", "/n", http.NoBody),
	} {
		if req.Method == "POST" {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rr := httptest.NewRecorder()
		form(rr, req)
		fmt.Println(rr.Body.String())
	}

	ts := httptest.NewServer(newMux())
	fmt.Println(strings.HasPrefix(ts.URL, "http://127.0.0.1:"), ts.Listener.Addr().String() == strings.TrimPrefix(ts.URL, "http://"))
	c := ts.Client()
	for _, p := range []string{"/hello", "/typed", "/missing"} {
		resp, err := c.Get(ts.URL + p)
		if err != nil {
			fmt.Println(err)
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("%s %d %q %q\n", p, resp.StatusCode, resp.Header.Get("Content-Type"), b)
	}
	ch := make(chan result)
	for i := 0; i < 8; i++ {
		go func(i int, u string) {
			resp, err := http.Get(u)
			if err != nil {
				ch <- result{i, err.Error()}
				return
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			ch <- result{i, string(b)}
		}(i, fmt.Sprintf("%s/hello/%d", ts.URL, i))
	}
	results := make([]string, 8)
	for i := 0; i < 8; i++ {
		r := <-ch
		results[r.i] = r.s
	}
	fmt.Println(strings.Join(results, "\n"))
	ts.CloseClientConnections()
	resp, err := http.Get(ts.URL + "/hello")
	if err == nil {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("after CloseClientConnections: %q\n", b)
	}
	ts.Close()
	_, err = http.Get(ts.URL + "/hello")
	fmt.Println("after Close:", err != nil)
	ts.Close()

	us := httptest.NewUnstartedServer(newMux())
	fmt.Println(us.URL == "")
	us.Start()
	resp, err = http.Get(us.URL + "/typed")
	if err == nil {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Printf("unstarted: %d %q\n", resp.StatusCode, b)
	}
	us.Close()
	never := httptest.NewUnstartedServer(newMux())
	never.Close()

	mux2 := http.NewServeMux()
	mux2.HandleFunc("/slow", slow)
	ts2 := httptest.NewServer(mux2)
	url := ts2.URL + "/slow"
	got := make(chan string)
	go func() {
		resp, err := http.Get(url)
		if err != nil {
			got <- err.Error()
			return
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		got <- string(b)
	}()
	<-entered
	// The handler is released while Close waits for it, or before:
	// either way Close returns after the response was written.
	go func() {
		release <- true
	}()
	ts2.Close()
	fmt.Println("active during Close:", <-got)
	fmt.Println("done")
}
`
