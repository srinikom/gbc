package driver_test

import "testing"

// TestStdDifferentialCookieJar: net/http/cookiejar (M75 T9) against Go:
// cases after Go's jar tests (host-only and domain cookies with a test
// public suffix list, paths, expiry, Secure on http/https/localhost/
// loopback, IP hosts, punycode, replacement, ordering, non-HTTP
// schemes, no suffix list) and a client with a jar against a loopback
// server, including concurrent requests that set and send cookies.
func TestStdDifferentialCookieJar(t *testing.T) {
	goDiffRun(t, cookiejarProg)
}

const cookiejarProg = `package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"sync"
)

// testPSL is Go's jar_test.go testPSL.
type testPSL struct{}

func (testPSL) String() string { return "testPSL" }
func (testPSL) PublicSuffix(d string) string {
	if d == "co.uk" || strings.HasSuffix(d, ".co.uk") {
		return "co.uk"
	}
	if d == "www.buggy.psl" {
		return "xy"
	}
	if d == "www2.buggy.psl" {
		return "com"
	}
	return d[strings.LastIndex(d, ".")+1:]
}

func set(j *cookiejar.Jar, rawURL string, lines ...string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		fmt.Println(err)
		return
	}
	var cs []*http.Cookie
	for _, l := range lines {
		c, err := http.ParseSetCookie(l)
		if err != nil {
			fmt.Println("parse:", err)
			continue
		}
		cs = append(cs, c)
	}
	j.SetCookies(u, cs)
}

func get(j *cookiejar.Jar, rawURL string) {
	u, err := url.Parse(rawURL)
	if err != nil {
		fmt.Println(err)
		return
	}
	var parts []string
	for _, c := range j.Cookies(u) {
		parts = append(parts, c.String())
	}
	fmt.Printf("  %s -> %q\n", rawURL, strings.Join(parts, "; "))
}

func psl() *cookiejar.Jar {
	j, _ := cookiejar.New(&cookiejar.Options{PublicSuffixList: testPSL{}})
	return j
}

func cases() {
	fmt.Println("domains:")
	j := psl()
	set(j, "http://www.host.test", "a=1", "b=2; domain=host.test", "c=3; domain=.host.test",
		"d=4; domain=www.host.test", "e=5; domain=other.test", "f=6; domain=test",
		"g=7; domain=..host.test", "h=8; domain=host.test.", "i=9; domain=WWW.HOST.TEST")
	for _, u := range []string{"http://www.host.test", "http://host.test", "http://foo.host.test", "http://www.other.test", "http://www.host.test:8080/x", "http://WWW.Host.Test./"} {
		get(j, u)
	}
	set(j, "http://co.uk", "pu=1; domain=co.uk")
	set(j, "http://www.bbc.co.uk", "bbc=1; domain=bbc.co.uk", "uk=1; domain=co.uk")
	get(j, "http://co.uk")
	get(j, "http://www.bbc.co.uk")
	get(j, "http://news.bbc.co.uk")
	set(j, "http://www.buggy.psl", "b1=1")
	set(j, "http://www2.buggy.psl", "b2=1")
	get(j, "http://www.buggy.psl")
	get(j, "http://www2.buggy.psl")

	fmt.Println("paths:")
	j = psl()
	set(j, "http://www.host.test/some/path/", "a=1", "b=2; path=/", "c=3; path=/some", "d=4; path=/some/path/x", "e=5; path=bad")
	set(j, "http://www.host.test/one", "f=6")
	for _, p := range []string{"/", "/some", "/some/", "/some/path/", "/some/path/x/y", "/somewhere", "/some/pathx", ""} {
		get(j, "http://www.host.test"+p)
	}

	fmt.Println("expiry:")
	j = psl()
	set(j, "http://www.host.test", "a=1; max-age=100", "b=2; max-age=-1", "c=3; expires=Thu, 01 Jan 1970 00:00:00 GMT",
		"d=4; expires=Fri, 01 Jan 2100 00:00:00 GMT", "e=5")
	get(j, "http://www.host.test")
	set(j, "http://www.host.test", "a=gone; max-age=0", "d=gone; expires=Thu, 01 Jan 1970 00:00:00 GMT", "e=again")
	get(j, "http://www.host.test")

	fmt.Println("secure:")
	j = psl()
	set(j, "https://www.host.test", "s=1; secure", "n=2")
	get(j, "http://www.host.test")
	get(j, "https://www.host.test")
	set(j, "http://localhost", "ls=1; secure")
	get(j, "http://localhost")
	set(j, "http://127.0.0.1", "ip=1; secure")
	get(j, "http://127.0.0.1")
	set(j, "http://www.host.test", "plain=1; secure")
	get(j, "http://www.host.test")

	fmt.Println("IP hosts:")
	j = psl()
	set(j, "http://192.168.0.10", "a=1", "b=2; domain=192.168.0.10", "c=3; domain=.168.0.10", "d=4; domain=.192.168.0.10")
	get(j, "http://192.168.0.10")
	get(j, "http://192.168.0.11")
	set(j, "http://[::1]:8080/", "v6=1")
	get(j, "http://[::1]/")
	get(j, "http://[::1]:9090/x")

	fmt.Println("punycode:")
	j = psl()
	set(j, "http://www.bücher.test", "a=1", "b=2; domain=xn--bcher-kva.test")
	get(j, "http://www.xn--bcher-kva.test")
	get(j, "http://www.bücher.test")
	get(j, "http://xn--bcher-kva.test")
	set(j, "http://www.host.test", "x=1; domain=bücher.test")
	get(j, "http://bücher.test")

	fmt.Println("replace and order:")
	j = psl()
	set(j, "http://www.host.test/a/b", "short=1; path=/", "long=1; path=/a/b", "mid=1; path=/a", "same=1; path=/a", "q=\"quoted value\"")
	get(j, "http://www.host.test/a/b/c")
	set(j, "http://www.host.test/a/b", "short=2; path=/", "mid=2; path=/a")
	get(j, "http://www.host.test/a/b/c")

	fmt.Println("schemes and nil list:")
	set(j, "ftp://www.host.test", "f=1")
	get(j, "ftp://www.host.test")
	get(j, "http://www.host.test")
	n, _ := cookiejar.New(nil)
	set(n, "http://www.host.test", "a=1; domain=test", "b=2; domain=co.uk")
	get(n, "http://www.host.test")
	get(n, "http://other.test")
	set(n, "http://www.bbc.co.uk", "c=3; domain=co.uk")
	get(n, "http://www.other.co.uk")
}

func setHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	http.SetCookie(w, &http.Cookie{Name: "k" + q.Get("i"), Value: "v" + q.Get("i"), Path: "/"})
	if q.Get("i") == "" {
		http.SetCookie(w, &http.Cookie{Name: "session", Value: "abc", Path: "/", HttpOnly: true})
		http.SetCookie(w, &http.Cookie{Name: "scoped", Value: "1", Path: "/get/scoped"})
		http.SetCookie(w, &http.Cookie{Name: "old", Value: "x", MaxAge: -1})
	}
	fmt.Fprint(w, "ok")
}

func getHandler(w http.ResponseWriter, r *http.Request) {
	var parts []string
	for _, c := range r.Cookies() {
		parts = append(parts, c.Name+"="+c.Value)
	}
	sort.Strings(parts)
	fmt.Fprint(w, strings.Join(parts, " "))
}

func fetch(c *http.Client, u string) string {
	resp, err := c.Get(u)
	if err != nil {
		return err.Error()
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return string(b)
}

type result struct {
	i int
	s string
}

func client() {
	mux := http.NewServeMux()
	mux.HandleFunc("/set", setHandler)
	mux.HandleFunc("/get/", getHandler)
	ts := httptest.NewServer(mux)
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	fmt.Println("client:", fetch(c, ts.URL+"/get/"))
	fmt.Println("client:", fetch(c, ts.URL+"/set"))
	fmt.Println("client:", fetch(c, ts.URL+"/get/"))
	fmt.Println("client:", fetch(c, ts.URL+"/get/scoped/x"))

	// Scoped goroutines borrow the client (and its jar) shared.
	base := ts.URL
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Go(func() {
			fetch(c, fmt.Sprintf("%s/set?i=%d", base, i))
		})
	}
	wg.Wait()
	ch := make(chan result, 3)
	var wg2 sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg2.Go(func() {
			ch <- result{i, fetch(c, base+"/get/")}
		})
	}
	wg2.Wait()
	got := make([]string, 3)
	for i := 0; i < 3; i++ {
		r := <-ch
		got[r.i] = r.s
	}
	fmt.Println("concurrent:", strings.Join(got, " | "))
	u, _ := url.Parse(ts.URL)
	fmt.Println("jar holds", len(c.Jar.Cookies(u)), "cookies for /")
	ts.Close()
}

func main() {
	cases()
	client()
}
`
