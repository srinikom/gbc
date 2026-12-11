package main

// Rejected http.HandlerFunc literals (M99 T3,
// docs/design/0078-os-net-http-slog-coverage.md decision 3): a
// HandlerFunc borrows the response writer and the request for the call,
// as any handler (0050 decisions 5 and 8), so its literal cannot keep
// either one, whether or not it is thread-safe.

import (
	"fmt"
	"net/http"
	"sync"
)

var mu sync.Mutex
var last *http.Request // a mutex[*http.Request] global is accepted (0074 decision 3 (B)); storing the borrowed request is not

func keeper() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		last = r // CANNOT "cannot use r (type mut[http.Request]) as type *http.Request in assignment"
		mu.Unlock()
	})
}

func later() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		go func() {
			fmt.Fprintln(w, "late") // CANNOT "owning closure cannot capture w (type mut[http.ResponseWriter]): the closure may outlive the borrowed data"
		}()
	})
}

func main() {
	http.Handle("/keep", keeper())
	http.Handle("/later", later())
}
