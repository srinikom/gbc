package main

// Rejected handlers (M34, docs/design/0050-networking.md decisions 5
// and 8):
// a handler borrows the response writer and the request for the call,
// so it cannot keep either one; a Handler serves every connection
// concurrently, so its ServeHTTP cannot write its receiver.

import (
	"fmt"
	"net/http"
	"sync"
)

var mu sync.Mutex
var last *http.Request // a mutex[*http.Request] global is accepted (0074 decision 3 (B)); storing the borrowed request is not

// keep stores the borrowed request in a package-level variable.
func keep(w http.ResponseWriter, r *http.Request) {
	mu.Lock()
	last = r // CANNOT "cannot use r (type mut[http.Request]) as type *http.Request in assignment"
	mu.Unlock()
}

// later writes the response from a goroutine after the handler returned.
func later(w http.ResponseWriter, r *http.Request) {
	go func() {
		fmt.Fprintln(w, "late") // CANNOT "owning closure cannot capture w (type mut[http.ResponseWriter]): the closure may outlive the borrowed data"
	}()
}

// hits counts requests without a lock: its ServeHTTP writes the
// receiver, so it does not implement http.Handler.
type hits struct{ n int }

func (h *hits) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.n++
	fmt.Fprintln(w, h.n)
}

// shown is also stored in a variable, so it keeps Go's owned modes and
// cannot be a handler (an adapter would pass it copies; 0048 decision 2).
func shown(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "shown")
}

func main() {
	f := shown
	_ = f
	http.HandleFunc("/shown", shown) // CANNOT "shown is also used as a function value elsewhere, so its parameters keep Go's owned modes"
	http.HandleFunc("/keep", keep)
	http.HandleFunc("/later", later)
	http.Handle("/hits", &hits{}) // CANNOT "hits does not implement http.Handler (method ServeHTTP has receiver mut[hits] but http.Handler declares it shared"
}
