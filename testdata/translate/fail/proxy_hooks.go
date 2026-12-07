// Lock-guarded closure fields (M75 T8/T10, docs/design/0069-net-extras.md
// decision 7 as amended 2026-12-06): ReverseProxy's function fields and
// httptrace's hooks are owning closures behind their own locks. A hook
// that uses the field it is stored in would wait for itself; a copy of
// a field that is not Go's wrap pattern is rejected. (A hook's captures
// follow the rules of every closure stored for a server: a counter it
// increments becomes an arc'd atomic, as for HandleFunc.)
package main

import (
	"fmt"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
)

func reentry(p *httputil.ReverseProxy) {
	p.Director = func(r *http.Request) {
		p.Director(r) // CANNOT "p.Director is used inside the closure stored in it"
	}
}

func reentryLit() *httptrace.ClientTrace {
	var t *httptrace.ClientTrace
	t = &httptrace.ClientTrace{
		GotFirstResponseByte: func() {
			t.GotFirstResponseByte() // CANNOT "t.GotFirstResponseByte is used inside the closure stored in it"
		},
	}
	return t
}

func copied(p *httputil.ReverseProxy) {
	p.Director = func(r *http.Request) {}
	d := p.Director // CANNOT "p.Director is an owning closure behind its own lock"
	fmt.Println(d != nil)
}

func main() {
	u, _ := url.Parse("http://127.0.0.1:1")
	p := httputil.NewSingleHostReverseProxy(u)
	reentry(p)
	copied(p)
	fmt.Println(reentryLit() != nil)
}
