package driver_test

import "testing"

// TestStdDifferentialHTTPCookies: net/http's cookies (M75 T6): Cookie
// String and Valid over every attribute, ParseCookie, ParseSetCookie
// (attributes, quoting, invalid input), Request.Cookie/Cookies/
// CookiesNamed/AddCookie and Response.Cookies over headers.
func TestStdDifferentialHTTPCookies(t *testing.T) {
	goDiffRun(t, httpCookiesProg)
}

const httpCookiesProg = `package main

import (
	"fmt"
	"net/http"
	"time"
)

func show(c *http.Cookie) {
	fmt.Printf("  %q=%q quoted=%v path=%q domain=%q expires=%v raw=%q maxage=%d secure=%v httponly=%v samesite=%d partitioned=%v unparsed=%q\n",
		c.Name, c.Value, c.Quoted, c.Path, c.Domain, c.Expires, c.RawExpires, c.MaxAge, c.Secure, c.HttpOnly, c.SameSite, c.Partitioned, c.Unparsed)
}

func main() {
	exp := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, c := range []*http.Cookie{
		{Name: "a", Value: "b"},
		{Name: "a", Value: "with space"},
		{Name: "a", Value: "with,comma"},
		{Name: "a", Value: "q", Quoted: true},
		{Name: "a", Value: "bad\"quote;semi\\back"},
		{Name: "bad name", Value: "x"},
		{Name: "", Value: "x"},
		{Name: "a", Value: "b", Path: "/p;q", Domain: ".example.com", Expires: exp, MaxAge: 60, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode},
		{Name: "a", Value: "b", Domain: "bad_domain!", MaxAge: -1, SameSite: http.SameSiteStrictMode},
		{Name: "a", Value: "b", Domain: "127.0.0.1", SameSite: http.SameSiteNoneMode, Partitioned: true},
		{Name: "a", Value: "b", Domain: "::1", SameSite: http.SameSiteDefaultMode, Partitioned: true, Secure: true},
		{Name: "a", Value: "b", Expires: time.Date(1600, 1, 1, 0, 0, 0, 0, time.UTC)},
	} {
		fmt.Printf("%q valid=%v\n", c.String(), c.Valid())
	}

	for _, line := range []string{
		"a=b",
		"a=b; c=d; e=\"quoted\"",
		"  a=b ;c=d  ",
		"",
		"a",
		"a=b; c",
		"bad name=x",
		"a=bad\\value",
		"a=; b=\"\"",
	} {
		cs, err := http.ParseCookie(line)
		fmt.Printf("ParseCookie(%q): %d %v\n", line, len(cs), err)
		for _, c := range cs {
			show(c)
		}
	}

	for _, line := range []string{
		"id=a3fWa; Expires=Wed, 21 Oct 2015 07:28:00 GMT; Secure; HttpOnly",
		"id=a3fWa; Expires=Wed, 21-Oct-2015 07:28:00 GMT",
		"id=a3fWa; Expires=bogus",
		"x=y; Max-Age=3600; Path=/docs; Domain=example.com; SameSite=Lax",
		"x=y; max-age=0; samesite=strict; partitioned",
		"x=y; Max-Age=-5; SameSite=None",
		"x=y; Max-Age=07; SameSite=whatever",
		"x=\"quoted value\"; Unknown=1; Flag",
		"x=y; Path=bad\\path; Domain=d",
		"  spaced = val ; Secure ",
		"noequals",
		"=nameless",
		"",
		"bad name=1",
		"x=y; SameSite=\xff",
	} {
		c, err := http.ParseSetCookie(line)
		fmt.Printf("ParseSetCookie(%q): %v\n", line, err)
		if err == nil {
			show(c)
			fmt.Printf("  String %q\n", c.String())
		}
	}

	req, _ := http.NewRequest("GET", "http://example.com/", nil)
	req.Header.Add("Cookie", "a=1; b=2")
	req.Header.Add("Cookie", "a=3; bad name=4; c=\"5\"")
	for _, c := range req.Cookies() {
		show(c)
	}
	fmt.Println(len(req.CookiesNamed("a")), len(req.CookiesNamed("")), len(req.CookiesNamed("zz")))
	c, err := req.Cookie("b")
	fmt.Println(c.Value, err)
	_, err = req.Cookie("missing")
	fmt.Println(err, err == http.ErrNoCookie)
	_, err = req.Cookie("")
	fmt.Println(err)
	req2, _ := http.NewRequest("GET", "http://example.com/", nil)
	req2.AddCookie(&http.Cookie{Name: "first", Value: "1"})
	req2.AddCookie(&http.Cookie{Name: "sec\nond", Value: "two words"})
	req2.AddCookie(&http.Cookie{Name: "third", Value: "q", Quoted: true})
	fmt.Printf("%q\n", req2.Header["Cookie"])

	resp := &http.Response{Header: http.Header{}}
	resp.Header.Add("Set-Cookie", "a=1; Path=/")
	resp.Header.Add("Set-Cookie", "bad name=2")
	resp.Header.Add("Set-Cookie", "b=2; HttpOnly")
	for _, c := range resp.Cookies() {
		show(c)
	}
	fmt.Println(len((&http.Response{Header: http.Header{}}).Cookies()))
}
`

// TestStdDifferentialHTTPWire: net/http's ReadRequest and ReadResponse
// over raw bytes (valid, pipelined and malformed), Request.Write and
// Response.Write bytes, WithContext/Clone and
// ParseMultipartForm/FormFile/MultipartReader on parsed requests
// (M75 T6).
func TestStdDifferentialHTTPWire(t *testing.T) {
	goDiffRun(t, httpWireProg)
}

const httpWireProg = `package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func showReq(req *http.Request, err error) {
	if err != nil {
		fmt.Printf("  error: %v\n", err)
		return
	}
	body, berr := io.ReadAll(req.Body)
	fmt.Printf("  %s %q %s %d.%d host=%q uri=%q path=%q query=%q cl=%d close=%v\n", req.Method, req.URL.String(), req.Proto, req.ProtoMajor, req.ProtoMinor,
		req.Host, req.RequestURI, req.URL.Path, req.URL.RawQuery, req.ContentLength, req.Close)
	for _, k := range []string{"Host", "Content-Length", "Transfer-Encoding", "Cache-Control", "X-A", "Trailer-Key"} {
		if v, ok := req.Header[k]; ok {
			fmt.Printf("  %s: %q\n", k, v)
		}
	}
	if req.Trailer != nil {
		fmt.Printf("  trailer %q\n", req.Trailer)
	}
	fmt.Printf("  body %q %v\n", body, berr)
}

func showResp(resp *http.Response, err error) {
	if err != nil {
		fmt.Printf("  error: %v\n", err)
		return
	}
	body, berr := io.ReadAll(resp.Body)
	fmt.Printf("  %q %d %s %d.%d cl=%d close=%v\n", resp.Status, resp.StatusCode, resp.Proto, resp.ProtoMajor, resp.ProtoMinor, resp.ContentLength, resp.Close)
	for _, k := range []string{"Content-Length", "Transfer-Encoding", "Content-Type", "Set-Cookie"} {
		if v, ok := resp.Header[k]; ok {
			fmt.Printf("  %s: %q\n", k, v)
		}
	}
	fmt.Printf("  body %q %v\n", body, berr)
}

func main() {
	fmt.Println("ReadRequest")
	for _, raw := range []string{
		"GET /a/b?x=1&y=2 HTTP/1.1\r\nHost: example.com\r\nX-A: 1\r\nX-A: 2\r\n\r\n",
		"POST /form HTTP/1.1\r\nHost: h\r\nContent-Length: 5\r\n\r\nhello",
		"POST /c HTTP/1.1\r\nHost: h\r\nTransfer-Encoding: chunked\r\n\r\n3\r\nabc\r\n2;ext=1\r\nde\r\n0\r\nTrailer-Key: v\r\n\r\n",
		"GET http://other.example/p HTTP/1.1\r\nHost: h\r\n\r\n",
		"GET / HTTP/1.0\r\n\r\n",
		"GET / HTTP/1.0\r\nConnection: keep-alive\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: h\r\nConnection: close\r\nPragma: no-cache\r\n\r\n",
		"CONNECT example.com:443 HTTP/1.1\r\nHost: example.com:443\r\n\r\n",
		"GET / HTTP/1.1\nHost: lf-only\n\n",
		"",
		"GET / HTTP/1.1\r\nHost: h\r\n",
		"GET /\r\n\r\n",
		"G@T / HTTP/1.1\r\n\r\n",
		"GET / HTTP/x.y\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: a\r\nHost: b\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: h\r\nContent-Length: x\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: h\r\nContent-Length: 10\r\n\r\nshort",
		"POST / HTTP/1.1\r\nHost: h\r\nTransfer-Encoding: gzip\r\n\r\n",
		"POST / HTTP/1.1\r\nHost: h\r\nTransfer-Encoding: chunked\r\n\r\nzz\r\n",
	} {
		fmt.Printf("%q\n", raw)
		showReq(http.ReadRequest(bufio.NewReader(strings.NewReader(raw))))
	}
	fmt.Println("pipelined")
	br := bufio.NewReader(strings.NewReader("GET /1 HTTP/1.1\r\nHost: h\r\n\r\nPOST /2 HTTP/1.1\r\nHost: h\r\nContent-Length: 3\r\n\r\nabcGET /3 HTTP/1.1\r\nHost: h\r\n\r\ntrailing"))
	for i := 0; i < 4; i++ {
		showReq(http.ReadRequest(br))
	}

	fmt.Println("ReadResponse")
	get, _ := http.NewRequest("GET", "http://h/", nil)
	head, _ := http.NewRequest("HEAD", "http://h/", nil)
	for _, raw := range []string{
		"HTTP/1.1 200 OK\r\nContent-Length: 5\r\nContent-Type: text/plain\r\n\r\nhello",
		"HTTP/1.1 404 Not Found\r\nTransfer-Encoding: chunked\r\n\r\n4\r\nnope\r\n0\r\n\r\n",
		"HTTP/1.0 200 OK\r\n\r\nto the end",
		"HTTP/1.1 200 OK\r\n\r\nunbounded",
		"HTTP/1.1 204 No Content\r\n\r\n",
		"HTTP/1.1 200  Extra  Spaces\r\nContent-Length: 0\r\n\r\n",
		"HTTP/1.1 301 Moved\r\nSet-Cookie: a=1\r\nSet-Cookie: b=2\r\nContent-Length: 2\r\n\r\nok",
		"HTTP/1.1 200\r\nContent-Length: 0\r\n\r\n",
		"",
		"HTTP/1.1\r\n\r\n",
		"HTTP/1.1 2000 OK\r\n\r\n",
		"HTTP/1.1 abc OK\r\n\r\n",
		"HTTP/x 200 OK\r\n\r\n",
		"HTTP/1.1 200 OK\r\nContent-Length: 9\r\n\r\nshort",
	} {
		fmt.Printf("%q\n", raw)
		showResp(http.ReadResponse(bufio.NewReader(strings.NewReader(raw)), get))
	}
	fmt.Println("HEAD")
	showResp(http.ReadResponse(bufio.NewReader(strings.NewReader("HTTP/1.1 200 OK\r\nContent-Length: 42\r\n\r\n")), head))
	br2 := bufio.NewReader(strings.NewReader("HTTP/1.1 200 OK\r\nContent-Length: 1\r\n\r\naHTTP/1.1 500 Oops\r\nContent-Length: 1\r\n\r\nb"))
	showResp(http.ReadResponse(br2, get))
	showResp(http.ReadResponse(br2, get))
	showResp(http.ReadResponse(br2, get))

	fmt.Println("Request.Write")
	var buf bytes.Buffer
	r1, _ := http.NewRequest("GET", "http://example.com/path?q=1#frag", nil)
	r1.Header.Set("X-B", "two")
	r1.Header.Set("Accept", "*/*")
	fmt.Println(r1.Write(&buf))
	fmt.Printf("%q\n", buf.String())
	buf.Reset()
	r2, _ := http.NewRequest("POST", "http://example.com/form", strings.NewReader("a=1&b=2"))
	r2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r2.Header.Set("User-Agent", "custom/1.0")
	r2.Close = true
	fmt.Println(r2.Write(&buf))
	fmt.Printf("%q\n", buf.String())
	buf.Reset()
	r3, _ := http.NewRequest("PUT", "http://example.com/empty", nil)
	r3.Host = "virtual.example"
	r3.Header.Set("User-Agent", "")
	fmt.Println(r3.Write(&buf))
	fmt.Printf("%q\n", buf.String())
	buf.Reset()
	showReq(http.ReadRequest(bufio.NewReader(strings.NewReader("POST /x HTTP/1.1\r\nHost: h\r\nContent-Length: 3\r\n\r\nxyz"))))

	fmt.Println("Response.Write")
	for _, resp := range []*http.Response{
		{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{"X-Z": {"z"}, "Content-Type": {"text/plain"}}, Body: io.NopCloser(strings.NewReader("body")), ContentLength: 4},
		{Status: "404 Gone Fishing", StatusCode: 404, ProtoMajor: 1, ProtoMinor: 0, Header: http.Header{}, ContentLength: 0},
		{StatusCode: 299, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("unknown length")), ContentLength: -1},
		{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("probe me")), ContentLength: 0},
		{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{"Connection": {"close"}}, Body: io.NopCloser(strings.NewReader("x")), Close: true, ContentLength: 1},
		{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("too long")), ContentLength: 3},
		{StatusCode: 200, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("ab")), ContentLength: 5},
		{StatusCode: 204, ProtoMajor: 1, ProtoMinor: 1, Header: http.Header{}},
	} {
		err := resp.Write(&buf)
		fmt.Printf("%q %v\n", buf.String(), err)
		buf.Reset()
	}

	fmt.Println("WithContext/Clone")
	type key string
	r4, _ := http.NewRequest("POST", "http://u:p@example.com/a?b=c", strings.NewReader("payload"))
	r4.Header.Set("X-Orig", "1")
	fmt.Println(r4.Context().Value(key("k")))
	ctx := context.WithValue(context.Background(), key("k"), "v")
	r5 := r4.WithContext(ctx)
	fmt.Println(r5.Context().Value(key("k")), r5.Method, r5.URL.String(), r5.Header.Get("X-Orig"))
	b5, _ := io.ReadAll(r5.Body)
	fmt.Printf("%q\n", b5)
	r6, _ := http.NewRequest("GET", "http://example.com/x", nil)
	r6.Header.Set("X-H", "orig")
	r7 := r6.Clone(context.WithValue(context.Background(), key("k"), "clone"))
	r7.Header.Set("X-H", "changed")
	r7.URL.Path = "/changed"
	fmt.Println(r6.Header.Get("X-H"), r6.URL.Path, r7.Header.Get("X-H"), r7.URL.Path, r7.Context().Value(key("k")))

	fmt.Println("multipart")
	form := "--XB\r\nContent-Disposition: form-data; name=\"field\"\r\n\r\nvalue1\r\n" +
		"--XB\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.txt\"\r\nContent-Type: text/plain\r\n\r\nfile contents\r\n" +
		"--XB--\r\n"
	raw := fmt.Sprintf("POST /up?q=1 HTTP/1.1\r\nHost: h\r\nContent-Type: multipart/form-data; boundary=XB\r\nContent-Length: %d\r\n\r\n%s", len(form), form)
	m1, _ := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
	fmt.Println(m1.ParseMultipartForm(1 << 20))
	fmt.Println(m1.FormValue("field"), m1.FormValue("q"), m1.PostFormValue("field"), m1.PostFormValue("q"), len(m1.MultipartForm.Value), len(m1.MultipartForm.File))
	f, fh, err := m1.FormFile("file")
	if err != nil {
		fmt.Println(err)
	} else {
		fb, _ := io.ReadAll(f)
		fmt.Printf("%s %d %q %q\n", fh.Filename, fh.Size, fh.Header.Get("Content-Type"), fb)
		f.Close()
	}
	_, _, err = m1.FormFile("missing")
	fmt.Println(err, err == http.ErrMissingFile)
	_, err = m1.MultipartReader()
	fmt.Println(err)

	m2, _ := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
	mr, err := m2.MultipartReader()
	fmt.Println(err)
	for {
		p, err := mr.NextPart()
		if err != nil {
			fmt.Println(err)
			break
		}
		pb, _ := io.ReadAll(p)
		fmt.Printf("%q %q %q\n", p.FormName(), p.FileName(), pb)
	}
	_, err = m2.MultipartReader()
	fmt.Println(err)
	fmt.Println(m2.ParseMultipartForm(1 << 20))

	m3, _ := http.ReadRequest(bufio.NewReader(strings.NewReader("POST / HTTP/1.1\r\nHost: h\r\nContent-Type: text/plain\r\nContent-Length: 1\r\n\r\nx")))
	err = m3.ParseMultipartForm(1024)
	fmt.Println(err, err == http.ErrNotMultipart)
	m4, _ := http.ReadRequest(bufio.NewReader(strings.NewReader("POST / HTTP/1.1\r\nHost: h\r\nContent-Type: multipart/form-data\r\nContent-Length: 1\r\n\r\nx")))
	_, err = m4.MultipartReader()
	fmt.Println(err, err == http.ErrMissingBoundary)
	m5, _ := http.ReadRequest(bufio.NewReader(strings.NewReader("POST / HTTP/1.1\r\nHost: h\r\nContent-Type: multipart/mixed; boundary=Q\r\nContent-Length: 1\r\n\r\nx")))
	_, err = m5.MultipartReader()
	fmt.Println(err)
	fmt.Println(m5.ParseMultipartForm(1024))
}
`

// TestStdDifferentialHTTPLoopback: net/http's T6 additions between a
// loopback server and client (M75 T6): SetCookie and Request.Cookie(s)
// in handlers, a Client with a CookieJar and with a custom
// RoundTripper over DefaultTransport, multipart uploads read with
// ParseMultipartForm/FormFile and with MultipartReader,
// MaxBytesReader on a request body, Flusher.
func TestStdDifferentialHTTPLoopback(t *testing.T) {
	goDiffRun(t, httpLoopbackProg)
}

const httpLoopbackProg = `//go:debug httpmuxgo121=0

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
)

func setCookies(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "abc", Path: "/", HttpOnly: true})
	http.SetCookie(w, &http.Cookie{Name: "theme", Value: "dark mode"})
	http.SetCookie(w, &http.Cookie{Name: "bad name", Value: "dropped"})
	fmt.Fprintln(w, "set")
}

func getCookies(w http.ResponseWriter, r *http.Request) {
	for _, c := range r.Cookies() {
		fmt.Fprintf(w, "%s=%q quoted=%v\n", c.Name, c.Value, c.Quoted)
	}
	c, err := r.Cookie("session")
	if err != nil {
		fmt.Fprintln(w, "session:", err)
	} else {
		fmt.Fprintln(w, "session:", c.Value)
	}
}

func upload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		fmt.Fprintln(w, "parse:", err)
		return
	}
	fmt.Fprintf(w, "field=%q q=%q\n", r.FormValue("field"), r.FormValue("q"))
	f, fh, err := r.FormFile("file")
	if err != nil {
		fmt.Fprintln(w, "file:", err)
		return
	}
	b, _ := io.ReadAll(f)
	f.Close()
	fmt.Fprintf(w, "file %s %d %q\n", fh.Filename, fh.Size, b)
}

func stream(w http.ResponseWriter, r *http.Request) {
	mr, err := r.MultipartReader()
	if err != nil {
		fmt.Fprintln(w, "reader:", err)
		return
	}
	for {
		p, err := mr.NextPart()
		if err != nil {
			fmt.Fprintln(w, "end:", err)
			return
		}
		b, _ := io.ReadAll(p)
		fmt.Fprintf(w, "part %q %q %q\n", p.FormName(), p.FileName(), b)
	}
}

func limit(w http.ResponseWriter, r *http.Request) {
	//gbc:take
	r.Body = http.MaxBytesReader(w, r.Body, 4)
	b, err := io.ReadAll(r.Body)
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		fmt.Fprintf(w, "%q too large: limit %d\n", b, mbe.Limit)
		return
	}
	fmt.Fprintf(w, "%q %v\n", b, err)
}

func flush(w http.ResponseWriter, r *http.Request) {
	fmt.Fprint(w, "before ")
	switch f := w.(type) {
	case http.Flusher:
		f.Flush()
		fmt.Fprint(w, "flushed ")
	}
	fmt.Fprintln(w, "after")
}

type jar struct {
	mu   sync.Mutex
	vals map[string]string
}

func (j *jar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fmt.Println("jar: set", u.Path, len(cookies))
	for _, c := range cookies {
		j.vals[c.Name] = c.Value
	}
}

func (j *jar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	names := make([]string, 0, len(j.vals))
	for n := range j.vals {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]*http.Cookie, 0, len(names))
	for _, n := range names {
		v := j.vals[n] + ""
		out = append(out, &http.Cookie{Name: n, Value: v})
	}
	fmt.Println("jar: cookies for", u.Path, len(out))
	return out
}

type counting struct {
	mu sync.Mutex
	n  int
}

func (t *counting) RoundTrip(req *http.Request) (*http.Response, error) {
	t.mu.Lock()
	t.n++
	n := t.n
	t.mu.Unlock()
	fmt.Println("roundtrip", n, req.Method, req.URL.Path)
	return http.DefaultTransport.RoundTrip(req)
}

func show(resp *http.Response, err error) {
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	fmt.Printf("%d %q\n", resp.StatusCode, body)
	for _, c := range resp.Cookies() {
		fmt.Printf("  cookie %s=%q path=%q httponly=%v\n", c.Name, c.Value, c.Path, c.HttpOnly)
	}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/set", setCookies)
	mux.HandleFunc("/get", getCookies)
	mux.HandleFunc("/upload", upload)
	mux.HandleFunc("/stream", stream)
	mux.HandleFunc("/limit", limit)
	mux.HandleFunc("/flush", flush)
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
	base := "http://" + <-ready

	show(http.Get(base + "/set"))
	req, _ := http.NewRequest("GET", base+"/get", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "manual"})
	req.AddCookie(&http.Cookie{Name: "q", Value: "with space", Quoted: true})
	show(http.DefaultClient.Do(req))
	show(http.Get(base + "/get"))

	jc := &http.Client{Jar: &jar{vals: map[string]string{}}}
	show(jc.Get(base + "/get"))
	show(jc.Get(base + "/set"))
	show(jc.Get(base + "/get"))

	tc := &http.Client{Transport: &counting{}}
	show(tc.Get(base + "/get"))
	show(tc.Post(base+"/limit", "text/plain", strings.NewReader("abc")))
	show(tc.Post(base+"/limit", "text/plain", strings.NewReader("abcdefgh")))

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.SetBoundary("BOUNDARY")
	mw.WriteField("field", "value one")
	fw, _ := mw.CreateFormFile("file", "notes.txt")
	fw.Write([]byte("file body\nline two"))
	mw.Close()
	ct := mw.FormDataContentType()
	body := buf.String()
	show(http.Post(base+"/upload?q=query", ct, strings.NewReader(body)))
	show(http.Post(base+"/stream", ct, strings.NewReader(body)))
	show(http.Post(base+"/upload", "text/plain", strings.NewReader("x")))
	show(http.Post(base+"/stream", "multipart/form-data", strings.NewReader("x")))
	show(http.Get(base + "/flush"))

	srv.Close()
	wg.Wait()
}
`
