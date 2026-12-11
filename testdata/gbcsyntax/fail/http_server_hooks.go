//go:build gbc

package main

// Server hooks (M99 T8, docs/design/0078-os-net-http-slog-coverage.md
// decisions 3 (C) and 14): Server.ConnState is a thread-safe owning
// closure *func(sync, ref[net.Conn], http.ConnState), called by every
// connection at once, and RegisterOnShutdown takes an owning closure
// that Shutdown calls on a goroutine of its own. A ConnState hook may
// not change what it captures (gbc translate writes
// http.LockedConnState for such a Go hook). The type checker's
// rejections (borrowed captures, a kept connection, unknown captures)
// are in http_server_hooks_types.go.

import (
	"net"
	"net/http"
)

func counting() http.Server {
	n := 0
	return http.Server{ConnState: &func(c ref[net.Conn], st http.ConnState) { // ERROR send "cannot use this function literal as a thread-safe owning closure (*func(sync, ref[net.Conn], http.ConnState)): it changes n, which the goroutines calling it would share"
		n++
	}}
}

func main() {}
