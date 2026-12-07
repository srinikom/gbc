// Copyright 2016 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package httptrace provides mechanisms to trace the events within
// HTTP client requests.
//
// GBC (M75 T10, docs/design/0069-net-extras.md decisions 7 and 8): Go
// 1.26.2's trace.go. Edits: ClientTrace's hooks are lock-guarded
// closures, mutex[*func(...)] (trace_gbc.go, GBC syntax): a call takes
// the hook's own lock, so the calls of one hook are serialized; Go code
// assigns and calls them as in Go (the translator rewrites the uses).
// WithClientTrace composes the hooks per field (Go uses reflect): the
// composed hook calls the new one and then the context's older trace,
// looked up when called; arguments the two calls would share are
// copied (an error as errors.New of its message, a connection as a
// snapshot of its addresses). No TLSHandshakeDone (no crypto/tls), no
// internal/nettrace (GBC's resolver calls no DNS hooks). GBC's client
// calls GetConn, ConnectStart, ConnectDone, GotConn, WroteHeaders,
// WroteRequest and GotFirstResponseByte; see docs/limitations.md.
package httptrace

import (
	"context"
	"errors"
	"net"
	"time"
)

// unique type to prevent assignment.
type clientEventContextKey struct{}

// ContextClientTrace returns the [ClientTrace] associated with the
// provided context. If none, it returns nil.
//
//gbc:unsupported "the trace stays in the context, which GBC cannot point into; set hooks before WithClientTrace"
func ContextClientTrace(ctx context.Context) *ClientTrace {
	trace, _ := ctx.Value(clientEventContextKey{}).(*ClientTrace)
	return trace
}

// DNSStartInfo is passed to [ClientTrace.DNSStart] and contains
// information about the DNS request.
type DNSStartInfo struct {
	Host string
}

// DNSDoneInfo is passed to [ClientTrace.DNSDone] and contains
// information about the result of the DNS lookup.
type DNSDoneInfo struct {
	// Addrs are the IPv4 and/or IPv6 addresses found in the DNS
	// lookup. The contents of the slice should not be mutated.
	Addrs []net.IPAddr

	// Err is any error that occurred during the DNS lookup.
	Err error

	// Coalesced is whether the Addrs were shared with another
	// caller who was doing the same DNS lookup concurrently.
	Coalesced bool
}

// WroteRequestInfo contains information provided to the WroteRequest
// hook.
type WroteRequestInfo struct {
	// Err is any error encountered while writing the Request.
	Err error
}

// GotConnInfo is the argument to the [ClientTrace.GotConn] function and
// contains information about the obtained connection.
type GotConnInfo struct {
	// Conn is the connection that was obtained. It is owned by
	// the http.Transport and should not be read, written or
	// closed by users of ClientTrace. (GBC: a snapshot of the
	// connection's addresses; reading, writing and closing it fail.)
	Conn net.Conn

	// Reused is whether this connection has been previously
	// used for another HTTP request.
	Reused bool

	// WasIdle is whether this connection was obtained from an
	// idle pool.
	WasIdle bool

	// IdleTime reports how long the connection was previously
	// idle, if WasIdle is true.
	IdleTime time.Duration
}

// copyErr is err for a second hook: the same message (GBC errors are
// not cloneable).
//
//gbc:param err=ref
func copyErr(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(err.Error())
}

// connAddr is a snapshot of a net.Addr.
type connAddr struct {
	network, s string
}

func (a *connAddr) Network() string { return a.network }
func (a *connAddr) String() string  { return a.s }

// snapConn is a snapshot of a connection's addresses: the Conn of a
// GotConnInfo handed to a second hook.
type snapConn struct {
	local, remote connAddr
}

var errSnapshot = errors.New("httptrace: GotConnInfo.Conn is a snapshot of the connection's addresses")

//gbc:param b=mutview
func (c *snapConn) Read(b []byte) (int, error) { return 0, errSnapshot }

//gbc:param b=view
func (c *snapConn) Write(b []byte) (int, error) { return 0, errSnapshot }
func (c *snapConn) Close() error                { return errSnapshot }
func (c *snapConn) LocalAddr() net.Addr {
	return &connAddr{network: c.local.network, s: c.local.s}
}
func (c *snapConn) RemoteAddr() net.Addr {
	return &connAddr{network: c.remote.network, s: c.remote.s}
}

// Go's net.Conn also has deadlines (GBC's has none).
func (c *snapConn) SetDeadline(t time.Time) error      { return errSnapshot }
func (c *snapConn) SetReadDeadline(t time.Time) error  { return errSnapshot }
func (c *snapConn) SetWriteDeadline(t time.Time) error { return errSnapshot }

// copyConnInfo is info for a second hook.
//
//gbc:param info=ref
func copyConnInfo(info GotConnInfo) GotConnInfo {
	var c net.Conn
	if info.Conn != nil {
		l, r := info.Conn.LocalAddr(), info.Conn.RemoteAddr()
		c = &snapConn{local: connAddr{l.Network(), l.String()}, remote: connAddr{r.Network(), r.String()}}
	}
	return GotConnInfo{Conn: c, Reused: info.Reused, WasIdle: info.WasIdle, IdleTime: info.IdleTime}
}
