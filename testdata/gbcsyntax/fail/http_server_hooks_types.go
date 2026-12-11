//go:build gbc

package main

// Server.ConnState (M99 T8, docs/design/0078-os-net-http-slog-coverage.md
// decisions 3 (C) and 14) and RegisterOnShutdown take owning closures,
// which cannot capture a borrow (the server outlives the call that sets
// them); the hook borrows the connection for the call, so it cannot
// keep it; a *func of unknown captures does not become the thread-safe
// hook (gbc translate writes http.LockedConnState).

import (
	"fmt"
	"net"
	"net/http"
)

func borrowedHook(name ref[string]) http.Server {
	return http.Server{ConnState: &func(c ref[net.Conn], st http.ConnState) {
		fmt.Println(*name, st) // ERROR lifetime "owning closure cannot capture name (type ref[string])"
	}}
}

func borrowedShutdown(s ref[http.Server], name ref[string]) {
	s.RegisterOnShutdown(&func() { fmt.Println(*name) }) // ERROR lifetime "owning closure cannot capture name (type ref[string])"
}

var kept = make(chan net.Conn, 1)

func keeping() http.Server {
	return http.Server{ConnState: &func(c ref[net.Conn], st http.ConnState) {
		kept <- c // ERROR type "cannot use c (type ref[net.Conn])"
	}}
}

func unknown(f *func(c ref[net.Conn], st http.ConnState)) http.Server {
	return http.Server{ConnState: f} // ERROR send "its captures are not known here"
}

func main() {}
