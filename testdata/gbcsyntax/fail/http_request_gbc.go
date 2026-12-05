//go:build gbc

package main

// A handler cannot move the request it borrows (M34,
// docs/design/0050-networking.md decision 5): it may clone or take
// parts of it.

import "net/http"

type store struct {
	last   http.Request
	method string
}

func keep(s mut[store], r mut[http.Request]) {
	s.method = clone(r.Method)
	s.last = *r // ERROR move "cannot move out of *r, which is behind a reference"
}

func main() {
	var s store
	_ = s
}
