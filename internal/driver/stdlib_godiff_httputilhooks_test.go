package driver_test

import "testing"

// TestStdDifferentialHTTPUtilHooks: ReverseProxy's function fields (M75
// T8, docs/design/0069-net-extras.md decision 7 as amended 2026-12-06:
// lock-guarded closures) against Go: a Director wrapping
// NewSingleHostReverseProxy's (the field moved into the new closure), a
// Rewrite proxy with SetURL/SetXForwarded, ModifyResponse changing the
// response and failing into ErrorHandler, ErrorHandler for a dead
// backend, both or neither of Director and Rewrite set, nil checks of
// the fields, and concurrent clients through the hooks.
func TestStdDifferentialHTTPUtilHooks(t *testing.T) {
	goDiffRun(t, httputilHooksProg)
}

const httputilHooksProg = `package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
)

func backend(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Path", r.URL.Path)
	fmt.Fprintf(w, "%s %s proxy=%q rewritten=%q xff127=%v xfh=%v fwd=%q",
		r.Method, r.URL.RequestURI(), r.Header.Get("X-Proxy"), r.Header.Get("X-Rewritten"),
		strings.HasPrefix(r.Header.Get("X-Forwarded-For"), "127.0.0.1"), r.Header.Get("X-Forwarded-Host") != "",
		r.Header.Get("Forwarded"))
}

func get(u string) string {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Forwarded", "for=client")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "error"
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return fmt.Sprintf("%d modified=%q body=%q", resp.StatusCode, resp.Header.Get("X-Modified"), b)
}

type result struct {
	i int
	s string
}

func director(back string) {
	bu, _ := url.Parse(back + "/base")
	p := httputil.NewSingleHostReverseProxy(bu)
	fmt.Println("director set:", p.Director != nil, "rewrite set:", p.Rewrite != nil)
	orig := p.Director
	p.Director = func(r *http.Request) {
		orig(r)
		r.Header.Set("X-Proxy", "wrapped "+r.URL.Path)
	}
	p.ModifyResponse = func(resp *http.Response) error {
		if strings.HasSuffix(resp.Header.Get("X-Path"), "/fail") {
			return errors.New("refused by ModifyResponse")
		}
		resp.Header.Set("X-Modified", resp.Status)
		return nil
	}
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprintf(w, "handled %s: %v", r.URL.Path, err)
	}
	front := httptest.NewServer(p)
	fmt.Println("GET:", get(front.URL+"/dir?x=1"))
	fmt.Println("fail:", get(front.URL+"/fail"))

	ch := make(chan result)
	for i := 0; i < 4; i++ {
		go func(i int, u string) {
			ch <- result{i, get(u)}
		}(i, fmt.Sprintf("%s/c/%d", front.URL, i))
	}
	res := make([]string, 4)
	for i := 0; i < 4; i++ {
		r := <-ch
		res[r.i] = r.s
	}
	fmt.Println(strings.Join(res, "\n"))
	front.Close()
}

func rewrite(back string) {
	bu, _ := url.Parse(back + "/r")
	p := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(bu)
			pr.SetXForwarded()
			pr.Out.Header.Set("X-Rewritten", pr.In.URL.Path)
		},
	}
	front := httptest.NewServer(p)
	fmt.Println("rewrite:", get(front.URL+"/in?q=1;bad"))
	front.Close()

	both := &httputil.ReverseProxy{
		Rewrite:  func(pr *httputil.ProxyRequest) {},
		Director: func(r *http.Request) {},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			w.WriteHeader(http.StatusTeapot)
			fmt.Fprint(w, err)
		},
	}
	front2 := httptest.NewServer(both)
	fmt.Println("both:", get(front2.URL+"/x"))
	front2.Close()
}

func dead() {
	d := httptest.NewServer(http.NewServeMux())
	du, _ := url.Parse(d.URL)
	d.Close()
	p := httputil.NewSingleHostReverseProxy(du)
	p.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		w.WriteHeader(http.StatusGatewayTimeout)
		fmt.Fprintf(w, "backend down for %s (error: %v)", r.URL.Path, err != nil)
	}
	front := httptest.NewServer(p)
	fmt.Println("dead:", get(front.URL+"/gone"))
	front.Close()
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", backend)
	back := httptest.NewServer(mux)
	director(back.URL)
	rewrite(back.URL)
	dead()
	back.Close()
}
`
