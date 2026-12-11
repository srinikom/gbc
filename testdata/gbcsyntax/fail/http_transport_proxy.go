//go:build gbc

package main

// Transport.Proxy (M99 T9, docs/design/0078-os-net-http-slog-coverage.md
// decision 3 (C)): a thread-safe owning closure, called by every
// goroutine sharing the transport. A Proxy literal may not change what
// it captures (gbc translate writes http.LockedProxy for such a Go
// function) nor capture a borrow.

import (
	"net/http"
	"net/url"
)

func counting() http.Transport {
	n := 0
	return http.Transport{Proxy: &func(r ref[http.Request]) (*url.URL, error) { // ERROR send "cannot use this function literal as a thread-safe owning closure (*func(sync, ref[http.Request]) (*url.URL, error)): it changes n, which the goroutines calling it would share"
		n++
		return nil, nil
	}}
}

func main() {}
