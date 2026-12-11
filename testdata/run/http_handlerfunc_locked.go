// gocompat
package main

// A handler that is not thread-safe (M99 T3,
// docs/design/0078-os-net-http-slog-coverage.md decision 3 (C)): Go
// handlers that change what they capture (a counter, a map, a slice),
// registered with HandleFunc and wrapped by http.HandlerFunc, are
// accepted; GBC calls each under its own lock, so its requests are
// serialized (gbc translate writes http.LockedHandlerFunc, listed by
// -explain). The clients run one at a time: in Go concurrent requests
// would race on the captures.

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
)

func get(url string) string {
	resp, err := http.Get(url)
	if err != nil {
		return err.Error()
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(b))
}

func counted(next http.Handler) http.Handler {
	calls := 0
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("X-Calls", fmt.Sprint(calls))
		next.ServeHTTP(w, r)
	})
}

func main() {
	n := 0
	seen := map[string]int{}
	var paths []string
	mux := http.NewServeMux()
	mux.HandleFunc("/count", func(w http.ResponseWriter, r *http.Request) {
		n++
		fmt.Fprint(w, n)
	})
	mux.HandleFunc("/seen/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/seen/stats" {
			keys := []string{}
			for k := range seen {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Fprintln(w, k, seen[k])
			}
			fmt.Fprint(w, len(paths))
			return
		}
		seen[r.URL.Path]++
		paths = append(paths, r.URL.Path)
		fmt.Fprint(w, seen[r.URL.Path], len(paths))
	})
	srv := httptest.NewServer(counted(mux))
	defer srv.Close()

	for range 3 {
		fmt.Println(get(srv.URL + "/count"))
	}
	fmt.Println(get(srv.URL+"/seen/a"), get(srv.URL+"/seen/b"), get(srv.URL+"/seen/a"))
	for i := range 10 {
		get(fmt.Sprintf("%s/seen/%d", srv.URL, i%2))
	}
	resp, err := http.Get(srv.URL + "/count")
	if err == nil {
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		fmt.Println(string(b), resp.Header.Get("X-Calls"))
	}
	fmt.Println(get(srv.URL + "/seen/stats"))
}
