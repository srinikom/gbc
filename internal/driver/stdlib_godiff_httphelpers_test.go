package driver_test

import "testing"

// TestStdDifferentialHTTPHelpers: net/http's request, response and
// header helpers (M99 T9, docs/design/0078-os-net-http-slog-coverage.md):
// BasicAuth round trips and malformed Authorization headers
// (prefix case, bad base64, no colon), Header.Write ordering, value
// cleaning and invalid keys, WriteSubset exclusions, WriteProxy bytes,
// Response.Location without a request (absolute, relative, invalid),
// URL.Parse and ResolveReference over RFC 3986's examples,
// NewRequestWithContext, ProtocolError.Is, the connection-pool no-ops,
// Transport.Clone and PostForm.
func TestStdDifferentialHTTPHelpers(t *testing.T) {
	goDiffRun(t, httpHelpersProg)
}

// TestStdDifferentialHTTPCrossOrigin: CrossOriginProtection over Go's
// csrf_test.go tables (Sec-Fetch-Site, Origin against Host, safe
// methods, trusted origins, bypass patterns with redirects, wildcards
// and methods, a conflicting pattern's panic, SetDenyHandler and its
// reset, Check, AddTrustedOrigin's errors) and bypasses added while
// another goroutine's requests are checked.
func TestStdDifferentialHTTPCrossOrigin(t *testing.T) {
	goDiffRun(t, httpCrossOriginProg)
}

// TestStdDifferentialHTTPProxy: proxies and file transports. A
// loopback proxy receives the requests of a Transport with
// ProxyURL (absolute request line, Proxy-Authorization from the
// proxy URL's user), of its Clone and of a Client over it;
// Response.Location resolves against the request sent; a refused proxy
// is a "proxyconnect tcp" error and a Proxy function's error aborts
// the request. NewFileTransport and NewFileTransportFS registered with
// RegisterProtocol (a second registration panics) serve files,
// directories, redirects, 404s, ranges and conditional requests;
// ErrSkipAltProtocol hands a request back. ProxyFromEnvironment over
// golang.org/x/net/http/httpproxy's tables (NO_PROXY hosts, domains,
// wildcards, IPs with ports, CIDRs; proxies without a scheme; "*"; the
// CGI refusal; the environment read once), and DefaultClient and
// DefaultTransport going through HTTP_PROXY.
func TestStdDifferentialHTTPProxy(t *testing.T) {
	run := goDiffProgram(t, httpProxyProg, nil)
	run()
	run("envget")
	var hosts []string
	for _, h := range []string{"localhost", "127.0.0.1", "127.0.0.2", "[::1]", "[::2]", "192.168.1.1", "192.168.1.2", "192.168.1.3", "192.168.1.4", "10.0.0.2", "[2001:db8::52:0:1]", "[2001:db8::52:0:2]", "[2001:db8::52:0:3]", "[2002:db8:a::123]", "[fe80::424b:c8be:1643:a1b6]", "barbaz.net", "www.barbaz.net", "foobar.com", "www.foobar.com", "foofoobar.com", "baz.com", "localhost.net", "local.localhost", "barbarbaz.net", "wildcard.io", "nested.wildcard.io", "awildcard.io"} {
		hosts = append(hosts, "http://"+h+"/", "https://"+h+"/", "http://"+h+":80/", "https://"+h+":443/")
	}
	run(append([]string{"env", "http://proxy.example:3128", "https://sproxy.example", "foobar.com, .barbaz.net, *.wildcard.io, 192.168.1.1, 192.168.1.2:81, 192.168.1.3:80, 10.0.0.0/30, 2001:db8::52:0:1, [2001:db8::52:0:2]:443, [2001:db8::52:0:3]:80, 2002:db8:a::45/64", ""}, hosts...)...)
	run("env", "cache.corp.example.com:1234", "", "", "", "http://x/", "https://x/", "ftp://x/")
	run("env", "http.proxy.tld", "secure.proxy.tld", "*", "", "http://x/", "https://x/")
	run("env", "http://u:p@p.example", "x y:%zz", "", "POST", "http://x/", "https://x/")
	run("env", "socks5://127.0.0.1", "https://cache.corp.example.com", "a.b,,:80, [::1]:443,  .C.d ", "", "http://a.b/", "http://x.a.b:80/", "http://x.c.d/", "https://c.d/", "http://[::1]:443/")
}

const httpHelpersProg = `//go:debug httpmuxgo121=0

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"strings"
)

func main() {
	r, _ := http.NewRequest("GET", "http://example.com/a/b?x=1", nil)
	u, p, ok := r.BasicAuth()
	fmt.Printf("%q %q %v\n", u, p, ok)
	r.SetBasicAuth("Aladdin", "open sesame")
	fmt.Println(r.Header.Get("Authorization"))
	u, p, ok = r.BasicAuth()
	fmt.Printf("%q %q %v\n", u, p, ok)
	for _, h := range []string{"Basic", "basic QWxhZGRpbjpvcGVuIHNlc2FtZQ==", "BASIC QWxhZGRpbjpvcGVuIHNlc2FtZQ==", "Basic !!!", "Basic Zm9v", "Bearer x", "Basic Og=="} {
		r.Header.Set("Authorization", h)
		u, p, ok = r.BasicAuth()
		fmt.Printf("%q: %q %q %v\n", h, u, p, ok)
	}
	var b bytes.Buffer
	h := http.Header{"B": {"2", " x\r\ny "}, "A": {"1"}, "Bad Key": {"v"}, "C": {}}
	h.Write(&b)
	fmt.Printf("%q\n", b.String())
	b.Reset()
	h.WriteSubset(&b, map[string]bool{"A": true, "b": true})
	fmt.Printf("%q\n", b.String())
	b.Reset()
	req, _ := http.NewRequest("POST", "http://example.com/p?q=1", strings.NewReader("body"))
	req.Header.Set("X-A", "1")
	req.WriteProxy(&b)
	fmt.Printf("%q\n", b.String())
	resp := &http.Response{Header: http.Header{}}
	_, err := resp.Location()
	fmt.Println(err, err == http.ErrNoLocation)
	for _, l := range []string{"http://other/x", "/abs", "rel/y", "../up", "?q=2", "//host2/p", "%zz"} {
		resp.Header.Set("Location", l)
		lu, err := resp.Location()
		fmt.Println(l, lu, err)
	}
	base, _ := url.Parse("http://a/b/c/d;p?q")
	for _, l := range []string{"g", "./g", "g/", "/g", "//g", "?y", "g?y", "#s", "g#s", ";x", "", ".", "./", "..", "../", "../g", "../..", "../../g", "../../../g", "/./g", "g.", ".g", "g/../h", "mailto:x@y"} {
		x, err := base.Parse(l)
		fmt.Println(l, x, err)
		ref, _ := url.Parse(l)
		fmt.Println(base.ResolveReference(ref))
	}
	ctx := context.WithValue(context.Background(), "k", "v")
	r2, err := http.NewRequestWithContext(ctx, "GET", "http://x/", nil)
	fmt.Println(r2.Context().Value("k"), err)
	pe := &http.ProtocolError{ErrorString: "x"}
	fmt.Println(pe.Is(errors.New("y")), errors.Is(pe, errors.New("x")))
	http.DefaultClient.CloseIdleConnections()
	t := &http.Transport{}
	t.CloseIdleConnections()
	t2 := t.Clone()
	_ = t2
	_, err = http.PostForm("http://127.0.0.1:1/", url.Values{"a": {"1"}})
	fmt.Println(err != nil)
}
`

const httpCrossOriginProg = `//go:debug httpmuxgo121=0

package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
)

func okHandler(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func newReq(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.URL.Scheme = ""
	req.URL.Host = ""
	return req
}

func serve(h http.Handler, method, path, site, origin string) string {
	req := newReq(method, "https://example.com"+path)
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return fmt.Sprintf("%d %q", w.Code, w.Body.String())
}

func main() {
	p := http.NewCrossOriginProtection()
	h := p.Handler(http.HandlerFunc(okHandler))
	for _, tc := range [][3]string{
		{"POST", "same-origin", ""}, {"POST", "none", ""}, {"POST", "cross-site", ""}, {"POST", "same-site", ""},
		{"POST", "", ""}, {"POST", "", "https://example.com"}, {"POST", "", "https://attacker.example"}, {"POST", "", "null"},
		{"GET", "cross-site", ""}, {"HEAD", "cross-site", ""}, {"OPTIONS", "cross-site", ""}, {"PUT", "cross-site", ""},
	} {
		fmt.Println(tc, serve(h, tc[0], "/", tc[1], tc[2]))
	}
	p2 := http.NewCrossOriginProtection()
	fmt.Println(p2.AddTrustedOrigin("https://trusted.example"))
	h2 := p2.Handler(http.HandlerFunc(okHandler))
	for _, tc := range [][2]string{{"https://trusted.example", ""}, {"https://trusted.example", "cross-site"}, {"https://attacker.example", ""}, {"https://attacker.example", "cross-site"}} {
		fmt.Println(tc, serve(h2, "POST", "/", tc[1], tc[0]))
	}
	p3 := http.NewCrossOriginProtection()
	for _, pat := range []string{"/bypass/", "/only/{foo}", "/no-trailing", "/yes-trailing/", "PUT /put-only/", "GET /get-only/", "POST /post-only/"} {
		p3.AddInsecureBypassPattern(pat)
	}
	h3 := p3.Handler(http.HandlerFunc(okHandler))
	for _, tc := range [][2]string{{"/bypass/", ""}, {"/bypass/", "cross-site"}, {"/api/", ""}, {"/api/", "cross-site"},
		{"/foo/../bypass/bar", ""}, {"/bypass", ""}, {"/foo/../api/bar", ""}, {"/api", ""}, {"/only/123", ""}, {"/only/123/foo", ""},
		{"/no-trailing", ""}, {"/no-trailing/", ""}, {"/yes-trailing/", ""}, {"/yes-trailing", ""}, {"/post-only/", ""}, {"/put-only/", ""}, {"/get-only/", ""}} {
		fmt.Println(tc, serve(h3, "POST", tc[0], tc[1], "https://attacker.example"))
	}
	func() {
		defer func() { fmt.Println("recovered:", recover() != nil) }()
		p3.AddInsecureBypassPattern("/bypass/")
	}()
	p4 := http.NewCrossOriginProtection()
	h4 := p4.Handler(http.HandlerFunc(okHandler))
	fmt.Println(serve(h4, "POST", "/", "cross-site", ""))
	p4.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		io.WriteString(w, "custom error")
	}))
	fmt.Println(serve(h4, "POST", "/", "cross-site", ""))
	fmt.Println(serve(h4, "GET", "/", "", ""))
	p4.SetDenyHandler(nil)
	fmt.Println(serve(h4, "POST", "/", "cross-site", ""))
	r := newReq("POST", "https://example.com/")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	fmt.Println(p4.Check(r))
	// bypasses added while requests are in flight (Go's
	// TestCrossOriginProtectionAddingBypassesConcurrently)
	p5 := http.NewCrossOriginProtection()
	h5 := p5.Handler(http.HandlerFunc(okHandler))
	fmt.Println(serve(h5, "POST", "/", "cross-site", "https://concurrent.example"))
	start := make(chan bool)
	done := make(chan bool)
	h6 := p5.Handler(http.HandlerFunc(okHandler)) // the goroutine's handler, sharing p5
	go func() {
		close(start)
		for i := 0; i < 10; i++ {
			serve(h6, "POST", "/", "cross-site", "https://concurrent.example")
		}
		close(done)
	}()
	<-start
	p5.AddTrustedOrigin("https://concurrent.example")
	p5.AddInsecureBypassPattern("/foo/")
	<-done
	fmt.Println(serve(h5, "POST", "/", "cross-site", "https://concurrent.example"))
	fmt.Println(serve(h5, "POST", "/foo/x", "cross-site", "https://other.example"))
	for _, o := range []string{"https://example.com", "https://example.com:8080", "http://example.com", "example.com", "https://", "https://example.com/", "https://example.com/path", "https://example.com?query=value", "https://example.com#fragment", "https://ex ample.com", "", "null"} {
		fmt.Println(o, p4.AddTrustedOrigin(o))
	}
}
`

const httpProxyProg = `//go:debug httpmuxgo121=0

package main

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// proxy accepts n connections on a loopback listener; for each it
// sends the request head it read to heads and answers with body.
const answer = "HTTP/1.1 302 Found\r\nLocation: ../next?a=1\r\nContent-Length: 5\r\n\r\nproxy"

func proxy(n int, heads chan string) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println(err)
		return ""
	}
	addr := ln.Addr().String()
	go func() {
		for i := 0; i < n; i++ {
			c, err := ln.Accept()
			if err != nil {
				break
			}
			var got []byte
			buf := make([]byte, 1024)
			for !strings.Contains(string(got), "\r\n\r\n") {
				k, err := c.Read(buf)
				got = append(got, buf[:k]...)
				if err != nil {
					break
				}
			}
			heads <- string(got)
			if strings.Contains(string(got), " /c ") || strings.Contains(string(got), "/c HTTP") {
				io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\nok")
			} else {
				io.WriteString(c, answer)
			}
			c.Close()
		}
		ln.Close()
	}()
	return addr
}

func show(resp *http.Response, err error) {
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var keys []string
	for k := range resp.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var hs []string
	for _, k := range keys {
		hs = append(hs, k+"="+strings.Join(resp.Header[k], ","))
	}
	fmt.Printf("%s %s %d close=%v cl=%d %s %q\n", resp.Status, resp.Proto, resp.StatusCode, resp.Close, resp.ContentLength, strings.Join(hs, " "), b)
}

func envMode() {
	os.Setenv("HTTP_PROXY", os.Args[2])
	os.Setenv("HTTPS_PROXY", os.Args[3])
	os.Setenv("NO_PROXY", os.Args[4])
	if os.Args[5] != "" {
		os.Setenv("REQUEST_METHOD", os.Args[5])
	}
	for _, u := range os.Args[6:] {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			fmt.Println(u, err)
			continue
		}
		p, err := http.ProxyFromEnvironment(req)
		fmt.Println(u, p, err)
	}
	// the environment is read once
	os.Setenv("HTTP_PROXY", "http://changed.example:1")
	req, _ := http.NewRequest("GET", "http://later.example/", nil)
	p, err := http.ProxyFromEnvironment(req)
	fmt.Println("after change:", p, err)
}

type skipRT struct{}

func (skipRT) RoundTrip(r *http.Request) (*http.Response, error) {
	return nil, http.ErrSkipAltProtocol
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "env" {
		envMode()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "envget" {
		// DefaultClient and DefaultTransport use the environment's proxy
		heads := make(chan string, 2)
		addr := proxy(2, heads)
		os.Setenv("HTTP_PROXY", addr)
		os.Setenv("NO_PROXY", "skip.example")
		req, _ := http.NewRequest("GET", "http://example.test/c", nil)
		req.Header.Set("Accept-Encoding", "identity")
		show(http.DefaultClient.Do(req))
		fmt.Printf("%q\n", <-heads)
		req, _ = http.NewRequest("GET", "http://example.test/c", nil)
		req.Header.Set("Accept-Encoding", "identity")
		show(http.DefaultTransport.RoundTrip(req))
		fmt.Printf("%q\n", <-heads)
		return
	}
	heads := make(chan string, 4)
	addr := proxy(3, heads)
	pu, _ := url.Parse("http://user:p%40ss@" + addr)
	t := &http.Transport{Proxy: http.ProxyURL(pu)}
	req, _ := http.NewRequest("GET", "http://example.test/dir/page?x=1", nil)
	req.Header.Set("Accept-Encoding", "identity")
	req.Header.Set("X-Test", "1")
	resp, err := t.RoundTrip(req)
	if err == nil {
		loc, err := resp.Location()
		fmt.Println(loc, err)
	}
	show(resp, err)
	fmt.Printf("%q\n", <-heads)
	// a clone shares the proxy
	t2 := t.Clone()
	req, _ = http.NewRequest("POST", "http://example.test/post", strings.NewReader("data"))
	req.Header.Set("Accept-Encoding", "identity")
	resp, err = t2.RoundTrip(req)
	show(resp, err)
	fmt.Printf("%q\n", <-heads)
	// the original still has it
	c := &http.Client{Transport: t}
	req, _ = http.NewRequest("GET", "http://example.test/c", nil)
	req.Header.Set("Accept-Encoding", "identity")
	resp, err = c.Do(req)
	if err == nil {
		fmt.Println(resp.StatusCode)
		resp.Body.Close()
	}
	fmt.Printf("%q\n", <-heads)
	// a proxy that refuses connections
	bad, _ := url.Parse("http://127.0.0.1:1")
	t3 := &http.Transport{Proxy: http.ProxyURL(bad)}
	req, _ = http.NewRequest("GET", "http://example.test/", nil)
	_, err = t3.RoundTrip(req)
	fmt.Println(err != nil && strings.HasPrefix(err.Error(), "proxyconnect tcp: "))
	// a Proxy function's error aborts the request
	t4 := &http.Transport{Proxy: func(r *http.Request) (*url.URL, error) { return nil, fmt.Errorf("no proxy for %s", r.URL.Host) }}
	_, err = t4.RoundTrip(req)
	fmt.Println(err)

	// file transports
	dir, _ := os.MkdirTemp("", "ft")
	defer os.RemoveAll(dir)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello, file\n"), 0o644)
	os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "b.html"), []byte("<p>b</p>"), 0o644)
	mt := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, f := range []string{"a.txt", "sub/b.html", "sub"} {
		os.Chtimes(filepath.Join(dir, f), mt, mt)
	}
	ft := &http.Transport{}
	ft.RegisterProtocol("file", http.NewFileTransport(http.Dir(dir)))
	ft.RegisterProtocol("fs", http.NewFileTransportFS(os.DirFS(dir)))
	ft.RegisterProtocol("http", skipRT{})
	func() {
		defer func() { fmt.Println("recovered:", recover()) }()
		ft.RegisterProtocol("file", http.NewFileTransport(http.Dir(dir)))
	}()
	for _, u := range []string{"file:///a.txt", "file:///missing", "file:///sub/", "file:///sub", "fs:///sub/b.html", "fs:///a.txt", "file:///sub/../a.txt", "file:///sub/index.html"} {
		req, _ := http.NewRequest("GET", u, nil)
		resp, err := ft.RoundTrip(req)
		if err == nil {
			loc, err := resp.Location()
			fmt.Println(loc, err)
		}
		show(resp, err)
	}
	fc := &http.Client{Transport: ft}
	req, _ = http.NewRequest("GET", "file:///a.txt", nil)
	req.Header.Set("Range", "bytes=0-4")
	show(fc.Do(req))
	req, _ = http.NewRequest("GET", "file:///a.txt", nil)
	req.Header.Set("If-Modified-Since", mt.Format(http.TimeFormat))
	show(fc.Do(req))
	// ErrSkipAltProtocol: the http request goes out as usual
	_, err = fc.Get("http://127.0.0.1:1/")
	fmt.Println(err != nil)
	_, err = fc.Get("ftp://x/")
	fmt.Println(err)
}
`
