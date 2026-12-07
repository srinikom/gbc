// gocompat
package main

// A handler tested with httptest (M75): a recorder for a unit test, a
// backend served by httptest.NewServer behind an httputil reverse
// proxy whose Director is wrapped and whose ModifyResponse counts the
// responses, a dumped response, and clients in parallel.

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
)

func greet(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if name == "" {
		http.Error(w, "missing name", http.StatusBadRequest)
		return
	}
	w.Header().Set("X-Seen-Via", r.Header.Get("X-Via"))
	fmt.Fprintf(w, "hello, %s (%s)", name, r.URL.Path)
}

var proxied atomic.Int64

func main() {
	rec := httptest.NewRecorder()
	greet(rec, httptest.NewRequest("GET", "/greet?name=unit", nil))
	fmt.Println(rec.Code, rec.Body.String())
	rec = httptest.NewRecorder()
	greet(rec, httptest.NewRequest("GET", "/greet", nil))
	fmt.Println(rec.Code, strings.TrimSpace(rec.Body.String()), rec.Header().Get("Content-Type"))

	mux := http.NewServeMux()
	mux.HandleFunc("/", greet)
	backend := httptest.NewServer(mux)
	target, _ := url.Parse(backend.URL + "/api")
	proxy := httputil.NewSingleHostReverseProxy(target)
	orig := proxy.Director
	proxy.Director = func(r *http.Request) {
		orig(r)
		r.Header.Set("X-Via", "proxy")
	}
	proxy.ModifyResponse = func(resp *http.Response) error {
		proxied.Add(1)
		resp.Header.Set("X-Proxied", "yes")
		return nil
	}
	front := httptest.NewServer(proxy)

	resp, err := http.Get(front.URL + "/greet?name=world")
	if err != nil {
		fmt.Println(err)
		return
	}
	dump, _ := httputil.DumpResponse(resp, true)
	resp.Body.Close()
	for _, line := range strings.Split(string(dump), "\r\n") {
		if strings.HasPrefix(line, "Date:") {
			continue
		}
		fmt.Printf("%q\n", line)
	}

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			r, err := http.Get(fmt.Sprintf("%s/p%d?name=c%d", front.URL, n, n))
			if err != nil {
				fmt.Println(err)
				return
			}
			io.ReadAll(r.Body)
			r.Body.Close()
		}(i)
	}
	wg.Wait()
	fmt.Println("proxied:", proxied.Load())
	front.Close()
	backend.Close()
}
