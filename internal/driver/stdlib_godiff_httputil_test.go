package driver_test

import "testing"

// TestStdDifferentialHTTPUtil: net/http/httputil (M75 T8) against Go:
// dumps of requests (built, parsed, outgoing) and responses with and
// without bodies, the chunked writer and reader (round trip and
// malformed input), ProxyRequest.SetURL/SetXForwarded, and a reverse
// proxy in front of a loopback backend (path joining, X-Forwarded-For,
// hop-by-hop removal both ways, bodies, concurrent clients, a dead
// backend and a proxy with no target answered 502).
func TestStdDifferentialHTTPUtil(t *testing.T) {
	goDiffRun(t, httputilProg)
}

const httputilProg = `package main

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
)

// GBC's client does not ask for compression; Go's transport adds
// Accept-Encoding: gzip.
func out(b []byte) string {
	return strings.ReplaceAll(string(b), "Accept-Encoding: gzip\r\n", "")
}

type printer struct{}

func (printer) Write(p []byte) (int, error) {
	fmt.Printf("  wrote %q\n", p)
	return len(p), nil
}

func dumps() {
	req, _ := http.NewRequest("POST", "http://example.com/p?q=1", strings.NewReader("hello"))
	req.Header.Set("X-A", "1")
	req.Header.Add("X-A", " two \n lines ")
	b, err := httputil.DumpRequest(req, true)
	fmt.Printf("DumpRequest body: %q %v\n", b, err)
	b, err = httputil.DumpRequest(req, false)
	fmt.Printf("DumpRequest no body: %q %v\n", b, err)
	b, err = httputil.DumpRequestOut(req, true)
	fmt.Printf("DumpRequestOut body: %q %v\n", out(b), err)
	b, err = httputil.DumpRequestOut(req, false)
	fmt.Printf("DumpRequestOut no body: %q %v\n", out(b), err)
	rest, _ := io.ReadAll(req.Body)
	fmt.Printf("body after dumps: %q\n", rest)

	ok, _ := http.NewRequest("POST", "https://example.com/s", strings.NewReader("payload"))
	ok.Header.Set("X-Z", "last")
	ok.Header.Set("Content-Type", "text/plain")
	ok.Close = true
	b, err = httputil.DumpRequestOut(ok, true)
	fmt.Printf("DumpRequestOut valid body: %q %v\n", out(b), err)
	b, err = httputil.DumpRequestOut(ok, false)
	fmt.Printf("DumpRequestOut valid no body: %q %v\n", out(b), err)
	rest, _ = io.ReadAll(ok.Body)
	fmt.Printf("body after: %q\n", rest)

	get, _ := http.NewRequest("GET", "http://example.com/g", nil)
	get.Header.Set("User-Agent", "dumper/1")
	b, err = httputil.DumpRequestOut(get, true)
	fmt.Printf("DumpRequestOut GET: %q %v\n", out(b), err)
	b, err = httputil.DumpRequest(get, true)
	fmt.Printf("DumpRequest GET: %q %v\n", b, err)

	in, err := http.ReadRequest(bufio.NewReader(strings.NewReader("PUT /x/y?z=1 HTTP/1.1\r\nHost: h.example\r\nX-M: 1\r\nX-M: 2\r\nContent-Length: 4\r\n\r\ndata")))
	if err != nil {
		fmt.Println(err)
		return
	}
	b, err = httputil.DumpRequest(in, true)
	fmt.Printf("DumpRequest parsed: %q %v\n", b, err)
	b, err = httputil.DumpRequest(in, true)
	fmt.Printf("DumpRequest parsed again: %q %v\n", b, err)

	for _, raw := range []string{
		"HTTP/1.1 200 OK\r\nContent-Length: 5\r\nX-B: y\r\n\r\nhello",
		"HTTP/1.1 204 No Content\r\nX-C: z\r\n\r\n",
		"HTTP/1.0 200 OK\r\nX-D: w\r\n\r\nto the end",
		"HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n",
	} {
		r1, _ := http.NewRequest("GET", "http://example.com/", nil)
		resp, err := http.ReadResponse(bufio.NewReader(strings.NewReader(raw)), r1)
		if err != nil {
			fmt.Println(err)
			continue
		}
		b, err := httputil.DumpResponse(resp, false)
		fmt.Printf("DumpResponse no body: %q %v\n", b, err)
		b, err = httputil.DumpResponse(resp, true)
		fmt.Printf("DumpResponse body: %q %v\n", b, err)
		rest, _ := io.ReadAll(resp.Body)
		fmt.Printf("  body after: %q, ContentLength %d\n", rest, resp.ContentLength)
	}
}

func chunked() {
	fmt.Println("chunked writer:")
	w := httputil.NewChunkedWriter(printer{})
	w.Write([]byte("hello"))
	w.Write([]byte(""))
	w.Write([]byte(strings.Repeat("x", 20)))
	w.Close()

	for _, in := range []string{
		"5\r\nhello\r\n6;ext=1\r\n world\r\n0\r\n\r\n",
		"3  \r\nabc\r\n0\r\n",
		"5\r\nhel",
		"5\r\nhelloXX0\r\n",
		"zz\r\nhello\r\n",
		"5\nhello\r\n",
		"5\r\r\nhello\r\n",
		"\r\nhello\r\n",
		"11112222333344445\r\n",
		strings.Repeat("a", 5000) + "\r\n",
		"1\r\na\r\n",
		"",
	} {
		data, err := io.ReadAll(httputil.NewChunkedReader(strings.NewReader(in)))
		fmt.Printf("chunked %q: %q %v\n", in[:min(len(in), 24)], data, err)
	}
	r := httputil.NewChunkedReader(strings.NewReader("3\r\nabc\r\n4\r\ndefg\r\n0\r\n"))
	p := make([]byte, 2)
	for {
		n, err := r.Read(p)
		fmt.Printf("  read %q %v\n", p[:n], err)
		if err != nil {
			break
		}
	}
}

func proxyRequest() {
	in := httptest.NewRequest("GET", "http://front.example/dir/sub?x=1", nil)
	in.Header.Set("X-Forwarded-For", "1.1.1.1")
	outReq := httptest.NewRequest("GET", "http://front.example/dir/sub?x=1", nil)
	outReq.Header.Set("X-Forwarded-For", "2.2.2.2")
	pr := &httputil.ProxyRequest{In: in, Out: outReq}
	u, _ := url.Parse("http://back.example/base/?k=v")
	pr.SetURL(u)
	pr.SetXForwarded()
	fmt.Printf("ProxyRequest: %s host=%q xff=%q xfh=%q xfp=%q\n", pr.Out.URL, pr.Out.Host,
		pr.Out.Header.Get("X-Forwarded-For"), pr.Out.Header.Get("X-Forwarded-Host"), pr.Out.Header.Get("X-Forwarded-Proto"))
	pr.In.RemoteAddr = "no port"
	pr.SetXForwarded()
	fmt.Printf("ProxyRequest bad addr: xff=%q\n", pr.Out.Header.Values("X-Forwarded-For"))
}

func backend(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("X-Backend", "yes")
	w.Header().Set("Keep-Alive", "timeout=5")
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(w, "%s %s xff=%q hop=%q keep=%q te=%q ua=%q host127=%v body=%q",
		r.Method, r.URL.RequestURI(), r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Hop"),
		r.Header.Get("X-Keep"), r.Header.Get("Te"), r.Header.Get("User-Agent"),
		strings.HasPrefix(r.Host, "127.0.0.1:"), body)
}

type result struct {
	i int
	s string
}

func do(req *http.Request) string {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err.Error()
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return fmt.Sprintf("%d backend=%q keepalive=%q body=%q", resp.StatusCode, resp.Header.Get("X-Backend"), resp.Header.Get("Keep-Alive"), b)
}

func proxy() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", backend)
	back := httptest.NewServer(mux)
	bu, _ := url.Parse(back.URL + "/base")
	front := httptest.NewServer(httputil.NewSingleHostReverseProxy(bu))

	req, _ := http.NewRequest("GET", front.URL+"/dir?x=1", nil)
	req.Header.Set("Connection", "X-Hop")
	req.Header.Set("X-Hop", "1")
	req.Header.Set("Te", "trailers")
	req.Header.Set("X-Keep", "kept")
	req.Header.Set("X-Forwarded-For", "9.9.9.9")
	fmt.Println("GET:", do(req))
	post, _ := http.NewRequest("POST", front.URL+"/up", strings.NewReader("payload"))
	fmt.Println("POST:", do(post))

	ch := make(chan result)
	for i := 0; i < 4; i++ {
		go func(i int, u string) {
			r, _ := http.NewRequest("GET", u, nil)
			ch <- result{i, do(r)}
		}(i, fmt.Sprintf("%s/c/%d", front.URL, i))
	}
	res := make([]string, 4)
	for i := 0; i < 4; i++ {
		r := <-ch
		res[r.i] = r.s
	}
	fmt.Println(strings.Join(res, "\n"))
	front.Close()
	back.Close()

	dead := httptest.NewServer(http.NewServeMux())
	du, _ := url.Parse(dead.URL)
	dead.Close()
	front2 := httptest.NewServer(httputil.NewSingleHostReverseProxy(du))
	r2, _ := http.NewRequest("GET", front2.URL+"/x", nil)
	fmt.Println("dead backend:", do(r2))
	front2.Close()

	front3 := httptest.NewServer(&httputil.ReverseProxy{})
	r3, _ := http.NewRequest("GET", front3.URL+"/x", nil)
	fmt.Println("no target:", do(r3))
	front3.Close()
}

func main() {
	dumps()
	chunked()
	proxyRequest()
	proxy()
}
`
