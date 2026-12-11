// gocompat
package main

// http.HandlerFunc as a thread-safe owning closure (M99 T3,
// docs/design/0078-os-net-http-slog-coverage.md decision 3 (C)): a
// logging middleware chain (HandlerFunc wrapping a ServeMux) served to
// concurrent clients, its hits counted in an atomic; a HandlerFunc
// passed where a Handler is expected and called as h(w, r);
// StripPrefix over a mux; MaxBytesHandler refusing a large body;
// TimeoutHandler answering 503 for a handler that waits on its context;
// ServeMux.Handler; AllowQuerySemicolons.

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var hits atomic.Int64

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("X-Logged", "yes")
		next.ServeHTTP(w, r)
	})
}

func item(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintf(w, "item %s", strings.TrimPrefix(r.URL.Path, "/items/"))
}

func get(url string) string {
	resp, err := http.Get(url)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return fmt.Sprintf("%d %s [%s]", resp.StatusCode, strings.TrimSpace(string(b)), resp.Header.Get("X-Logged"))
}

func newAPI() *http.ServeMux {
	api := http.NewServeMux()
	api.HandleFunc("/items/", item)
	api.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "too large", http.StatusRequestEntityTooLarge)
			return
		}
		fmt.Fprintf(w, "echo %d %s", len(b), r.URL.RawQuery)
	})
	api.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		fmt.Fprint(w, "too late")
	})
	return api
}

func main() {
	mux := http.NewServeMux()
	mux.Handle("/api/", http.StripPrefix("/api", newAPI()))
	mux.Handle("/limited/", http.StripPrefix("/limited", http.MaxBytesHandler(newAPI(), 8)))
	mux.Handle("/timed/", http.StripPrefix("/timed", http.TimeoutHandler(newAPI(), 50*time.Millisecond, "timed out")))
	mux.Handle("/semi/", http.StripPrefix("/semi", http.AllowQuerySemicolons(newAPI())))
	srv := httptest.NewServer(logging(mux))
	defer srv.Close()

	// concurrent clients through the middleware
	var wg sync.WaitGroup
	out := make(chan string, 8)
	for i := range 8 {
		wg.Go(func() {
			out <- get(fmt.Sprintf("%s/api/items/%d", srv.URL, i))
		})
	}
	wg.Wait()
	close(out)
	var results []string
	for r := range out {
		results = append(results, r)
	}
	sort.Strings(results)
	for _, r := range results {
		fmt.Println(r)
	}
	fmt.Println("hits", hits.Load())

	fmt.Println(get(srv.URL + "/api/nothing"))
	fmt.Println(get(srv.URL + "/other"))
	resp, err := http.Post(srv.URL+"/limited/echo", "text/plain", strings.NewReader("short"))
	if err == nil {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Println(resp.StatusCode, string(b))
	}
	resp, err = http.Post(srv.URL+"/limited/echo", "text/plain", strings.NewReader("much too long for the limit"))
	if err == nil {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Println(resp.StatusCode, strings.TrimSpace(string(b)))
	}
	fmt.Println(get(srv.URL + "/timed/slow"))
	fmt.Println(get(srv.URL + "/timed/items/7"))
	fmt.Println(get(srv.URL + "/semi/echo?a=1;b=2"))

	// a HandlerFunc as a Handler, and called directly
	var h http.Handler = http.HandlerFunc(item)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/items/direct", nil))
	fmt.Println(rec.Code, rec.Body.String())
	f := http.HandlerFunc(item)
	rec = httptest.NewRecorder()
	f(rec, httptest.NewRequest("GET", "/items/call", nil))
	fmt.Println(rec.Code, rec.Body.String())

	// ServeMux.Handler
	api := newAPI()
	_, pattern := api.Handler(httptest.NewRequest("GET", "/items/3", nil))
	fmt.Printf("pattern %q\n", pattern)
	_, pattern = api.Handler(httptest.NewRequest("GET", "/none", nil))
	fmt.Printf("pattern %q\n", pattern)
}
